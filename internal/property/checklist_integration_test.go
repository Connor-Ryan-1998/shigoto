//go:build integration

package property_test

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/recon"
	"shigoto/internal/testkit"
)

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

// FY2027 is 2026-07-01..2027-06-30 for the default July start.
const checklistFY = 2027

// checklistToday is early in FY2027, before any weekly rent period of a
// lease starting 2026-01-05 (Mondays) falls due in the year.
var checklistToday = testkit.Date("2026-07-02")

var checklistOrder = []string{
	"unmatched_bank_lines", "unissued_rent_drafts", "rent_owing", "missing_receipts",
	"unmapped_categories", "no_rent_received", "capital_lines_review", "missing_depreciation",
	"borrowing_costs_over_100", "unexplained_days",
}

func checklist(t *testing.T, e *testkit.Env, org core.Org, reconEnabled bool) map[string]property.CheckResult {
	t.Helper()
	results, err := property.Checklist(e.Ctx, e.Pool, org.ID, checklistFY, checklistToday, reconEnabled)
	if err != nil {
		t.Fatalf("Checklist: %v", err)
	}
	if len(results) != len(checklistOrder) {
		t.Fatalf("got %d checks, want %d", len(results), len(checklistOrder))
	}
	out := map[string]property.CheckResult{}
	for i, r := range results {
		if r.Check != checklistOrder[i] {
			t.Fatalf("check %d = %q, want %q", i, r.Check, checklistOrder[i])
		}
		if r.Items == nil {
			t.Fatalf("%s: items is nil, want a list", r.Check)
		}
		out[r.Check] = r
	}
	return out
}

func wantCheck(t *testing.T, got map[string]property.CheckResult, check, status string, count int) property.CheckResult {
	t.Helper()
	r := got[check]
	if r.Status != status || r.Count != count {
		t.Errorf("%s = %s/%d, want %s/%d (items %+v)", check, r.Status, r.Count, status, count, r.Items)
	}
	return r
}

