//go:build integration

package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/mail"
	"shigoto/internal/testkit"
)

type invoiceMailSink struct {
	mu   sync.Mutex
	sent []mail.Message
	err  error
}

func (s *invoiceMailSink) mailer() *mail.Mailer {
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

type emailFixture struct {
	e       *testkit.Env
	org     core.Org
	owner   testkit.Session
	contact core.Contact
	inv     core.Invoice
}

// emailSetup builds acme with one issued invoice (number 1, $100.00) to
// "Acme Client" <client@acme.test>, served with opts.
func emailSetup(t *testing.T, opts ...testkit.HandlerOption) emailFixture {
	e := testkit.New(t)
	h := e.Handler(opts...)
	org, owner := e.OwnerSession("acme", h)
	contact := e.Contact(org, testkit.Name("Acme Client"), testkit.Email("client@acme.test"))
	draft := e.Invoice(org, contact.ID, testkit.Amount(10000))
	rr := owner.Do(http.MethodPost, fmt.Sprintf("/api/v1/orgs/acme/invoices/%d/issue", draft.ID), nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("issue = %d %s", rr.Code, rr.Body)
	}
	inv, err := core.GetInvoice(e.Ctx, e.Pool, org.ID, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	return emailFixture{e: e, org: org, owner: owner, contact: contact, inv: inv}
}

func (f emailFixture) path(suffix string) string {
	return fmt.Sprintf("/api/v1/orgs/acme/invoices/%d/%s", f.inv.ID, suffix)
}

type emailDefaults struct {
	To          string `json:"to"`
	Subject     string `json:"subject"`
	Message     string `json:"message"`
	Attachment  string `json:"attachment"`
	LastEmailed *struct {
		To         string `json:"to"`
		SentAt     string `json:"sent_at"`
		SentByName string `json:"sent_by_name"`
	} `json:"last_emailed"`
}

func TestInvoiceEmailDefaults(t *testing.T) {
	f := emailSetup(t, testkit.Mailer((&invoiceMailSink{}).mailer()))
	rr := f.owner.Do(http.MethodGet, f.path("email"), nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("defaults = %d %s", rr.Code, rr.Body)
	}
	var d emailDefaults
	rr.JSON(&d)
	ref := f.inv.PaymentReference
	if !core.IsDailyReference(ref) {
		t.Fatalf("issued ref %q is not a daily ID", ref)
	}
	if d.To != "client@acme.test" || d.Subject != fmt.Sprintf("acme org: invoice %s for $100.00", ref) ||
		d.Attachment != ref+".pdf" || d.LastEmailed != nil {
		t.Fatalf("defaults = %+v", d)
	}
	due := f.inv.DueDate.Format("2 January 2006")
	want := fmt.Sprintf("Hi Acme Client,\n\nPlease find attached invoice %s for $100.00, due %s.\n\nThanks for your business.", ref, due)
	if d.Message != want {
		t.Fatalf("message = %q, want %q", d.Message, want)
	}
}

func TestInvoiceEmailSends(t *testing.T) {
	sink := &invoiceMailSink{}
	f := emailSetup(t, testkit.Mailer(sink.mailer()))
	f.e.PortalUser("client@acme.test", f.org, auth.Client, f.contact.ID)

	rr := f.owner.Do(http.MethodPost, f.path("email"), map[string]string{
		"to": "jo@client.test", "subject": "Your invoice", "message": "Hi Jo,\n\nAttached.",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("email = %d %s", rr.Code, rr.Body)
	}
	var detail struct {
		ID          int64 `json:"id"`
		LastEmailed *struct {
			To string `json:"to"`
		} `json:"last_emailed"`
	}
	rr.JSON(&detail)
	if detail.ID != f.inv.ID || detail.LastEmailed == nil || detail.LastEmailed.To != "jo@client.test" {
		t.Fatalf("response = %s", rr.Body)
	}

	if len(sink.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(sink.sent))
	}
	m := sink.sent[0]
	if m.To != "jo@client.test" || m.Subject != "Your invoice" || len(m.Attachments) != 1 {
		t.Fatalf("message = to %q subject %q attachments %d", m.To, m.Subject, len(m.Attachments))
	}
	pdf := f.owner.Do(http.MethodGet, f.path("pdf"), nil)
	if pdf.Code != http.StatusOK || string(m.Attachments[0].Data) != string(pdf.Body) ||
		m.Attachments[0].Name != f.inv.PaymentReference+".pdf" {
		t.Fatalf("attachment %q does not match the stored PDF (GET pdf = %d)", m.Attachments[0].Name, pdf.Code)
	}
	link := fmt.Sprintf("https://shigoto.example/portal/acme/invoices/%d", f.inv.ID)
	if !strings.Contains(m.HTML, link) || !strings.Contains(m.Text, link) {
		t.Fatalf("message has no portal link %s:\n%s", link, m.Text)
	}

	var logged int
	if err := f.e.Pool.QueryRow(f.e.Ctx, `SELECT count(*) FROM email_log WHERE org_id = $1 AND subject_type = 'invoice' AND subject_id = $2 AND file_id = $3`,
		f.org.ID, f.inv.ID, *f.inv.PDFFileID).Scan(&logged); err != nil || logged != 1 {
		t.Fatalf("email_log rows = %d (%v), want 1 with the stored file", logged, err)
	}
}

func TestInvoiceEmailNoPortalLink(t *testing.T) {
	sink := &invoiceMailSink{}
	f := emailSetup(t, testkit.Mailer(sink.mailer()))
	rr := f.owner.Do(http.MethodPost, f.path("email"), map[string]string{"to": "jo@client.test", "subject": "s", "message": "m"})
	if rr.Code != http.StatusOK || len(sink.sent) != 1 {
		t.Fatalf("email = %d %s", rr.Code, rr.Body)
	}
	if strings.Contains(sink.sent[0].Text, "/portal/") {
		t.Fatalf("portal link sent to a contact with no portal login:\n%s", sink.sent[0].Text)
	}
}

func TestInvoiceEmailVoidRefused(t *testing.T) {
	sink := &invoiceMailSink{}
	f := emailSetup(t, testkit.Mailer(sink.mailer()))
	if rr := f.owner.Do(http.MethodPost, f.path("void"), nil); rr.Code != http.StatusOK {
		t.Fatalf("void = %d %s", rr.Code, rr.Body)
	}
	rr := f.owner.Do(http.MethodPost, f.path("email"), map[string]string{"to": "jo@client.test", "subject": "s", "message": "m"})
	if rr.Code != http.StatusConflict || len(sink.sent) != 0 {
		t.Fatalf("email void = %d %s, sent %d", rr.Code, rr.Body, len(sink.sent))
	}
}

func TestInvoiceEmailNotConfigured(t *testing.T) {
	f := emailSetup(t)
	rr := f.owner.Do(http.MethodPost, f.path("email"), map[string]string{"to": "jo@client.test", "subject": "s", "message": "m"})
	if rr.Code != http.StatusUnprocessableEntity || !strings.Contains(string(rr.Body), "email is not configured") {
		t.Fatalf("email without SMTP = %d %s", rr.Code, rr.Body)
	}
}

func TestInvoiceEmailSMTPFailure(t *testing.T) {
	sink := &invoiceMailSink{err: errors.New("550 mailbox unavailable")}
	f := emailSetup(t, testkit.Mailer(sink.mailer()))
	rr := f.owner.Do(http.MethodPost, f.path("email"), map[string]string{"to": "jo@client.test", "subject": "s", "message": "m"})
	if rr.Code != http.StatusBadGateway || !strings.Contains(string(rr.Body), "email could not be sent") {
		t.Fatalf("email with failing SMTP = %d %s", rr.Code, rr.Body)
	}
	var d emailDefaults
	f.owner.Do(http.MethodGet, f.path("email"), nil).JSON(&d)
	if d.LastEmailed != nil {
		t.Fatalf("last_emailed = %+v after a failed send, want null", d.LastEmailed)
	}
}
