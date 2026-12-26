//go:build integration

package sandbox

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"shigoto/internal/auth"
	"shigoto/internal/property"
	"shigoto/internal/recon"
	"shigoto/internal/storage"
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
		"unexplained_days":         "Empty Unit: 132 days", // 1 July to 9 November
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

// TestSandboxOwnerStays proves the owner-stay examples show each state on
// the Item 21 report, whenever in the year the sandbox is populated.
func TestSandboxOwnerStays(t *testing.T) {
	for _, day := range []time.Time{testDay, testkit.Date("2026-07-01")} {
		t.Run(day.Format(time.DateOnly), func(t *testing.T) {
			e := testkit.New(t)
			result, err := Populate(e.Ctx, e.Pool, storage.NewDisk(t.TempDir()), day)
			if err != nil {
				t.Fatal(err)
			}
			main := result.Orgs[0]
			user := e.User("report-reader@example.com")
			e.Member(user, main, auth.Owner)
			rr := e.Login(user, e.Handler()).Do(http.MethodGet, "/api/v1/orgs/"+main.Slug+"/rental-reports/item21?fy=2027", nil)
			var body struct {
				Properties []struct {
					Name       string           `json:"name"`
					GrossRent  int64            `json:"gross_rent"`
					Totals     map[string]int64 `json:"totals"`
					Deductions map[string]int64 `json:"deductions"`
					Use        struct {
						ClaimBP int `json:"claim_bp"`
					} `json:"use"`
				} `json:"properties"`
			}
			if err := json.Unmarshal(rr.Body, &body); err != nil || rr.Code != http.StatusOK {
				t.Fatalf("item21: %d %v %s", rr.Code, err, rr.Body)
			}
			seen := 0
			for _, p := range body.Properties {
				switch p.Name {
				case "Shared House":
					seen++
					if p.Use.ClaimBP != 7479 || p.GrossRent == 0 || p.Totals["interest"] == 0 || p.Deductions["interest"] >= p.Totals["interest"] ||
						p.Totals["agent_fees"] == 0 || p.Deductions["agent_fees"] != p.Totals["agent_fees"] {
						t.Errorf("Shared House = %+v", p)
					}
				case "Own Home":
					seen++
					if p.Use.ClaimBP != 0 || p.Totals["council_rates"] == 0 || p.Deductions["council_rates"] != 0 {
						t.Errorf("Own Home = %+v", p)
					}
				case "Empty Unit":
					seen++
					if p.Use.ClaimBP != 10000 || p.Deductions["council_rates"] == 0 {
						t.Errorf("Empty Unit = %+v", p)
					}
				}
			}
			if seen != 3 {
				t.Errorf("found %d of the 3 example properties", seen)
			}

			checks, err := property.Checklist(e.Ctx, e.Pool, main.ID, 2027, day, true)
			if err != nil {
				t.Fatal(err)
			}
			unexplained := checks[len(checks)-1]
			has := func(name string) bool {
				return slices.ContainsFunc(unexplained.Items, func(it property.CheckItem) bool { return strings.HasPrefix(it.Label, name+": ") })
			}
			if !has("Empty Unit") || has("Shared House") || has("Own Home") {
				t.Errorf("unexplained days = %+v", unexplained.Items)
			}

			if n := count(t, e.Pool, `SELECT count(*) FROM expenses e JOIN expense_lines l ON l.expense_id = e.id JOIN properties p ON p.id = l.property_id
				WHERE p.name IN ('Shared House', 'Own Home', 'Empty Unit') AND e.receipt_file_id IS NULL`); n != 0 {
				t.Errorf("%d owner-stay example bills have no receipt", n)
			}

			// Populating again replaces the stays rather than adding to them.
			if !day.Equal(testDay) {
				return
			}
			before := count(t, e.Pool, `SELECT count(*) FROM owner_stays`)
			mustExec(t, e.Pool, `DELETE FROM memberships WHERE user_id = $1`, user.ID)
			if _, err := Populate(e.Ctx, e.Pool, storage.NewDisk(t.TempDir()), day); err != nil {
				t.Fatal(err)
			}
			if after := count(t, e.Pool, `SELECT count(*) FROM owner_stays`); before != 2 || after != before {
				t.Errorf("owner stays = %d, then %d after repopulating; want 2", before, after)
			}
		})
	}
}
