//go:build integration

package property_test

import (
	"errors"
	"testing"

	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/storage"
	"shigoto/internal/testkit"
)

var complianceToday = testkit.Date("2026-12-12")

func complianceDoc(e *testkit.Env, store storage.Store, org core.Org, schemeID int64, t property.StrataDocType, title, date, until string) property.StrataDocument {
	e.T.Helper()
	return e.StrataDocument(store, org, schemeID, testkit.DocType(t), testkit.DocTitle(title),
		testkit.DocDate(testkit.Date(date)), testkit.DocValidUntil(testkit.Date(until)),
		testkit.DocPDF(testkit.PDF(title)))
}

func TestStrataComplianceLatestPerType(t *testing.T) {
	e := testkit.New(t)
	store := storage.NewDisk(t.TempDir())
	org := e.Org("acme")
	scheme := e.StrataScheme(org, testkit.Positions(true, false, false))

	newer := complianceDoc(e, store, org, scheme.ID, property.DocPoolSafetyCertificate, "Pool 2026", "2026-02-01", "2027-02-01")
	// An older-dated certificate uploaded afterwards is history, not current.
	complianceDoc(e, store, org, scheme.ID, property.DocPoolSafetyCertificate, "Pool 2025", "2025-02-01", "2026-02-01")
	valuation := complianceDoc(e, store, org, scheme.ID, property.DocInsuranceValuation, "Valuation 2021", "2021-06-02", "2026-06-02")
	e.StrataDocument(store, org, scheme.ID, testkit.DocTitle("AGM minutes"), testkit.DocPDF(testkit.PDF("minutes")))

	got, err := property.GetStrataCompliance(e.Ctx, e.Pool, org.ID, scheme.ID, complianceToday)
	if err != nil {
		t.Fatalf("GetStrataCompliance: %v", err)
	}
	if got.NextAGM != nil || got.LapsedAGM != nil || !got.Today.Equal(complianceToday) {
		t.Fatalf("AGM = %+v lapsed %v today %v, want none", got.NextAGM, got.LapsedAGM, got.Today)
	}
	if len(got.Reports) != 2 {
		t.Fatalf("reports = %+v, want valuation and one pool certificate", got.Reports)
	}
	first, second := got.Reports[0], got.Reports[1]
	if first.DocumentID != valuation.ID || first.Status != property.ComplianceExpired {
		t.Fatalf("first = %+v, want expired valuation", first)
	}
	if second.DocumentID != newer.ID || second.Status != property.ComplianceCurrent || second.Title != "Pool 2026" ||
		second.DocType != property.DocPoolSafetyCertificate || !second.ValidUntil.Equal(testkit.Date("2027-02-01")) {
		t.Fatalf("second = %+v, want current 2026 pool certificate", second)
	}
}

func TestStrataComplianceNextAGM(t *testing.T) {
	e := testkit.New(t)
	store := storage.NewDisk(t.TempDir())
	org, other := e.Org("acme"), e.Org("other")
	scheme := e.StrataScheme(org, testkit.Positions(true, false, false))
	minutes := e.StrataDocument(store, org, scheme.ID, testkit.DocPDF(testkit.PDF("minutes")))
	if _, err := e.Pool.Exec(e.Ctx, `INSERT INTO strata_motions (org_id, scheme_id, document_id, meeting_date, meeting_kind, text, outcome, page_no)
		VALUES ($1, $2, $3, '2026-03-14', 'agm', 'Adopt budget', 'carried', 1),
		       ($1, $2, $3, '2026-08-01', 'egm', 'Fix roof', 'carried', 1)`, org.ID, scheme.ID, minutes.ID); err != nil {
		t.Fatalf("seeding motions: %v", err)
	}
	complianceDoc(e, store, org, scheme.ID, property.DocPoolSafetyCertificate, "Pool", "2026-02-01", "2027-02-01")

	got, err := property.GetStrataCompliance(e.Ctx, e.Pool, org.ID, scheme.ID, complianceToday)
	if err != nil {
		t.Fatal(err)
	}
	if got.NextAGM == nil || got.NextAGM.Source != "estimated" || !got.NextAGM.Date.Equal(testkit.Date("2027-03-14")) {
		t.Fatalf("next AGM = %+v, want estimated 2027-03-14", got.NextAGM)
	}
	if got.Reports[0].Status != property.ComplianceBeforeAGM {
		t.Fatalf("pool status = %s, want before_agm", got.Reports[0].Status)
	}

	set := testkit.Date("2027-04-01")
	if err := property.SetNextAGMDate(e.Ctx, e.Pool, org.ID, scheme.ID, &set, complianceToday); err != nil {
		t.Fatalf("SetNextAGMDate: %v", err)
	}
	got, _ = property.GetStrataCompliance(e.Ctx, e.Pool, org.ID, scheme.ID, complianceToday)
	if got.NextAGM == nil || got.NextAGM.Source != "set" || !got.NextAGM.Date.Equal(set) {
		t.Fatalf("next AGM = %+v, want set 2027-04-01", got.NextAGM)
	}

	past := testkit.Date("2026-12-11")
	if err := property.SetNextAGMDate(e.Ctx, e.Pool, org.ID, scheme.ID, &past, complianceToday); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("past date: %v, want invalid input", err)
	}
	if err := property.SetNextAGMDate(e.Ctx, e.Pool, other.ID, scheme.ID, &set, complianceToday); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("other org: %v, want not found", err)
	}
	if err := property.SetNextAGMDate(e.Ctx, e.Pool, org.ID, scheme.ID, nil, complianceToday); err != nil {
		t.Fatalf("clearing: %v", err)
	}
	got, _ = property.GetStrataCompliance(e.Ctx, e.Pool, org.ID, scheme.ID, complianceToday)
	if got.NextAGM == nil || got.NextAGM.Source != "estimated" {
		t.Fatalf("after clearing next AGM = %+v, want the estimate", got.NextAGM)
	}
	if _, err := property.GetStrataCompliance(e.Ctx, e.Pool, other.ID, scheme.ID, complianceToday); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("other org read: %v, want not found", err)
	}
}
