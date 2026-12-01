//go:build integration

package outbound_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/mail"
	"shigoto/internal/outbound"
	"shigoto/internal/testkit"
)

type sink struct {
	mu   sync.Mutex
	sent []mail.Message
	err  error
}

func (s *sink) mailer() *mail.Mailer {
	return &mail.Mailer{From: "shigoto@example.com", Send: func(_ context.Context, m mail.Message) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.err != nil {
			return s.err
		}
		s.sent = append(s.sent, m)
		return nil
	}}
}

func setup(t *testing.T) (*testkit.Env, core.Org, testkit.User) {
	e := testkit.New(t)
	org := e.Org("acme")
	s, err := core.GetSettings(e.Ctx, e.Pool, org.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.Email = "accounts@acme.test"
	if _, err := core.UpdateSettings(e.Ctx, e.Pool, org.ID, s); err != nil {
		t.Fatal(err)
	}
	u := e.User("owner@acme.test")
	e.Member(u, org, auth.Owner)
	return e, org, u
}

func request(org core.Org, u testkit.User) outbound.Request {
	return outbound.Request{
		OrgID: org.ID, SubjectType: "invoice", SubjectID: 42, SentBy: u.ID,
		To: "jo@client.test", Subject: "acme: invoice #3", Message: "Hi Jo,\n\nPlease find attached.",
		Attachments: []mail.Attachment{{Name: "Invoice-3.pdf", MIME: "application/pdf", Data: []byte("%PDF-1.4")}},
	}
}

func TestSendLogsAndAttaches(t *testing.T) {
	e, org, u := setup(t)
	s := &sink{}
	if err := outbound.Send(e.Ctx, e.Pool, s.mailer(), request(org, u)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(s.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(s.sent))
	}
	m := s.sent[0]
	if m.To != "jo@client.test" || m.Subject != "acme: invoice #3" || m.ReplyTo != "accounts@acme.test" {
		t.Errorf("message = to %q subject %q reply-to %q", m.To, m.Subject, m.ReplyTo)
	}
	if !strings.Contains(m.Text, "Please find attached.") || len(m.Attachments) != 1 || m.Attachments[0].Name != "Invoice-3.pdf" {
		t.Errorf("text %q, attachments %+v", m.Text, m.Attachments)
	}

	var name string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT name FROM users WHERE id = $1`, u.ID).Scan(&name); err != nil {
		t.Fatal(err)
	}
	last, err := outbound.LastSent(e.Ctx, e.Pool, org.ID, "invoice", 42)
	if err != nil || last == nil {
		t.Fatalf("LastSent = %v, %v", last, err)
	}
	if last.To != "jo@client.test" || last.SentByName != name || last.SentAt.IsZero() {
		t.Errorf("LastSent = %+v, want to jo@client.test by %q", last, name)
	}
}

func TestSendNilMailer(t *testing.T) {
	e, org, u := setup(t)
	if err := outbound.Send(e.Ctx, e.Pool, nil, request(org, u)); !errors.Is(err, outbound.ErrNotConfigured) {
		t.Fatalf("Send(nil mailer) = %v, want ErrNotConfigured", err)
	}
	if n := e.Count("email_log", "org_id = $1", org.ID); n != 0 {
		t.Fatalf("email_log rows = %d, want 0", n)
	}
}

func TestSendSMTPFailure(t *testing.T) {
	e, org, u := setup(t)
	s := &sink{err: errors.New("550 rejected")}
	if err := outbound.Send(e.Ctx, e.Pool, s.mailer(), request(org, u)); !errors.Is(err, outbound.ErrSendFailed) {
		t.Fatalf("Send = %v, want ErrSendFailed", err)
	}
	if n := e.Count("email_log", "org_id = $1", org.ID); n != 0 {
		t.Fatalf("email_log rows = %d, want 0", n)
	}
}

func TestLastSentScopedByOrg(t *testing.T) {
	e, org, u := setup(t)
	other := e.Org("other")
	s := &sink{}
	if err := outbound.Send(e.Ctx, e.Pool, s.mailer(), request(org, u)); err != nil {
		t.Fatal(err)
	}
	last, err := outbound.LastSent(e.Ctx, e.Pool, other.ID, "invoice", 42)
	if err != nil || last != nil {
		t.Fatalf("LastSent(other org) = %+v, %v; want nil", last, err)
	}
	if last, _ := outbound.LastSent(e.Ctx, e.Pool, org.ID, "quote", 42); last != nil {
		t.Fatalf("LastSent(other subject type) = %+v; want nil", last)
	}
}

// TestSendLogsAfterRequestCancelled: once the mail server has accepted the
// message, a cancelled request must not lose the log row or report a
// failure, or staff would send it again.
func TestSendLogsAfterRequestCancelled(t *testing.T) {
	e, org, u := setup(t)
	ctx, cancel := context.WithCancel(e.Ctx)
	m := &mail.Mailer{From: "shigoto@example.com", Send: func(context.Context, mail.Message) error {
		cancel() // the client disconnects just as the server accepts
		return nil
	}}
	if err := outbound.Send(ctx, e.Pool, m, request(org, u)); err != nil {
		t.Fatalf("Send after delivery = %v, want nil", err)
	}
	if n := e.Count("email_log", "org_id = $1", org.ID); n != 1 {
		t.Fatalf("email_log rows = %d, want 1", n)
	}
}
