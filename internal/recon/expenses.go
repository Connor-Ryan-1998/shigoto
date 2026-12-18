package recon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/billing"
	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/timesheets"
)

// maxExpenseLineAmount is the largest amount (in cents) an expense line may
// carry, matching the ceiling invoice lines already use.
const maxExpenseLineAmount = 100_000_000_000

// residentialGSTWarning is added whenever a line is tagged to a residential
// property: no GST credit is claimed on residential property expenses, so
// the line is forced to INP regardless of its category's default or an
// explicit gst_code.
const residentialGSTWarning = "residential property expenses are input-taxed; GST credit not claimed"

// NewExpense is the input to CreateExpense.
type NewExpense struct {
	SpentOn           time.Time
	SupplierContactID *int64
	Description       string
	ReceiptFileID     *int64
	Lines             []NewExpenseLine
}

// NewExpenseLine is one line of a NewExpense. A nil GSTCode means "use the
// category's default". PropertyID and ProjectID are mutually exclusive.
type NewExpenseLine struct {
	CategoryID int64
	Amount     core.Cents
	GSTCode    *core.GSTCode
	PropertyID *int64
	ProjectID  *int64
}

// ExpenseLine is a stored, resolved expense line: its GST code is always
// set (the category default or the caller's override, forced to INP for a
// residential property) and its GST amount is already calculated.
type ExpenseLine struct {
	ID         int64
	OrgID      int64
	ExpenseID  int64
	CategoryID int64
	Amount     core.Cents
	GSTCode    core.GSTCode
	GSTAmount  core.Cents
	PropertyID *int64
	ProjectID  *int64
}

// Expense is a (possibly split-category) business expense, optionally tied
// to a receipt file and/or a reconciled bank line.
type Expense struct {
	ID                int64
	OrgID             int64
	SpentOn           time.Time
	SupplierContactID *int64
	Description       string
	ReceiptFileID     *int64
	BankLineID        *int64
	CreatedAt         time.Time
	Lines             []ExpenseLine
}

// ExpenseFilter narrows ListExpenses. A nil/false field means "don't filter
// on this". CategoryID, PropertyID and ProjectID match against any of an
// expense's lines, since those are per-line, not per-expense.
type ExpenseFilter struct {
	From, To                          *time.Time
	CategoryID, PropertyID, ProjectID *int64
	Unlinked                          bool
	// MissingReceipt keeps expenses with no receipt file attached.
	MissingReceipt bool
	// PropertyTagged keeps expenses with at least one property-tagged line.
	PropertyTagged bool
}

// CreateExpense validates in and inserts an expense with its lines for
// orgID, returning any non-fatal warnings alongside the created expense
// (e.g. a residential property line forced to INP). It returns
// core.ErrInvalidInput if in has no lines, or if any referenced category,
// contact, receipt file, property or project doesn't belong to orgID.
func CreateExpense(ctx context.Context, q core.Querier, orgID int64, in NewExpense) (Expense, []string, error) {
	if len(in.Lines) == 0 {
		return Expense{}, nil, fmt.Errorf("%w: expense must have at least one line", core.ErrInvalidInput)
	}
	if err := validateExpenseHeader(ctx, q, orgID, in.Description, in.SpentOn, in.SupplierContactID, in.ReceiptFileID); err != nil {
		return Expense{}, nil, err
	}

	resolved, warnings, err := resolveExpenseLines(ctx, q, orgID, in.Lines)
	if err != nil {
		return Expense{}, nil, err
	}

	exp := Expense{
		OrgID: orgID, SpentOn: in.SpentOn, SupplierContactID: in.SupplierContactID,
		Description: in.Description, ReceiptFileID: in.ReceiptFileID,
	}
	if err := q.QueryRow(ctx, `
		INSERT INTO expenses (org_id, spent_on, supplier_contact_id, description, receipt_file_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`,
		orgID, in.SpentOn, in.SupplierContactID, in.Description, in.ReceiptFileID,
	).Scan(&exp.ID, &exp.CreatedAt); err != nil {
		return Expense{}, nil, err
	}

	if exp.Lines, err = insertExpenseLines(ctx, q, orgID, exp.ID, resolved); err != nil {
		return Expense{}, nil, err
	}

	if warnings == nil {
		warnings = []string{}
	}
	return exp, warnings, nil
}

