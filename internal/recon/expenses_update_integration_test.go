//go:build integration

package recon_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/module"
	"shigoto/internal/property"
	"shigoto/internal/recon"
	"shigoto/internal/testkit"
)

// plumber creates a single-line $100 "Repairs & maintenance" expense.
func plumber(t *testing.T, e *testkit.Env, org core.Org) recon.Expense {
	t.Helper()
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")
	exp, _, err := recon.CreateExpense(e.Ctx, e.Pool, org.ID, recon.NewExpense{
		SpentOn: testkit.Date("2026-11-01"), Description: "Plumber",
		Lines: []recon.NewExpenseLine{{CategoryID: repairs.ID, Amount: 10000}},
	})
	if err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}
	return exp
}

func linkToBankLine(t *testing.T, e *testkit.Env, org core.Org, exp recon.Expense) int64 {
	t.Helper()
	lineID := testBankLineID(t, e.Pool, org.ID, -10000, testkit.Date("2026-11-01"), "PLUMBER")
	if _, err := e.Pool.Exec(e.Ctx, "UPDATE expenses SET bank_line_id = $1 WHERE id = $2", lineID, exp.ID); err != nil {
		t.Fatalf("linking expense: %v", err)
	}
	return lineID
}

func update(e *testkit.Env, org core.Org, id int64, p recon.ExpensePatch) (recon.Expense, []string, error) {
	var got recon.Expense
	var warnings []string
	err := module.RunInTx(e.Ctx, e.Pool, func(tx pgx.Tx) error {
		var err error
		got, warnings, err = recon.UpdateExpense(e.Ctx, tx, org.ID, id, p)
		return err
	})
	return got, warnings, err
}

func ptr[T any](v T) *T { return &v }

func TestUpdateExpenseHeaderOnly(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	exp := plumber(t, e, org)

	got, _, err := update(e, org, exp.ID, recon.ExpensePatch{
		Description: ptr("Plumber - burst pipe"), SpentOn: ptr(testkit.Date("2026-11-03")),
	})
	if err != nil {
		t.Fatalf("UpdateExpense: %v", err)
	}
	if got.Description != "Plumber - burst pipe" || !got.SpentOn.Equal(testkit.Date("2026-11-03")) {
		t.Fatalf("header = %q %v", got.Description, got.SpentOn)
	}
	if len(got.Lines) != 1 || got.Lines[0].ID != exp.Lines[0].ID {
		t.Fatalf("lines = %+v, want the original line %d untouched", got.Lines, exp.Lines[0].ID)
	}
}

func TestUpdateExpenseReplacesLines(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	e.Settings(org, testkit.GSTRegistered(true))
	exp := plumber(t, e, org)
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")
	water := categoryByName(t, e.Pool, org.ID, "Water")

	got, _, err := update(e, org, exp.ID, recon.ExpensePatch{Lines: &[]recon.NewExpenseLine{
		{CategoryID: repairs.ID, Amount: 6600},
		{CategoryID: water.ID, Amount: 3400},
	}})
	if err != nil {
		t.Fatalf("UpdateExpense: %v", err)
	}
	if len(got.Lines) != 2 || got.Lines[0].Amount+got.Lines[1].Amount != 10000 {
		t.Fatalf("lines = %+v", got.Lines)
	}
	if got.Lines[0].GSTCode != core.GST || got.Lines[0].GSTAmount != 600 || got.Lines[1].GSTCode != core.FRE || got.Lines[1].GSTAmount != 0 {
		t.Fatalf("gst = %+v", got.Lines)
	}
	stored, err := recon.GetExpense(e.Ctx, e.Pool, org.ID, exp.ID)
	if err != nil || len(stored.Lines) != 2 {
		t.Fatalf("stored = %+v, %v", stored, err)
	}
}

func TestUpdateExpenseEmptyLinesRejected(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	exp := plumber(t, e, org)

	_, _, err := update(e, org, exp.ID, recon.ExpensePatch{Lines: &[]recon.NewExpenseLine{}})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	stored, _ := recon.GetExpense(e.Ctx, e.Pool, org.ID, exp.ID)
	if len(stored.Lines) != 1 {
		t.Fatalf("lines after rejected update = %d, want 1", len(stored.Lines))
	}
}