// receipt inserts a file row for org to attach as a receipt.
func receipt(t *testing.T, e *testkit.Env, org core.Org) int64 {
	t.Helper()
	var id int64
	if err := e.Pool.QueryRow(e.Ctx, `INSERT INTO files (org_id, sha256, mime, size_bytes, original_name)
		VALUES ($1, decode(md5(random()::text), 'hex'), 'application/pdf', 1, 'r.pdf') RETURNING id`, org.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func expenseWithReceipt(t *testing.T, e *testkit.Env, org core.Org, category string, amount core.Cents, on time.Time, propertyID *int64) {
	t.Helper()
	file := receipt(t, e, org)
	if _, _, err := recon.CreateExpense(e.Ctx, e.Pool, org.ID, recon.NewExpense{
		SpentOn: on, Description: category, ReceiptFileID: &file,
		Lines: []recon.NewExpenseLine{{CategoryID: categoryID(e, org, category), Amount: amount, PropertyID: propertyID}},
	}); err != nil {
		t.Fatal(err)
	}
}

// paidRent issues a rent invoice for propertyID on issued and pays it in
// full on paid.
func paidRent(e *testkit.Env, org core.Org, tenantID, propertyID int64, issued, paid string) {
	inv := e.Invoice(org, tenantID, testkit.Amount(50000), testkit.Source("rent"), testkit.LineProperty(propertyID), testkit.Issued(testkit.Date(issued)))
	e.Payment(org, inv.ID, 50000, testkit.Date(paid))
}

func TestChecklistAllPass(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	tenant := e.Contact(org, testkit.Kind("tenant"), testkit.Name("Tina"))
	p := e.Property(org)
	e.Lease(org, p.ID, tenant.ID)
	paidRent(e, org, tenant.ID, p.ID, "2026-08-01", "2026-08-05")
	expenseWithReceipt(t, e, org, "Repairs & maintenance", 22000, testkit.Date("2026-09-01"), &p.ID)

	got := checklist(t, e, org, true)
	for _, c := range checklistOrder {
		wantCheck(t, got, c, "pass", 0)
	}
	if r := got["unmatched_bank_lines"]; r.Severity != "blocker" || r.Title == "" || r.Link == "" {
		t.Errorf("unmatched_bank_lines = %+v, want a titled, linked blocker", r)
	}
	if r := got["rent_owing"]; r.Severity != "warning" {
		t.Errorf("rent_owing severity = %q, want warning", r.Severity)
	}
}

func TestChecklistUnmatchedBankLinesFYBoundary(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	e.BankLine(org, testkit.Date("2026-06-30"), -100)
	first := e.BankLine(org, testkit.Date("2026-07-01"), -200)
	e.BankLine(org, testkit.Date("2027-06-30"), 300)
	e.BankLine(org, testkit.Date("2027-07-01"), -400)
	matched := e.BankLine(org, testkit.Date("2026-12-01"), -500)
	if _, err := e.Pool.Exec(e.Ctx, `UPDATE bank_lines SET status = 'matched' WHERE id = $1`, matched); err != nil {
		t.Fatal(err)
	}

	r := wantCheck(t, checklist(t, e, org, true), "unmatched_bank_lines", "fail", 2)
	if r.Severity != "blocker" || len(r.Items) != 2 || r.Items[0].ID != first || r.Items[0].Amount == nil || *r.Items[0].Amount != -200 {
		t.Errorf("items = %+v", r.Items)
	}
	if r.Link != "/reconciliation?status=unmatched&from=2026-07-01&to=2027-06-30" {
		t.Errorf("link = %q", r.Link)
	}
}

func TestChecklistRentDraftsAndOwing(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	tenant := e.Contact(org, testkit.Kind("tenant"), testkit.Name("Tina"))
	p := e.Property(org)
	lease := e.Lease(org, p.ID, tenant.ID)
	paidRent(e, org, tenant.ID, p.ID, "2026-08-01", "2026-08-05")

	draft := e.Invoice(org, tenant.ID, testkit.Amount(50000), testkit.Source("rent"), testkit.LineProperty(p.ID))
	for _, period := range []struct {
		start   string
		invoice *int64
	}{{"2026-09-01", &draft.ID}, {"2026-10-01", nil}, {"2026-06-01", nil}} {
		start := testkit.Date(period.start)
		if _, err := e.Pool.Exec(e.Ctx, `INSERT INTO rent_periods (org_id, lease_id, period_start, period_end, amount_due, invoice_id)
			VALUES ($1, $2, $3, $4, 50000, $5)`, org.ID, lease.ID, start, start.AddDate(0, 0, 6), period.invoice); err != nil {
			t.Fatal(err)
		}
	}

	owing := e.Invoice(org, tenant.ID, testkit.Amount(50000), testkit.Source("rent"), testkit.LineProperty(p.ID), testkit.Issued(testkit.Date("2027-02-15")))
	e.Payment(org, owing.ID, 25000, testkit.Date("2027-02-20"))
	writtenOff := e.Invoice(org, tenant.ID, testkit.Amount(50000), testkit.Source("rent"), testkit.LineProperty(p.ID), testkit.Issued(testkit.Date("2027-01-01")))
	e.Payment(org, writtenOff.ID, 10000, testkit.Date("2027-01-05"))
	if _, err := e.Pool.Exec(e.Ctx, `UPDATE invoices SET status = 'uncollectible', written_off = true, written_off_on = '2027-03-01', written_off_amount = 40000 WHERE id = $1`, writtenOff.ID); err != nil {
		t.Fatal(err)
	}
	e.Invoice(org, tenant.ID, testkit.Amount(50000), testkit.Source("rent"), testkit.LineProperty(p.ID), testkit.Issued(testkit.Date("2027-06-21")))

	got := checklist(t, e, org, true)
	drafts := wantCheck(t, got, "unissued_rent_drafts", "fail", 2)
	if drafts.Severity != "blocker" || drafts.Items[0].Link != "/leases/"+itoa(lease.ID) {
		t.Errorf("drafts = %+v", drafts)
	}
	r := wantCheck(t, got, "rent_owing", "fail", 1)
	if len(r.Items) != 1 || r.Items[0].ID != owing.ID || r.Items[0].Amount == nil || *r.Items[0].Amount != 25000 {
		t.Errorf("rent_owing items = %+v, want invoice %d owing 25000", r.Items, owing.ID)
	}
}

func TestChecklistMissingReceiptsAndCategories(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	p := e.Property(org, testkit.Commercial())
	if _, err := e.Pool.Exec(e.Ctx, `INSERT INTO categories (org_id, name, type, default_gst_code, capital) VALUES ($1, 'Misc', 'expense', 'GST', false)`, org.ID); err != nil {
		t.Fatal(err)
	}
	noReceipt := expense(e, org, "Misc", 5000, testkit.Date("2026-09-01"), &p.ID)
	expense(e, org, "Misc", 5000, testkit.Date("2026-09-02"), nil)
	expense(e, org, "Misc", 5000, testkit.Date("2026-06-30"), &p.ID)
	expenseWithReceipt(t, e, org, "Equipment", 320000, testkit.Date("2026-10-01"), &p.ID)

	got := checklist(t, e, org, true)
	r := wantCheck(t, got, "missing_receipts", "fail", 1)
	if len(r.Items) != 1 || r.Items[0].ID != noReceipt.ID {
		t.Errorf("missing_receipts items = %+v", r.Items)
	}
	if r.Link != "/expenses?missing_receipt=true&property_tagged=true&from=2026-07-01&to=2027-06-30" {
		t.Errorf("missing_receipts link = %q", r.Link)
	}
	u := wantCheck(t, got, "unmapped_categories", "fail", 1)
	if len(u.Items) != 1 || u.Items[0].Label != "Misc" {
		t.Errorf("unmapped items = %+v", u.Items)
	}
	wantCheck(t, got, "capital_lines_review", "fail", 1)
}

func TestChecklistNoRentAndDepreciation(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	tenant := e.Contact(org, testkit.Kind("tenant"), testkit.Name("Tina"))
	let := e.Property(org, testkit.PropertyName("Let"))
	idle := e.Property(org, testkit.PropertyName("Idle"))
	e.Property(org, testkit.PropertyName("Vacant"))
	e.Lease(org, let.ID, tenant.ID)
	e.Lease(org, idle.ID, tenant.ID)
	ended := e.Property(org, testkit.PropertyName("Sold"))
	sold := e.Lease(org, ended.ID, tenant.ID, func(l *property.NewLease) { l.StartDate = testkit.Date("2025-01-06") })
	if _, err := property.TerminateLease(e.Ctx, e.Pool, org.ID, sold.ID, testkit.Date("2026-06-29")); err != nil {
		t.Fatal(err)
	}
	paidRent(e, org, tenant.ID, let.ID, "2026-08-01", "2026-08-05")
	item := aircon(let.ID)
	item.Amounts = []property.DepreciationAmount{{FY: 2026, Amount: 45000}}
	if _, err := property.CreateDepreciationItem(e.Ctx, e.Pool, org.ID, item); err != nil {
		t.Fatal(err)
	}

	got := checklist(t, e, org, true)
	r := wantCheck(t, got, "no_rent_received", "fail", 1)
	if len(r.Items) != 1 || r.Items[0].PropertyID == nil || *r.Items[0].PropertyID != idle.ID || r.Items[0].Label != "Idle" {
		t.Errorf("no_rent items = %+v, want Idle", r.Items)
	}
	d := wantCheck(t, got, "missing_depreciation", "fail", 1)
	if len(d.Items) != 1 || d.Items[0].Link != "/properties/"+itoa(let.ID)+"/depreciation?fy=2027" {
		t.Errorf("missing_depreciation items = %+v", d.Items)
	}
}

func TestChecklistBorrowingThreshold(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	p := e.Property(org)
	expenseWithReceipt(t, e, org, "Borrowing costs", 6000, testkit.Date("2026-08-01"), &p.ID)
	expenseWithReceipt(t, e, org, "Borrowing costs", 4000, testkit.Date("2026-08-02"), &p.ID)
	wantCheck(t, checklist(t, e, org, true), "borrowing_costs_over_100", "pass", 0)

	expenseWithReceipt(t, e, org, "Borrowing costs", 1, testkit.Date("2026-08-03"), &p.ID)
	r := wantCheck(t, checklist(t, e, org, true), "borrowing_costs_over_100", "fail", 1)
	if len(r.Items) != 1 || r.Items[0].Amount == nil || *r.Items[0].Amount != 10001 || r.Items[0].PropertyID == nil || *r.Items[0].PropertyID != p.ID || r.Items[0].Link != "/properties/"+itoa(p.ID)+"/bills?fy=2027" {
		t.Errorf("items = %+v", r.Items)
	}
}

func TestChecklistReconDisabled(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	e.BankLine(org, testkit.Date("2026-08-01"), -100)
	got := checklist(t, e, org, false)
	for _, c := range []string{"unmatched_bank_lines", "missing_receipts", "unmapped_categories", "capital_lines_review", "borrowing_costs_over_100"} {
		wantCheck(t, got, c, "unavailable", 0)
	}
	for _, c := range []string{"unissued_rent_drafts", "rent_owing", "no_rent_received", "missing_depreciation"} {
		wantCheck(t, got, c, "pass", 0)
	}
}

func TestChecklistItemCap(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	for i := 0; i < 25; i++ {
		e.BankLine(org, testkit.Date("2026-08-01").AddDate(0, 0, i), -100)
	}
	r := wantCheck(t, checklist(t, e, org, true), "unmatched_bank_lines", "fail", 25)
	if len(r.Items) != 20 {
		t.Errorf("items = %d, want capped at 20", len(r.Items))
	}
}

func TestChecklistOtherOrgIsolated(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	other := e.Org("other")
	e.BankLine(other, testkit.Date("2026-08-01"), -100)
	op := e.Property(other)
	expense(e, other, "Repairs & maintenance", 5000, testkit.Date("2026-09-01"), &op.ID)
	got := checklist(t, e, org, true)
	for _, c := range checklistOrder {
		wantCheck(t, got, c, "pass", 0)
	}
}

// TestChecklistRouteReconGating covers the handler passing the
// reconciliation module's on/off state through to Checklist.
func TestChecklistRouteReconGating(t *testing.T) {
	e := testkit.New(t)
	org, s := e.OwnerSession("acme", e.Handler(testkit.Modules(map[string]bool{"reconciliation": false})))
	e.BankLine(org, testkit.Date("2026-08-01"), -100)

	rr := s.Do("GET", "/api/v1/orgs/acme/rental-reports/checklist?fy=2027", nil)
	if rr.Code != 200 {
		t.Fatalf("status %d: %s", rr.Code, rr.Body)
	}
	var body struct {
		Checks []property.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(rr.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Checks) != len(checklistOrder) || body.Checks[0].Check != "unmatched_bank_lines" || body.Checks[0].Status != "unavailable" {
		t.Fatalf("checks = %+v", body.Checks)
	}
}

// TestChecklistPeriodicRollover covers a lease whose fixed term ended
// before the year without a termination: it continues periodic, so a
// year with no rent received is still flagged.
func TestChecklistPeriodicRollover(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	tenant := e.Contact(org, testkit.Kind("tenant"), testkit.Name("Tina"))
	p := e.Property(org, testkit.PropertyName("Rolled over"))
	e.Lease(org, p.ID, tenant.ID, func(l *property.NewLease) {
		l.StartDate = testkit.Date("2025-01-06")
		l.EndDate = ptr(testkit.Date("2026-06-29"))
	})

	r := wantCheck(t, checklist(t, e, org, true), "no_rent_received", "fail", 1)
	if len(r.Items) != 1 || r.Items[0].Label != "Rolled over" {
		t.Errorf("items = %+v", r.Items)
	}
}

// TestChecklistMissedRentRun covers rent periods the rent run never
// recorded at all: they are due by today under the lease schedule but have
// no rent_periods row, so they count as never invoiced.
func TestChecklistMissedRentRun(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	tenant := e.Contact(org, testkit.Kind("tenant"), testkit.Name("Tina"))
	p := e.Property(org, testkit.PropertyName("Cottage"))
	lease := e.Lease(org, p.ID, tenant.ID)
	issued := e.Invoice(org, tenant.ID, testkit.Amount(50000), testkit.Source("rent"), testkit.LineProperty(p.ID), testkit.Issued(testkit.Date("2026-07-06")))
	if _, err := e.Pool.Exec(e.Ctx, `INSERT INTO rent_periods (org_id, lease_id, period_start, period_end, amount_due, invoice_id)
		VALUES ($1, $2, '2026-07-06', '2026-07-12', 50000, $3)`, org.ID, lease.ID, issued.ID); err != nil {
		t.Fatal(err)
	}

	results, err := property.Checklist(e.Ctx, e.Pool, org.ID, checklistFY, testkit.Date("2026-08-01"), true)
	if err != nil {
		t.Fatal(err)
	}
	r := results[1]
	if r.Check != "unissued_rent_drafts" || r.Status != "fail" || r.Count != 3 {
		t.Fatalf("unissued_rent_drafts = %+v, want 3 missing weekly periods (13, 20, 27 July)", r)
	}
	if r.Items[0].Date == nil || *r.Items[0].Date != "2026-07-13" || r.Items[0].Link != "/leases/"+itoa(lease.ID) || r.Items[0].Amount == nil || *r.Items[0].Amount != 50000 {
		t.Errorf("first item = %+v", r.Items[0])
	}
}

// unexplained runs only the unexplained_days check for fy as of today,
// without the reconciliation module.
func unexplained(t *testing.T, e *testkit.Env, org core.Org, fy int, today string) property.CheckResult {
	t.Helper()
	results, err := property.Checklist(e.Ctx, e.Pool, org.ID, fy, testkit.Date(today), false)
	if err != nil {
		t.Fatal(err)
	}
	return results[len(results)-1]
}

func TestChecklistUnexplainedDays(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	tenant := e.Contact(org, testkit.Kind("tenant"), testkit.Name("Tina"))
	gap := e.Property(org, testkit.PropertyName("Gap"))
	covered := e.Property(org, testkit.PropertyName("Covered"))
	bought := e.Property(org, testkit.PropertyName("Bought"))
	e.Lease(org, gap.ID, tenant.ID, testkit.Start(testkit.Date("2026-07-13")))
	lease := e.Lease(org, covered.ID, tenant.ID)
	if _, err := property.TerminateLease(e.Ctx, e.Pool, org.ID, lease.ID, testkit.Date("2026-09-30")); err != nil {
		t.Fatal(err)
	}
	e.OwnerStay(org, covered.ID, "2026-10-01", "", 10000)
	if _, err := e.Pool.Exec(e.Ctx, `UPDATE properties SET settlement_date = '2026-08-01' WHERE id = $1`, bought.ID); err != nil {
		t.Fatal(err)
	}

	// Bought has one day, its settlement; Gap is empty for 1 to 12 July.
	r := unexplained(t, e, org, 2027, "2026-08-01")
	if r.Check != "unexplained_days" || r.Title != "Days with no lease or owner stay" || r.Severity != "warning" || r.Status != "fail" || r.Count != 2 {
		t.Fatalf("result = %+v", r)
	}
	for i, want := range []struct {
		id          int64
		label, date string
	}{{gap.ID, "Gap: 12 days", "2026-07-01"}, {bought.ID, "Bought: 1 day", "2026-08-01"}} {
		it := r.Items[i]
		if it.ID != want.id || it.Label != want.label || it.Date == nil || *it.Date != want.date || it.Link != "/properties/"+itoa(want.id)+"?fy=2027" {
			t.Errorf("item %d = %+v, want %+v", i, it, want)
		}
	}
	// Only days up to today count, and none in a year that hasn't started.
	if r := unexplained(t, e, org, 2027, "2026-07-02"); r.Count != 1 || r.Items[0].Label != "Gap: 2 days" {
		t.Errorf("early in the year = %+v", r)
	}
	if r := unexplained(t, e, org, 2028, "2026-08-01"); r.Status != "pass" {
		t.Errorf("a future year = %+v", r)
	}
}