// validateExpenseHeader checks an expense's header fields for orgID: a
// non-empty description and spent_on, and a supplier contact and receipt
// file (when set) that belong to orgID. It returns core.ErrInvalidInput
// otherwise.
func validateExpenseHeader(ctx context.Context, q core.Querier, orgID int64, description string, spentOn time.Time, supplierID, receiptID *int64) error {
	if description == "" {
		return fmt.Errorf("%w: description is required", core.ErrInvalidInput)
	}
	if spentOn.IsZero() {
		return fmt.Errorf("%w: spent_on is required", core.ErrInvalidInput)
	}

	if supplierID != nil {
		if _, err := core.GetContact(ctx, q, orgID, *supplierID); err != nil {
			if errors.Is(err, core.ErrNotFound) {
				return fmt.Errorf("%w: supplier_contact_id not found", core.ErrInvalidInput)
			}
			return err
		}
	}
	if receiptID != nil {
		if _, err := core.GetFile(ctx, q, orgID, *receiptID); err != nil {
			if errors.Is(err, core.ErrNotFound) {
				return fmt.Errorf("%w: receipt_file_id not found", core.ErrInvalidInput)
			}
			return err
		}
	}
	return nil
}

// resolveExpenseLines validates lines for orgID and resolves each one's GST
// code and amount: the category's default or the caller's override, forced
// to INP on a residential property, with GST calculated only for a
// GST-registered org. It returns the residential warning (once) when any
// line was forced. It returns core.ErrInvalidInput if lines is empty or any
// referenced category, property or project doesn't belong to orgID.
func resolveExpenseLines(ctx context.Context, q core.Querier, orgID int64, lines []NewExpenseLine) ([]ExpenseLine, []string, error) {
	if len(lines) == 0 {
		return nil, nil, fmt.Errorf("%w: expense must have at least one line", core.ErrInvalidInput)
	}
	settings, err := core.GetSettings(ctx, q, orgID)
	if err != nil {
		return nil, nil, err
	}

	var warnings []string
	var anyResidential bool
	resolved := make([]ExpenseLine, len(lines))
	for i, l := range lines {
		if l.Amount <= 0 || int64(l.Amount) > maxExpenseLineAmount {
			return nil, nil, fmt.Errorf("%w: line %d: amount must be from 1 to %d", core.ErrInvalidInput, i, maxExpenseLineAmount)
		}
		if l.PropertyID != nil && l.ProjectID != nil {
			return nil, nil, fmt.Errorf("%w: line %d: set at most one of property_id or project_id", core.ErrInvalidInput, i)
		}

		cat, err := GetCategory(ctx, q, orgID, l.CategoryID)
		if err != nil {
			if errors.Is(err, core.ErrNotFound) {
				return nil, nil, fmt.Errorf("%w: line %d: category_id not found", core.ErrInvalidInput, i)
			}
			return nil, nil, err
		}
		if cat.Type != "expense" {
			return nil, nil, fmt.Errorf("%w: line %d: category_id must be an expense category", core.ErrInvalidInput, i)
		}

		var residential bool
		if l.PropertyID != nil {
			prop, err := property.GetProperty(ctx, q, orgID, *l.PropertyID)
			if err != nil {
				if errors.Is(err, core.ErrNotFound) {
					return nil, nil, fmt.Errorf("%w: line %d: property_id not found", core.ErrInvalidInput, i)
				}
				return nil, nil, err
			}
			residential = prop.Residential
		}
		if l.ProjectID != nil {
			if _, err := timesheets.GetProject(ctx, q, orgID, *l.ProjectID); err != nil {
				if errors.Is(err, core.ErrNotFound) {
					return nil, nil, fmt.Errorf("%w: line %d: project_id not found", core.ErrInvalidInput, i)
				}
				return nil, nil, err
			}
		}

		code := cat.DefaultGSTCode
		if l.GSTCode != nil {
			code = *l.GSTCode
		}
		if code != "" {
			if _, err := core.ParseGSTCode(string(code)); err != nil {
				return nil, nil, fmt.Errorf("%w: line %d: %v", core.ErrInvalidInput, i, err)
			}
		}
		if residential {
			code = core.INP
			anyResidential = true
		}
		if code == "" {
			return nil, nil, fmt.Errorf("%w: line %d: gst_code required; category has no default", core.ErrInvalidInput, i)
		}

		var gstAmount core.Cents
		if settings.GSTRegistered {
			gstAmount = core.GSTInInclusive(l.Amount, code)
		}

		resolved[i] = ExpenseLine{
			CategoryID: l.CategoryID, Amount: l.Amount, GSTCode: code, GSTAmount: gstAmount,
			PropertyID: l.PropertyID, ProjectID: l.ProjectID,
		}
	}
	// One warning per expense, not one per residential line, so a
	// multi-line expense with several residential-tagged lines doesn't
	// repeat the same text.
	if anyResidential {
		warnings = append(warnings, residentialGSTWarning)
	}

	return resolved, warnings, nil
}

