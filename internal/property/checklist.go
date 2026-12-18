package property

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"shigoto/internal/core"
	"shigoto/internal/reports"
)

// checklistItemCap is how many sample items each check returns; Count
// always carries the full total.
const checklistItemCap = 20

// borrowingThreshold is the ex-GST borrowing-cost total (in cents) above
// which a property's borrowing costs generally have to be spread over five
// years rather than claimed at once.
const borrowingThreshold = 10000

// CheckItem is one record a pre-lodgement check found. Link, when set, is
// the app path (without the /{org} prefix) where it can be fixed.
type CheckItem struct {
	ID         int64   `json:"id"`
	Label      string  `json:"label"`
	Date       *string `json:"date,omitempty"`
	Amount     *int64  `json:"amount,omitempty"`
	PropertyID *int64  `json:"property_id,omitempty"`
	Link       string  `json:"link,omitempty"`
}

// CheckResult is one pre-lodgement check for a financial year. Status is
// "pass" (Count 0), "fail", or "unavailable" when the check needs a module
// that is switched off. Link (without the /{org} prefix) leads to a list of
// the affected records, when one exists.
type CheckResult struct {
	Check    string      `json:"check"`
	Title    string      `json:"title"`
	Severity string      `json:"severity"`
	Status   string      `json:"status"`
	Count    int         `json:"count"`
	Items    []CheckItem `json:"items"`
	Link     string      `json:"link,omitempty"`
}

// checkRange is the financial year a checklist covers.
type checkRange struct {
	orgID    int64
	fy       int
	from, to time.Time
}

func (r checkRange) fromTo() string {
	return "from=" + r.from.Format(dateLayout) + "&to=" + r.to.Format(dateLayout)
}

// checkDef is one check. Its query returns, per item: id, label, date,
// amount, property_id, ref (an extra ID for the item link) and the full
// count via count(*) OVER (), limited to checklistItemCap rows.
type checkDef struct {
	key, title, severity string
	needsRecon           bool
	sql                  string
	args                 func(r checkRange) []any
	link                 func(r checkRange) string
	itemLink             func(it CheckItem, ref *int64) string
}

func orgRange(r checkRange) []any { return []any{r.orgID, r.from, r.to} }

func idStr(v int64) string { return strconv.FormatInt(v, 10) }

