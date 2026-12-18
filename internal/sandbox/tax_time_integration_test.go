//go:build integration

package sandbox

import (
	"context"
	"slices"
	"testing"

	"shigoto/internal/property"
	"shigoto/internal/recon"
	"shigoto/internal/testkit"
)

// TestSandboxLodgementChecklist proves the sandbox demonstrates every
// pre-lodgement check: each one fails in sbx-property for the current
// financial year, on the record seeded for it.
func TestSandboxLodgementChecklist(t *testing.T) {
	e := testkit.New(t)
	result := populateTest(t, e.Pool)
	main := result.Orgs[0].ID

	checks, err := property.Checklist(context.Background(), e.Pool, main, 2027, testDay, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"unmatched_bank_lines":     "",
		"unissued_rent_drafts":     "Harbour Flat",
		"rent_owing":               "",
		"missing_receipts":         "",
		"unmapped_categories":      "Locksmith",
		"no_rent_received":         "Bayside Unit",
		"capital_lines_review":     "Equipment: Aircon install",
		"missing_depreciation":     "Garden Terrace",
		"borrowing_costs_over_100": "River Cottage",
	}
	for _, c := range checks {
		label, ok := want[c.Check]
		if !ok {
			t.Errorf("unexpected check %q", c.Check)
			continue
		}
		delete(want, c.Check)
		if c.Status != "fail" {
			t.Errorf("%s: status %s, want fail", c.Check, c.Status)
			continue
		}
		if label != "" && !slices.ContainsFunc(c.Items, func(it property.CheckItem) bool { return it.Label == label }) {
			t.Errorf("%s: no item labelled %q in %+v", c.Check, label, c.Items)
		}
	}
	for check := range want {
		t.Errorf("check %s missing", check)
	}

	// Some expenses carry a receipt, so the "missing receipt" filter shows
	// both states.
	if n := count(t, e.Pool, `SELECT count(*) FROM expenses WHERE org_id=$1 AND receipt_file_id IS NOT NULL`, main); n == 0 {
		t.Error("no sandbox expense has a receipt")
	}
}

// TestSandboxDepreciationLinkWarning proves the aircon expense is linked to
// its depreciation item, so re-splitting it in the Edit dialog warns.
func TestSandboxDepreciationLinkWarning(t *testing.T) {
	e := testkit.New(t)
	result := populateTest(t, e.Pool)
	main := result.Orgs[0].ID

	var expenseID, propertyID, repairs int64
	if err := e.Pool.QueryRow(context.Background(), `SELECT e.id, di.property_id FROM expenses e
		JOIN depreciation_items di ON di.expense_id = e.id WHERE e.org_id=$1 AND e.description='Aircon install'`, main).Scan(&expenseID, &propertyID); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(context.Background(), `SELECT id FROM categories WHERE org_id=$1 AND name='Repairs & maintenance'`, main).Scan(&repairs); err != nil {
		t.Fatal(err)
	}
	expense, err := recon.GetExpense(context.Background(), e.Pool, main, expenseID)
	if err != nil {
		t.Fatal(err)
	}
	_, warnings, err := recon.UpdateExpense(context.Background(), e.Pool, main, expenseID, recon.ExpensePatch{
		Lines: &[]recon.NewExpenseLine{{CategoryID: repairs, Amount: expense.Lines[0].Amount, PropertyID: &propertyID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) == 0 {
		t.Fatal("re-splitting the aircon expense gave no depreciation-link warning")
	}
}
