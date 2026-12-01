//go:build integration

package core_test

import (
	"testing"
	"time"

	"shigoto/internal/core"
	"shigoto/internal/testkit"
)

// issueOn issues a fresh draft for orgID with today, committing unless
// rollback is set, and returns the issued invoice.
func issueOn(t *testing.T, e *testkit.Env, org core.Org, contactID int64, today string, rollback bool) core.Invoice {
	t.Helper()
	at, err := time.Parse(time.RFC3339, today)
	if err != nil {
		t.Fatalf("parse %s: %v", today, err)
	}
	draftID := e.Invoice(org, contactID).ID
	tx, err := e.Pool.Begin(e.Ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(e.Ctx)
	inv, err := core.IssueInvoice(e.Ctx, tx, org.ID, draftID, at)
	if err != nil {
		t.Fatalf("IssueInvoice: %v", err)
	}
	if !rollback {
		if err := tx.Commit(e.Ctx); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}
	return inv
}

func TestIssueInvoiceDailyReference(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	contactID := e.Contact(org).ID

	draft := e.Invoice(org, contactID)
	if core.IsDailyReference(draft.PaymentReference) {
		t.Fatalf("draft ref %q has the daily shape, want a random placeholder", draft.PaymentReference)
	}

	want := []struct{ today, ref string }{
		{"2026-12-01T09:00:00+11:00", "INV-20261201-01"},
		{"2026-12-01T15:00:00+11:00", "INV-20261201-02"},
		{"2026-12-02T09:00:00+11:00", "INV-20261202-01"},
	}
	for i, w := range want {
		inv := issueOn(t, e, org, contactID, w.today, false)
		if inv.PaymentReference != w.ref {
			t.Errorf("issue %d: ref = %q, want %q", i, inv.PaymentReference, w.ref)
		}
		if inv.Number == nil || *inv.Number != i+1 {
			t.Errorf("issue %d: number = %v, want %d", i, inv.Number, i+1)
		}
	}
}

func TestIssueInvoiceDailyReferencePerOrg(t *testing.T) {
	e := testkit.New(t)
	acme, other := e.Org("acme"), e.Org("other")
	issueOn(t, e, acme, e.Contact(acme).ID, "2026-12-01T09:00:00+11:00", false)
	inv := issueOn(t, e, other, e.Contact(other).ID, "2026-12-01T09:00:00+11:00", false)
	if inv.PaymentReference != "INV-20261201-01" {
		t.Fatalf("other org ref = %q, want INV-20261201-01", inv.PaymentReference)
	}
}

func TestIssueInvoiceDailyReferenceRollback(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	contactID := e.Contact(org).ID
	issueOn(t, e, org, contactID, "2026-12-01T09:00:00+11:00", true)
	inv := issueOn(t, e, org, contactID, "2026-12-01T10:00:00+11:00", false)
	if inv.PaymentReference != "INV-20261201-01" {
		t.Fatalf("ref after rollback = %q, want INV-20261201-01", inv.PaymentReference)
	}
}

func TestIssueInvoiceDailyReferenceUsesOperatorDate(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	// 07:30 in +11:00 is still 1 Dec in UTC; the ID follows the
	// operator's calendar date, like issue_date.
	inv := issueOn(t, e, org, e.Contact(org).ID, "2026-12-02T07:30:00+11:00", false)
	if inv.PaymentReference != "INV-20261202-01" {
		t.Fatalf("ref = %q, want INV-20261202-01", inv.PaymentReference)
	}
}

func TestImportInvoiceDailyReference(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	contactID := e.Contact(org, testkit.Kind("client")).ID
	issueOn(t, e, org, contactID, "2026-11-15T09:00:00+11:00", false)

	imp := func(ext string, day time.Time) core.Invoice {
		t.Helper()
		inv, err := core.ImportInvoice(e.Ctx, e.Pool, org.ID, core.ImportedInvoice{
			ContactID: contactID, ExternalRef: ext, IssueDate: day, DueDate: day,
			Description: "x", Subtotal: 500, GSTCode: core.FRE,
		})
		if err != nil {
			t.Fatalf("ImportInvoice %s: %v", ext, err)
		}
		return inv
	}
	if got := imp("import:A", time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)).PaymentReference; got != "INV-20261115-02" {
		t.Errorf("same-day import ref = %q, want INV-20261115-02", got)
	}
	if got := imp("import:B", time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)).PaymentReference; got != "INV-20261001-01" {
		t.Errorf("back-dated import ref = %q, want INV-20261001-01", got)
	}
}