var checkDefs = []checkDef{
	{
		key: "unmatched_bank_lines", title: "Bank lines not reconciled", severity: "blocker", needsRecon: true,
		sql: `SELECT bl.id, bl.description, bl.posted_on, bl.amount, NULL::bigint, NULL::bigint, count(*) OVER ()
			FROM bank_lines bl
			WHERE bl.org_id = $1 AND bl.status = 'unmatched' AND bl.posted_on BETWEEN $2 AND $3
			ORDER BY bl.posted_on, bl.id`,
		args: orgRange,
		link: func(r checkRange) string { return "/reconciliation?status=unmatched&" + r.fromTo() },
	},
	{
		key: "unissued_rent_drafts", title: "Rent periods never invoiced", severity: "blocker",
		sql: `SELECT rp.id, pr.name, rp.period_start, rp.amount_due, pr.id, l.id, count(*) OVER ()
			FROM rent_periods rp
			JOIN leases l ON l.org_id = rp.org_id AND l.id = rp.lease_id
			JOIN properties pr ON pr.org_id = l.org_id AND pr.id = l.property_id
			LEFT JOIN invoices i ON i.org_id = rp.org_id AND i.id = rp.invoice_id
			WHERE rp.org_id = $1 AND rp.period_start BETWEEN $2 AND $3
			  AND (rp.invoice_id IS NULL OR i.status = 'draft')
			ORDER BY rp.period_start, rp.id`,
		args:     orgRange,
		itemLink: func(_ CheckItem, ref *int64) string { return "/leases/" + idStr(*ref) },
	},
	{
		key: "rent_owing", title: "Rent still owing", severity: "warning",
		sql: `SELECT i.id, coalesce(pr.name || ' - ', '') || coalesce(i.payment_reference, 'Invoice ' || i.id),
				i.due_date, i.total - coalesce(pay.paid, 0), pr.id, NULL::bigint, count(*) OVER ()
			FROM invoices i
			LEFT JOIN LATERAL (SELECT sum(p.amount) AS paid FROM payments p WHERE p.org_id = i.org_id AND p.invoice_id = i.id) pay ON true
			LEFT JOIN LATERAL (SELECT il.property_id FROM invoice_lines il
				WHERE il.org_id = i.org_id AND il.invoice_id = i.id AND il.property_id IS NOT NULL ORDER BY il.id LIMIT 1) line ON true
			LEFT JOIN properties pr ON pr.org_id = i.org_id AND pr.id = line.property_id
			WHERE i.org_id = $1 AND i.source = 'rent' AND i.status = 'open' AND NOT i.written_off
			  AND i.due_date BETWEEN $2 AND $3 AND i.total - coalesce(pay.paid, 0) > 0
			ORDER BY i.due_date, i.id`,
		args:     orgRange,
		link:     func(checkRange) string { return "/invoices?status=open" },
		itemLink: func(it CheckItem, _ *int64) string { return "/invoices/" + idStr(it.ID) },
	},
	{
		key: "missing_receipts", title: "Property expenses without a receipt", severity: "warning", needsRecon: true,
		sql: `SELECT e.id, e.description, e.spent_on,
				(SELECT sum(el.amount) FROM expense_lines el WHERE el.org_id = e.org_id AND el.expense_id = e.id),
				NULL::bigint, NULL::bigint, count(*) OVER ()
			FROM expenses e
			WHERE e.org_id = $1 AND e.spent_on BETWEEN $2 AND $3 AND e.receipt_file_id IS NULL
			  AND EXISTS (SELECT 1 FROM expense_lines el WHERE el.org_id = e.org_id AND el.expense_id = e.id AND el.property_id IS NOT NULL)
			ORDER BY e.spent_on, e.id`,
		args:     orgRange,
		link:     func(r checkRange) string { return "/expenses?missing_receipt=true&property_tagged=true&" + r.fromTo() },
		itemLink: func(it CheckItem, _ *int64) string { return "/expenses/" + idStr(it.ID) },
	},
	{
		key: "unmapped_categories", title: "Categories with no Item 21 label (counted as Sundry)", severity: "warning", needsRecon: true,
		sql: `SELECT c.id, c.name, NULL::date, sum(el.amount - el.gst_amount)::bigint, NULL::bigint, NULL::bigint, count(*) OVER ()
			FROM categories c
			JOIN expense_lines el ON el.org_id = c.org_id AND el.category_id = c.id
			JOIN expenses e ON e.org_id = el.org_id AND e.id = el.expense_id
			WHERE c.org_id = $1 AND el.property_id IS NOT NULL AND NOT c.capital AND c.item21_label IS NULL
			  AND e.spent_on BETWEEN $2 AND $3
			GROUP BY c.id, c.name
			ORDER BY c.name`,
		args: orgRange,
		link: func(checkRange) string { return "/reports" },
	},
	{
		key: "no_rent_received", title: "Leased properties with no rent received", severity: "warning",
		sql: `SELECT pr.id, pr.name, NULL::date, NULL::bigint, pr.id, NULL::bigint, count(*) OVER ()
			FROM properties pr
			WHERE pr.org_id = $1
			  AND EXISTS (SELECT 1 FROM leases l WHERE l.org_id = pr.org_id AND l.property_id = pr.id
				AND l.start_date <= $3 AND coalesce(least(l.termination_date, l.end_date), 'infinity'::date) >= $2)
			  AND NOT EXISTS (SELECT 1 FROM payments p
				JOIN invoices i ON i.org_id = p.org_id AND i.id = p.invoice_id
				JOIN invoice_lines il ON il.org_id = i.org_id AND il.invoice_id = i.id
				WHERE p.org_id = pr.org_id AND i.source = 'rent' AND il.property_id = pr.id AND p.paid_on BETWEEN $2 AND $3)
			ORDER BY pr.name, pr.id`,
		args:     orgRange,
		itemLink: func(it CheckItem, _ *int64) string { return "/properties/" + idStr(it.ID) },
	},
	{
		key: "capital_lines_review", title: "Capital items to confirm (not deducted)", severity: "warning", needsRecon: true,
		sql: `SELECT el.id, c.name || ': ' || e.description, e.spent_on, el.amount - el.gst_amount, el.property_id, e.id, count(*) OVER ()
			FROM expense_lines el
			JOIN expenses e ON e.org_id = el.org_id AND e.id = el.expense_id
			JOIN categories c ON c.org_id = el.org_id AND c.id = el.category_id
			WHERE el.org_id = $1 AND el.property_id IS NOT NULL AND c.capital AND e.spent_on BETWEEN $2 AND $3
			ORDER BY e.spent_on, el.id`,
		args:     orgRange,
		itemLink: func(_ CheckItem, ref *int64) string { return "/expenses/" + idStr(*ref) },
	},
	{
		key: "missing_depreciation", title: "Depreciation not entered for the year", severity: "warning",
		sql: `SELECT pr.id, pr.name, NULL::date, NULL::bigint, pr.id, NULL::bigint, count(*) OVER ()
			FROM properties pr
			WHERE pr.org_id = $1
			  AND EXISTS (SELECT 1 FROM depreciation_items di WHERE di.org_id = pr.org_id AND di.property_id = pr.id AND di.installed_on <= $2)
			  AND NOT EXISTS (SELECT 1 FROM depreciation_items di
				JOIN depreciation_amounts da ON da.item_id = di.id
				WHERE di.org_id = pr.org_id AND di.property_id = pr.id AND da.fy = $3)
			ORDER BY pr.name, pr.id`,
		args:     func(r checkRange) []any { return []any{r.orgID, r.to, r.fy} },
		itemLink: func(it CheckItem, _ *int64) string { return "/properties/" + idStr(it.ID) + "/depreciation" },
	},
	{
		key: "borrowing_costs_over_100", title: "Borrowing costs over $100 (usually spread over 5 years)", severity: "warning", needsRecon: true,
		sql: `SELECT pr.id, pr.name, NULL::date, sum(el.amount - el.gst_amount)::bigint, pr.id, NULL::bigint, count(*) OVER ()
			FROM expense_lines el
			JOIN expenses e ON e.org_id = el.org_id AND e.id = el.expense_id
			JOIN categories c ON c.org_id = el.org_id AND c.id = el.category_id
			JOIN properties pr ON pr.org_id = el.org_id AND pr.id = el.property_id
			WHERE el.org_id = $1 AND c.item21_label = 'borrowing' AND NOT c.capital AND e.spent_on BETWEEN $2 AND $3
			GROUP BY pr.id, pr.name
			HAVING sum(el.amount - el.gst_amount) > ` + strconv.Itoa(borrowingThreshold) + `
			ORDER BY pr.name, pr.id`,
		args:     orgRange,
		itemLink: func(it CheckItem, _ *int64) string { return "/properties/" + idStr(it.ID) + "/bills" },
	},
}

