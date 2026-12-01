//go:build integration

package billing_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"

	"shigoto/internal/billing"
	"shigoto/internal/core"
	"shigoto/internal/storage"
	"shigoto/internal/testkit"
)

// failingStore refuses every write, as a full or unreachable store would.
type failingStore struct{ storage.Store }

func (failingStore) Begin(context.Context, int64) (storage.Pending, error) {
	return nil, errors.New("store unavailable")
}

func issueSetup(t *testing.T) (*testkit.Env, core.Org, *billing.Service, int64) {
	e := testkit.New(t)
	org := e.Org("acme")
	contact := e.Contact(org, testkit.Kind("client"), testkit.Name("Jo Client"))
	id := e.Invoice(org, contact.ID).ID
	return e, org, e.BillingService(), id
}

func TestIssueStoresPDF(t *testing.T) {
	e, org, svc, id := issueSetup(t)
	inv, err := svc.Issue(e.Ctx, org.ID, org.Slug, id)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if inv.PDFFileID == nil {
		t.Fatal("issued invoice has no stored PDF")
	}
	f, err := core.GetFile(e.Ctx, e.Pool, org.ID, *inv.PDFFileID)
	if err != nil || f.MIME != "application/pdf" {
		t.Fatalf("stored file = %+v, %v", f, err)
	}
	first, name, fileID, err := svc.PDF(e.Ctx, org.ID, id)
	if err != nil || fileID == nil || *fileID != *inv.PDFFileID || name != inv.PaymentReference+".pdf" || !core.IsDailyReference(inv.PaymentReference) {
		t.Fatalf("PDF = name %q file %v, %v", name, fileID, err)
	}

	// Changing the profile afterwards never changes the stored copy.
	s, _ := core.GetSettings(e.Ctx, e.Pool, org.ID)
	s.Name = "Renamed Pty Ltd"
	if _, err := core.UpdateSettings(e.Ctx, e.Pool, org.ID, s); err != nil {
		t.Fatal(err)
	}
	again, _, _, err := svc.PDF(e.Ctx, org.ID, id)
	if err != nil || !bytes.Equal(first, again) {
		t.Fatalf("stored PDF changed after a profile edit (err %v)", err)
	}
}

func TestIssueStorageFailureRollsBack(t *testing.T) {
	e, org, svc, id := issueSetup(t)
	svc.Store = failingStore{}
	if _, err := svc.Issue(e.Ctx, org.ID, org.Slug, id); err == nil {
		t.Fatal("Issue succeeded with a failing store")
	}
	inv, err := core.GetInvoice(e.Ctx, e.Pool, org.ID, id)
	if err != nil || inv.Status != "draft" || inv.Number != nil || inv.PDFFileID != nil {
		t.Fatalf("invoice after failed issue = status %q number %v pdf %v (%v); want untouched draft", inv.Status, inv.Number, inv.PDFFileID, err)
	}
}

func TestDraftPDFNotStored(t *testing.T) {
	e, org, svc, id := issueSetup(t)
	pdf, name, fileID, err := svc.PDF(e.Ctx, org.ID, id)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) || name != "Invoice (draft).pdf" || fileID != nil {
		t.Fatalf("draft PDF = name %q file %v, %v", name, fileID, err)
	}
	if n := e.Count("files", "org_id = $1", org.ID); n != 0 {
		t.Fatalf("files rows = %d, want 0 for a draft", n)
	}
}

func TestInvoicePDFLegacyStoredOnce(t *testing.T) {
	e, org, svc, id := issueSetup(t)
	// Issued before invoice PDFs existed: no stored file.
	e.Issue(org, id, testkit.Date("2026-11-01"))

	const n = 4
	ids := make([]int64, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, fileID, err := svc.PDF(e.Ctx, org.ID, id)
			errs[i] = err
			if fileID != nil {
				ids[i] = *fileID
			}
		}()
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || ids[i] == 0 || ids[i] != ids[0] {
			t.Fatalf("PDF call %d = file %d, %v; want all the same stored file", i, ids[i], errs[i])
		}
	}
	if got := e.Count("files", "org_id = $1", org.ID); got != 1 {
		t.Fatalf("files rows = %d, want 1", got)
	}
	inv, _ := core.GetInvoice(e.Ctx, e.Pool, org.ID, id)
	if inv.PDFFileID == nil || *inv.PDFFileID != ids[0] {
		t.Fatalf("invoice pdf_file_id = %v, want %d", inv.PDFFileID, ids[0])
	}
}