func TestUpdateExpenseBlankDescriptionRejected(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	exp := plumber(t, e, org)

	if _, _, err := update(e, org, exp.ID, recon.ExpensePatch{Description: ptr("")}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestUpdateExpenseOtherOrgNotFound(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	other := e.Org("other")
	exp := plumber(t, e, org)

	if _, _, err := update(e, other, exp.ID, recon.ExpensePatch{Description: ptr("x")}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestUpdateMatchedExpenseTotalChangeRejected(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	exp := plumber(t, e, org)
	linkToBankLine(t, e, org, exp)
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")

	before := e.Snapshot("expenses", "expense_lines")
	_, _, err := update(e, org, exp.ID, recon.ExpensePatch{Lines: &[]recon.NewExpenseLine{{CategoryID: repairs.ID, Amount: 12000}}})
	wantPublicConflict(t, err, "expense is linked to a bank line; unmatch the line first to change amounts")
	if after := e.Snapshot("expenses", "expense_lines"); after != before {
		t.Fatalf("rejected update changed rows:\nbefore %s\nafter  %s", before, after)
	}
}

func TestUpdateMatchedExpenseResplitAllowed(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	exp := plumber(t, e, org)
	lineID := linkToBankLine(t, e, org, exp)
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")
	water := categoryByName(t, e.Pool, org.ID, "Water")

	got, _, err := update(e, org, exp.ID, recon.ExpensePatch{
		Description: ptr("Plumber and water"),
		Lines: &[]recon.NewExpenseLine{
			{CategoryID: repairs.ID, Amount: 6000},
			{CategoryID: water.ID, Amount: 4000},
		},
	})
	if err != nil {
		t.Fatalf("UpdateExpense: %v", err)
	}
	if got.BankLineID == nil || *got.BankLineID != lineID || len(got.Lines) != 2 {
		t.Fatalf("got = %+v", got)
	}
}

func TestUpdatePayoutFeeExpenseRejected(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	e.Settings(org, testkit.GSTRegistered(true))
	_, feeExpenseID := matchFeePayout(e, org)

	_, _, err := update(e, org, feeExpenseID, recon.ExpensePatch{Description: ptr("renamed")})
	wantPublicConflict(t, err, "this is a Stripe payout fee; unmatch the payout instead")
}

func TestUpdateExpenseResidentialForcesINP(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	e.Settings(org, testkit.GSTRegistered(true))
	exp := plumber(t, e, org)
	p := e.Property(org, testkit.Residential())
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")

	got, warnings, err := update(e, org, exp.ID, recon.ExpensePatch{Lines: &[]recon.NewExpenseLine{
		{CategoryID: repairs.ID, Amount: 10000, PropertyID: &p.ID},
	}})
	if err != nil {
		t.Fatalf("UpdateExpense: %v", err)
	}
	if got.Lines[0].GSTCode != core.INP || got.Lines[0].GSTAmount != 0 {
		t.Fatalf("line = %+v, want INP with no GST", got.Lines[0])
	}
	if len(warnings) != 1 || warnings[0] != "residential property expenses are input-taxed; GST credit not claimed" {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestUpdateExpenseSupplierNullVsAbsent(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	supplier := e.Contact(org, testkit.Kind("supplier"), testkit.Name("Pipes Pty"))
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")
	exp, _, err := recon.CreateExpense(e.Ctx, e.Pool, org.ID, recon.NewExpense{
		SpentOn: testkit.Date("2026-11-01"), Description: "Plumber", SupplierContactID: &supplier.ID,
		Lines: []recon.NewExpenseLine{{CategoryID: repairs.ID, Amount: 10000}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, _, err := update(e, org, exp.ID, recon.ExpensePatch{Description: ptr("Plumber 2")})
	if err != nil || got.SupplierContactID == nil || *got.SupplierContactID != supplier.ID {
		t.Fatalf("absent supplier: got %v, %v; want kept", got.SupplierContactID, err)
	}
	got, _, err = update(e, org, exp.ID, recon.ExpensePatch{SupplierContactID: recon.OptionalID{Set: true}})
	if err != nil || got.SupplierContactID != nil {
		t.Fatalf("null supplier: got %v, %v; want cleared", got.SupplierContactID, err)
	}
}

func TestOptionalIDJSON(t *testing.T) {
	var body struct {
		A recon.OptionalID `json:"a"`
		B recon.OptionalID `json:"b"`
		C recon.OptionalID `json:"c"`
	}
	if err := json.Unmarshal([]byte(`{"a": null, "b": 7}`), &body); err != nil {
		t.Fatal(err)
	}
	if !body.A.Set || body.A.Value != nil {
		t.Errorf("null = %+v, want set and nil", body.A)
	}
	if !body.B.Set || body.B.Value == nil || *body.B.Value != 7 {
		t.Errorf("7 = %+v, want set to 7", body.B)
	}
	if body.C.Set {
		t.Errorf("absent = %+v, want unset", body.C)
	}
}

func TestPatchExpenseRouteAudits(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	owner := e.User("owner@example.com")
	e.Member(owner, org, auth.Owner)
	s := e.Login(owner, e.Handler())
	exp := plumber(t, e, org)

	rr := s.Do(http.MethodPatch, fmt.Sprintf("/api/v1/orgs/acme/expenses/%d", exp.ID), map[string]any{"description": "Plumber - fixed"})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rr.Code, rr.Body)
	}
	var body struct {
		Description string   `json:"description"`
		Total       int64    `json:"total"`
		Warnings    []string `json:"warnings"`
	}
	if err := json.Unmarshal(rr.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Description != "Plumber - fixed" || body.Total != 10000 || body.Warnings == nil {
		t.Fatalf("body = %s", rr.Body)
	}

	var actor *int64
	var diff []byte
	if err := e.Pool.QueryRow(e.Ctx, `SELECT actor_user_id, diff FROM audit_log WHERE org_id = $1 AND entity = 'expense' AND entity_id = $2 AND action = 'update'`, org.ID, exp.ID).Scan(&actor, &diff); err != nil {
		t.Fatalf("reading audit_log: %v", err)
	}
	if actor == nil || *actor != owner.ID {
		t.Fatalf("actor = %v, want %d", actor, owner.ID)
	}
	var d struct {
		Before struct{ Description string } `json:"before"`
		After  struct{ Description string } `json:"after"`
	}
	if err := json.Unmarshal(diff, &d); err != nil {
		t.Fatal(err)
	}
	if d.Before.Description != "Plumber" || d.After.Description != "Plumber - fixed" {
		t.Fatalf("diff = %s", diff)
	}
}

// TestListExpensesMissingReceiptPropertyTagged covers the pre-lodgement
// checklist's fix link: only expenses with no receipt and at least one
// property-tagged line match both filters.
func TestListExpensesMissingReceiptPropertyTagged(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	p := e.Property(org)
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")
	var fileID int64
	if err := e.Pool.QueryRow(e.Ctx, `INSERT INTO files (org_id, sha256, mime, size_bytes, original_name) VALUES ($1, 'x', 'application/pdf', 1, 'r.pdf') RETURNING id`, org.ID).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	mk := func(desc string, receipt *int64, property *int64) int64 {
		exp, _, err := recon.CreateExpense(e.Ctx, e.Pool, org.ID, recon.NewExpense{
			SpentOn: testkit.Date("2026-11-01"), Description: desc, ReceiptFileID: receipt,
			Lines: []recon.NewExpenseLine{{CategoryID: repairs.ID, Amount: 1000}, {CategoryID: repairs.ID, Amount: 500, PropertyID: property}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return exp.ID
	}
	want := mk("no receipt, property", nil, &p.ID)
	mk("receipt, property", &fileID, &p.ID)
	mk("no receipt, no property", nil, nil)
	mk("receipt, no property", &fileID, nil)

	got, err := recon.ListExpenses(e.Ctx, e.Pool, org.ID, recon.ExpenseFilter{MissingReceipt: true, PropertyTagged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != want || len(got[0].Lines) != 2 {
		t.Fatalf("got %+v, want only expense %d with both lines", got, want)
	}
	missing, _ := recon.ListExpenses(e.Ctx, e.Pool, org.ID, recon.ExpenseFilter{MissingReceipt: true})
	if len(missing) != 2 {
		t.Fatalf("missing-receipt only = %d, want 2", len(missing))
	}
}

// TestUpdateExpenseWarnsOnDepreciationLink covers re-splitting an expense
// a depreciation item records as its purchase: the item keeps pointing at
// the expense, so the edit warns that the item needs checking.
func TestUpdateExpenseWarnsOnDepreciationLink(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	p := e.Property(org, testkit.Commercial())
	equipment := categoryByName(t, e.Pool, org.ID, "Equipment")
	repairs := categoryByName(t, e.Pool, org.ID, "Repairs & maintenance")
	exp, _, err := recon.CreateExpense(e.Ctx, e.Pool, org.ID, recon.NewExpense{
		SpentOn: testkit.Date("2026-08-10"), Description: "Aircon",
		Lines: []recon.NewExpenseLine{{CategoryID: equipment.ID, Amount: 320000, PropertyID: &p.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := property.CreateDepreciationItem(e.Ctx, e.Pool, org.ID, property.DepreciationItem{
		PropertyID: p.ID, Name: "Aircon", Type: "plant_equipment", InstalledOn: testkit.Date("2026-08-10"), ExpenseID: &exp.ID,
	}); err != nil {
		t.Fatal(err)
	}

	_, warnings, err := update(e, org, exp.ID, recon.ExpensePatch{Description: ptr("Aircon unit")})
	if err != nil || len(warnings) != 0 {
		t.Fatalf("header-only edit: warnings %v, err %v; want none", warnings, err)
	}
	_, warnings, err = update(e, org, exp.ID, recon.ExpensePatch{Lines: &[]recon.NewExpenseLine{{CategoryID: repairs.ID, Amount: 320000, PropertyID: &p.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || warnings[0] != "this expense is linked to a depreciation item; check the item still matches its lines" {
		t.Fatalf("warnings = %v", warnings)
	}
}