// insertExpenseLines stores resolved as expenseID's lines, returning them
// with their new IDs.
func insertExpenseLines(ctx context.Context, q core.Querier, orgID, expenseID int64, resolved []ExpenseLine) ([]ExpenseLine, error) {
	out := make([]ExpenseLine, 0, len(resolved))
	for _, l := range resolved {
		l.OrgID = orgID
		l.ExpenseID = expenseID
		if err := q.QueryRow(ctx, `
			INSERT INTO expense_lines (org_id, expense_id, category_id, amount, gst_code, gst_amount, property_id, project_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id`,
			orgID, expenseID, l.CategoryID, int64(l.Amount), string(l.GSTCode), int64(l.GSTAmount), l.PropertyID, l.ProjectID,
		).Scan(&l.ID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}

	return out, nil
}

const expenseColumns = `id, org_id, spent_on, supplier_contact_id, description, receipt_file_id, bank_line_id, created_at`

func scanExpense(row pgx.Row) (Expense, error) {
	var e Expense
	err := row.Scan(&e.ID, &e.OrgID, &e.SpentOn, &e.SupplierContactID, &e.Description, &e.ReceiptFileID, &e.BankLineID, &e.CreatedAt)
	return e, err
}

const expenseLineColumns = `id, org_id, expense_id, category_id, amount, gst_code, gst_amount, property_id, project_id`

func scanExpenseLine(row pgx.Row) (ExpenseLine, error) {
	var l ExpenseLine
	var amount, gstAmount int64
	var code string
	err := row.Scan(&l.ID, &l.OrgID, &l.ExpenseID, &l.CategoryID, &amount, &code, &gstAmount, &l.PropertyID, &l.ProjectID)
	l.Amount = core.Cents(amount)
	l.GSTCode = core.GSTCode(code)
	l.GSTAmount = core.Cents(gstAmount)
	return l, err
}

func listExpenseLines(ctx context.Context, q core.Querier, orgID, expenseID int64) ([]ExpenseLine, error) {
	rows, err := q.Query(ctx, `SELECT `+expenseLineColumns+` FROM expense_lines WHERE org_id = $1 AND expense_id = $2 ORDER BY id`, orgID, expenseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	lines := []ExpenseLine{}
	for rows.Next() {
		l, err := scanExpenseLine(rows)
		if err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

// GetExpense looks up an expense (with its lines) by id, scoped to orgID.
// It returns core.ErrNotFound if no such expense exists in that org.
func GetExpense(ctx context.Context, q core.Querier, orgID, id int64) (Expense, error) {
	row := q.QueryRow(ctx, `SELECT `+expenseColumns+` FROM expenses WHERE org_id = $1 AND id = $2`, orgID, id)
	e, err := scanExpense(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Expense{}, core.ErrNotFound
	}
	if err != nil {
		return Expense{}, err
	}
	lines, err := listExpenseLines(ctx, q, orgID, e.ID)
	if err != nil {
		return Expense{}, err
	}
	e.Lines = lines
	return e, nil
}

// ListExpenses lists orgID's expenses matching filter, each with its
// lines.
func ListExpenses(ctx context.Context, q core.Querier, orgID int64, filter ExpenseFilter) ([]Expense, error) {
	sql := `SELECT DISTINCT e.id, e.org_id, e.spent_on, e.supplier_contact_id, e.description, e.receipt_file_id, e.bank_line_id, e.created_at FROM expenses e`
	needsLineJoin := filter.CategoryID != nil || filter.PropertyID != nil || filter.ProjectID != nil
	if needsLineJoin {
		sql += ` JOIN expense_lines l ON l.expense_id = e.id`
	}
	sql += ` WHERE e.org_id = $1`
	args := []any{orgID}
	if filter.From != nil {
		args = append(args, *filter.From)
		sql += fmt.Sprintf(" AND e.spent_on >= $%d", len(args))
	}
	if filter.To != nil {
		args = append(args, *filter.To)
		sql += fmt.Sprintf(" AND e.spent_on <= $%d", len(args))
	}
	if filter.CategoryID != nil {
		args = append(args, *filter.CategoryID)
		sql += fmt.Sprintf(" AND l.category_id = $%d", len(args))
	}
	if filter.PropertyID != nil {
		args = append(args, *filter.PropertyID)
		sql += fmt.Sprintf(" AND l.property_id = $%d", len(args))
	}
	if filter.ProjectID != nil {
		args = append(args, *filter.ProjectID)
		sql += fmt.Sprintf(" AND l.project_id = $%d", len(args))
	}
	if filter.Unlinked {
		sql += " AND e.bank_line_id IS NULL"
	}
	if filter.MissingReceipt {
		sql += " AND e.receipt_file_id IS NULL"
	}
	if filter.PropertyTagged {
		sql += " AND EXISTS (SELECT 1 FROM expense_lines pl WHERE pl.org_id = e.org_id AND pl.expense_id = e.id AND pl.property_id IS NOT NULL)"
	}
	sql += " ORDER BY e.spent_on, e.id"

	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	expenses := []Expense{}
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		expenses = append(expenses, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	for i := range expenses {
		lines, err := listExpenseLines(ctx, q, orgID, expenses[i].ID)
		if err != nil {
			return nil, err
		}
		expenses[i].Lines = lines
	}
	return expenses, nil
}

// DeleteExpense deletes orgID's expense id (cascading to its lines) and
// audits what was deleted, with billing.ActorFrom(ctx) as the actor. The
// expense row is locked FOR UPDATE first, so a concurrent MatchExpense
// either links it before this sees it (409) or finds it gone (404) - never
// a deleted expense behind a "matched" line. It returns core.ErrNotFound
// if no such expense exists in that org, or core.ErrInvalidState (409,
// with a core.PublicError message) if the expense is linked to a bank
// line or is a payout's Stripe fee expense.
func DeleteExpense(ctx context.Context, q core.Querier, orgID, id int64) error {
	var bankLineID *int64
	err := q.QueryRow(ctx, `SELECT bank_line_id FROM expenses WHERE org_id = $1 AND id = $2 FOR UPDATE`, orgID, id).Scan(&bankLineID)
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ErrNotFound
	}
	if err != nil {
		return err
	}
	if bankLineID != nil {
		return &core.PublicError{Err: core.ErrInvalidState, Msg: "expense is linked to a bank line; unmatch the line first"}
	}
	var isFeeExpense bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM payouts WHERE org_id = $1 AND fee_expense_id = $2)`, orgID, id).Scan(&isFeeExpense); err != nil {
		return err
	}
	if isFeeExpense {
		return &core.PublicError{Err: core.ErrInvalidState, Msg: "this is a Stripe payout fee; unmatch the payout instead"}
	}

	exp, err := GetExpense(ctx, q, orgID, id)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `DELETE FROM expenses WHERE org_id = $1 AND id = $2`, orgID, id); err != nil {
		return err
	}

	lines := make([]map[string]any, len(exp.Lines))
	for i, l := range exp.Lines {
		lines[i] = map[string]any{
			"category_id": l.CategoryID, "amount": int64(l.Amount),
			"gst_code": string(l.GSTCode), "gst_amount": int64(l.GSTAmount),
		}
	}
	return core.Audit(ctx, q, orgID, billing.ActorFrom(ctx), "expense", id, "delete", map[string]any{
		"spent_on": exp.SpentOn.Format("2006-01-02"), "description": exp.Description, "lines": lines,
	})
}

// matchedTotalConflict is the 409 for changing a bank-matched expense's
// total, which would no longer equal its bank line.
const matchedTotalConflict = "expense is linked to a bank line; unmatch the line first to change amounts"

// OptionalID is a nullable ID field in a partial update: Set is false when
// the field was absent (keep the stored value), and true with a nil Value
// when it was explicitly null (clear it).
type OptionalID struct {
	Set   bool
	Value *int64
}

// UnmarshalJSON records that the field was present, accepting null or an
// integer.
func (o *OptionalID) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var v int64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// ExpensePatch is the input to UpdateExpense. A nil pointer (or unset
// OptionalID) keeps the stored value. Lines, when non-nil, replaces every
// line of the expense.
type ExpensePatch struct {
	SpentOn           *time.Time
	Description       *string
	SupplierContactID OptionalID
	ReceiptFileID     OptionalID
	Lines             *[]NewExpenseLine
}

// UpdateExpense applies p to orgID's expense id, re-validating every field
// with CreateExpense's rules, and audits the before/after with
// billing.ActorFrom(ctx) as the actor. The expense row is locked FOR UPDATE
// first, as DeleteExpense does. A bank-matched expense may be edited -
// including re-splitting its lines - only if its total stays equal to its
// bank line's; a Stripe payout fee expense can't be edited at all. It
// returns core.ErrNotFound if no such expense exists in that org,
// core.ErrInvalidInput for invalid fields, and core.ErrInvalidState (409,
// with a core.PublicError message) for the two conflicts.
func UpdateExpense(ctx context.Context, q core.Querier, orgID, id int64, p ExpensePatch) (Expense, []string, error) {
	var bankLineID *int64
	err := q.QueryRow(ctx, `SELECT bank_line_id FROM expenses WHERE org_id = $1 AND id = $2 FOR UPDATE`, orgID, id).Scan(&bankLineID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Expense{}, nil, core.ErrNotFound
	}
	if err != nil {
		return Expense{}, nil, err
	}
	var isFeeExpense bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM payouts WHERE org_id = $1 AND fee_expense_id = $2)`, orgID, id).Scan(&isFeeExpense); err != nil {
		return Expense{}, nil, err
	}
	if isFeeExpense {
		return Expense{}, nil, &core.PublicError{Err: core.ErrInvalidState, Msg: "this is a Stripe payout fee; unmatch the payout instead"}
	}

	before, err := GetExpense(ctx, q, orgID, id)
	if err != nil {
		return Expense{}, nil, err
	}
	after := before
	if p.SpentOn != nil {
		after.SpentOn = *p.SpentOn
	}
	if p.Description != nil {
		after.Description = *p.Description
	}
	if p.SupplierContactID.Set {
		after.SupplierContactID = p.SupplierContactID.Value
	}
	if p.ReceiptFileID.Set {
		after.ReceiptFileID = p.ReceiptFileID.Value
	}
	if err := validateExpenseHeader(ctx, q, orgID, after.Description, after.SpentOn, after.SupplierContactID, after.ReceiptFileID); err != nil {
		return Expense{}, nil, err
	}

	warnings := []string{}
	if p.Lines != nil {
		resolved, w, err := resolveExpenseLines(ctx, q, orgID, *p.Lines)
		if err != nil {
			return Expense{}, nil, err
		}
		if bankLineID != nil && linesTotal(resolved) != linesTotal(before.Lines) {
			return Expense{}, nil, &core.PublicError{Err: core.ErrInvalidState, Msg: matchedTotalConflict}
		}
		if w != nil {
			warnings = w
		}
		if linesChanged(before.Lines, resolved) {
			var linked bool
			if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM depreciation_items WHERE org_id = $1 AND expense_id = $2)`, orgID, id).Scan(&linked); err != nil {
				return Expense{}, nil, err
			}
			if linked {
				warnings = append(warnings, depreciationLinkWarning)
			}
		}
		if _, err := q.Exec(ctx, `DELETE FROM expense_lines WHERE org_id = $1 AND expense_id = $2`, orgID, id); err != nil {
			return Expense{}, nil, err
		}
		if after.Lines, err = insertExpenseLines(ctx, q, orgID, id, resolved); err != nil {
			return Expense{}, nil, err
		}
	}

	if _, err := q.Exec(ctx, `
		UPDATE expenses SET spent_on = $3, description = $4, supplier_contact_id = $5, receipt_file_id = $6
		WHERE org_id = $1 AND id = $2`,
		orgID, id, after.SpentOn, after.Description, after.SupplierContactID, after.ReceiptFileID,
	); err != nil {
		return Expense{}, nil, err
	}

	if err := core.Audit(ctx, q, orgID, billing.ActorFrom(ctx), "expense", id, "update", map[string]any{
		"before": expenseAuditState(before), "after": expenseAuditState(after),
	}); err != nil {
		return Expense{}, nil, err
	}
	return after, warnings, nil
}

// depreciationLinkWarning is returned when an edit changes the lines of an
// expense a depreciation item records as its purchase: the item still
// points at the expense, so a re-categorised capital line could otherwise
// be both deducted and depreciated.
const depreciationLinkWarning = "this expense is linked to a depreciation item; check the item still matches its lines"

// linesChanged reports whether after differs from before in any line's
// category, amount, GST code, property or project (in order).
func linesChanged(before, after []ExpenseLine) bool {
	if len(before) != len(after) {
		return true
	}
	for i := range before {
		b, a := before[i], after[i]
		if b.CategoryID != a.CategoryID || b.Amount != a.Amount || b.GSTCode != a.GSTCode ||
			!sameID(b.PropertyID, a.PropertyID) || !sameID(b.ProjectID, a.ProjectID) {
			return true
		}
	}
	return false
}

func sameID(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func linesTotal(lines []ExpenseLine) core.Cents {
	var total core.Cents
	for _, l := range lines {
		total += l.Amount
	}
	return total
}

// expenseAuditState is the audited shape of an expense in an update diff.
func expenseAuditState(e Expense) map[string]any {
	lines := make([]map[string]any, len(e.Lines))
	for i, l := range e.Lines {
		lines[i] = map[string]any{
			"category_id": l.CategoryID, "amount": int64(l.Amount),
			"gst_code": string(l.GSTCode), "gst_amount": int64(l.GSTAmount),
			"property_id": l.PropertyID, "project_id": l.ProjectID,
		}
	}
	return map[string]any{
		"spent_on": e.SpentOn.Format("2006-01-02"), "description": e.Description,
		"supplier_contact_id": e.SupplierContactID, "receipt_file_id": e.ReceiptFileID,
		"lines": lines,
	}
}