// Checklist runs every pre-lodgement check for orgID's financial year fy
// (named by its end year), in a fixed order. Checks that need the
// reconciliation module report "unavailable" without querying when
// reconEnabled is false. It never changes data.
func Checklist(ctx context.Context, q core.Querier, orgID int64, fy int, reconEnabled bool) ([]CheckResult, error) {
	month, err := reports.OrgFYStartMonth(ctx, q, orgID)
	if err != nil {
		return nil, err
	}
	from, to, err := reports.FinancialYear(fy, month)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrInvalidInput, err)
	}
	r := checkRange{orgID: orgID, fy: fy, from: from, to: to}

	out := make([]CheckResult, 0, len(checkDefs))
	for _, def := range checkDefs {
		res := CheckResult{Check: def.key, Title: def.title, Severity: def.severity, Status: "pass", Items: []CheckItem{}}
		if def.link != nil {
			res.Link = def.link(r)
		}
		if def.needsRecon && !reconEnabled {
			res.Status = "unavailable"
			out = append(out, res)
			continue
		}
		if err := runCheck(ctx, q, def, r, &res); err != nil {
			return nil, fmt.Errorf("check %s: %w", def.key, err)
		}
		if res.Count > 0 {
			res.Status = "fail"
		}
		out = append(out, res)
	}
	return out, nil
}

func runCheck(ctx context.Context, q core.Querier, def checkDef, r checkRange, res *CheckResult) error {
	rows, err := q.Query(ctx, def.sql+fmt.Sprintf(" LIMIT %d", checklistItemCap), def.args(r)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var it CheckItem
		var date *time.Time
		var ref *int64
		var total int
		if err := rows.Scan(&it.ID, &it.Label, &date, &it.Amount, &it.PropertyID, &ref, &total); err != nil {
			return err
		}
		if date != nil {
			s := date.Format(dateLayout)
			it.Date = &s
		}
		if def.itemLink != nil {
			it.Link = def.itemLink(it, ref)
		}
		res.Count = total
		res.Items = append(res.Items, it)
	}
	return rows.Err()
}
