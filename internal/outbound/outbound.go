// Package outbound sends staff-written emails to clients on behalf of an
// org, in the shared branded layout, and records each send. Each record
// type (an invoice today) owns its own route, permission and attachment;
// this package only validates, sends and logs.
package outbound

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
	shigotomail "shigoto/internal/mail"
)

const (
	maxSubject = 200
	maxMessage = 5000
	// logTimeout bounds recording a send once the mail server accepted it.
	logTimeout = 10 * time.Second
)

// ErrNotConfigured means SMTP isn't set up, so nothing can be sent.
var ErrNotConfigured error = &core.PublicError{Err: core.ErrInvalidInput, Msg: "email is not configured"}

// ErrSendFailed means the mail server refused or couldn't take the message.
// Once the server accepts it, Send no longer fails.
var ErrSendFailed = errors.New("outbound: email could not be sent")

// Request is one email to send. FileID, when set, is the stored file the
// attachment came from and is recorded in the log.
type Request struct {
	OrgID       int64
	SubjectType string
	SubjectID   int64
	SentBy      int64
	To          string
	Subject     string
	Message     string
	Button      *shigotomail.Button
	After       []string
	FileID      *int64
	Attachments []shigotomail.Attachment
}

// Sent is the most recent logged send for a record.
type Sent struct {
	To         string    `json:"to"`
	SentAt     time.Time `json:"sent_at"`
	SentByName string    `json:"sent_by_name"`
}

func invalid(msg string) error {
	return &core.PublicError{Err: core.ErrInvalidInput, Msg: msg}
}

// Validate checks a staff-edited email: To is exactly one address, the
// subject is 1-200 characters after trimming and the message is at most
// 5000 characters.
func Validate(to, subject, message string) error {
	addr, err := mail.ParseAddress(strings.TrimSpace(to))
	if err != nil || addr.Name != "" || strings.ContainsAny(to, ",;") {
		return invalid("Enter one email address")
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return invalid("Enter a subject")
	}
	if utf8.RuneCountInString(subject) > maxSubject {
		return invalid("Subject is too long")
	}
	if utf8.RuneCountInString(message) > maxMessage {
		return invalid("Message is too long")
	}
	return nil
}

// Send validates r, renders it in the org's branded layout with Reply-To
// set to the org's email, sends it with m and logs it. A nil m returns
// ErrNotConfigured; a mail server failure returns ErrSendFailed. Nothing
// is logged unless the send succeeded; a failure to log after delivery is
// reported to the server log only.
func Send(ctx context.Context, q core.Querier, m *shigotomail.Mailer, r Request) error {
	if err := Validate(r.To, r.Subject, r.Message); err != nil {
		return err
	}
	if m == nil {
		return ErrNotConfigured
	}
	to := strings.TrimSpace(r.To)
	subject := strings.TrimSpace(r.Subject)
	org := core.EmailOrg(ctx, q, r.OrgID, "")
	paragraphs := paragraphs(r.Message)
	preheader := subject
	if len(paragraphs) > 0 {
		preheader = paragraphs[0]
	}
	msg, err := shigotomail.Content{
		Preheader:  preheader,
		Heading:    subject,
		Paragraphs: paragraphs,
		Button:     r.Button,
		After:      r.After,
		Org:        org,
	}.Message(to, subject)
	if err != nil {
		return err
	}
	msg.ReplyTo = org.Email
	msg.Attachments = r.Attachments
	if err := m.Send(ctx, msg); err != nil {
		return fmt.Errorf("%w: %w", ErrSendFailed, err)
	}
	// The client has the email now. Record it even if the request was
	// cancelled meanwhile, and never report a failure from here on: an
	// error would invite staff to send it again.
	lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), logTimeout)
	defer cancel()
	if _, err := q.Exec(lctx, `INSERT INTO email_log (org_id, subject_type, subject_id, recipient, subject, sent_by, file_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, r.OrgID, r.SubjectType, r.SubjectID, to, subject, r.SentBy, r.FileID); err != nil {
		slog.Error("logging a sent email failed", "org_id", r.OrgID, "subject_type", r.SubjectType, "subject_id", r.SubjectID, "error", err)
	}
	return nil
}

// paragraphs splits a staff message on blank lines, keeping single line
// breaks inside a paragraph.
func paragraphs(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, p := range strings.Split(s, "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// LastSent returns the most recent send for a record in orgID, or nil
// when it has never been emailed.
func LastSent(ctx context.Context, q core.Querier, orgID int64, subjectType string, subjectID int64) (*Sent, error) {
	var s Sent
	err := q.QueryRow(ctx, `SELECT l.recipient, l.sent_at, u.name
		FROM email_log l JOIN users u ON u.id = l.sent_by
		WHERE l.org_id = $1 AND l.subject_type = $2 AND l.subject_id = $3
		ORDER BY l.sent_at DESC, l.id DESC LIMIT 1`, orgID, subjectType, subjectID).Scan(&s.To, &s.SentAt, &s.SentByName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}
