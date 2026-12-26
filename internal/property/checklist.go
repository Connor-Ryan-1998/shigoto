package property

import (
	"context"
	"fmt"
	"sort"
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
	today    time.Time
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
	// run, when set, computes the check's items in Go instead of sql.
	run      func(ctx context.Context, q core.Querier, r checkRange) ([]CheckItem, error)
	sql      string
	args     func(r checkRange) []any
	link     func(r checkRange) string
	itemLink func(it CheckItem, ref *int64) string
	// itemFY appends ?fy=<year> to each item link, for pages that read it.
	itemFY bool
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
		run: unissuedRent,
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
				AND l.start_date <= $3 AND coalesce(l.termination_date, 'infinity'::date) >= $2)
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
		itemFY:   true,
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
		itemFY:   true,
	},
	{
		key: "unexplained_days", title: "Days with no lease or owner stay", severity: "warning",
		run: unexplainedDays,
	},
}

// Checklist runs every pre-lodgement check for orgID's financial year fy
// (named by its end year), in a fixed order. Checks that need the
// reconciliation module report "unavailable" without querying when
// reconEnabled is false. It never changes data.
//
// today (a UTC-midnight calendar date) bounds the rent schedule: periods
// starting after it aren't due yet, so they aren't flagged.
func Checklist(ctx context.Context, q core.Querier, orgID int64, fy int, today time.Time, reconEnabled bool) ([]CheckResult, error) {
	month, err := reports.OrgFYStartMonth(ctx, q, orgID)
	if err != nil {
		return nil, err
	}
	from, to, err := reports.FinancialYear(fy, month)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrInvalidInput, err)
	}
	r := checkRange{orgID: orgID, fy: fy, from: from, to: to, today: today}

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
		var err error
		if def.run != nil {
			var items []CheckItem
			if items, err = def.run(ctx, q, r); err == nil {
				res.Count = len(items)
				if len(items) > checklistItemCap {
					items = items[:checklistItemCap]
				}
				res.Items = append(res.Items, items...)
			}
		} else {
			err = runCheck(ctx, q, def, r, &res)
		}
		if err != nil {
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
			if def.itemFY {
				it.Link += "?fy=" + strconv.Itoa(r.fy)
			}
		}
		res.Count = total
		res.Items = append(res.Items, it)
	}
	return rows.Err()
}

// unexplainedDays finds properties with days in the year so far that have
// neither a lease nor an owner stay. The reports claim those days in full,
// which is right only if the property was available to rent.
func unexplainedDays(ctx context.Context, q core.Querier, r checkRange) ([]CheckItem, error) {
	props, err := ListProperties(ctx, q, r.orgID)
	if err != nil {
		return nil, err
	}
	to := r.to
	if r.today.Before(to) {
		to = r.today
	}
	use, err := loadYearUse(ctx, q, r.orgID, props, r.from, to, r.today)
	if err != nil {
		return nil, err
	}
	var items []CheckItem
	for _, p := range props {
		days, first := 0, ""
		for _, s := range use[p.ID].Segments {
			if s.State != UseVacant {
				continue
			}
			if days == 0 {
				first = s.From.Format(dateLayout)
			}
			days += s.Days
		}
		if days == 0 {
			continue
		}
		unit := "days"
		if days == 1 {
			unit = "day"
		}
		items = append(items, CheckItem{
			ID: p.ID, Label: fmt.Sprintf("%s: %d %s", p.Name, days, unit), Date: &first, PropertyID: &p.ID,
			Link: "/properties/" + idStr(p.ID) + "?fy=" + strconv.Itoa(r.fy),
		})
	}
	return items, nil
}

// unissuedRent finds the year's rent periods that were never invoiced:
// periods the rent run recorded whose invoice is missing, still a draft or
// voided, and periods the lease schedule says were due by today (or the
// year's end, if earlier) that the rent run never recorded at all - e.g.
// because it didn't run. Paid-through dates and terminations are respected
// through the lease's own schedule (LeaseTerms).
func unissuedRent(ctx context.Context, q core.Querier, r checkRange) ([]CheckItem, error) {
	type key struct {
		lease int64
		start time.Time
	}
	recorded := map[key]bool{}
	var items []CheckItem
	rows, err := q.Query(ctx, `
		SELECT rp.lease_id, rp.period_start, rp.amount_due, pr.id, pr.name, (i.id IS NOT NULL AND i.status NOT IN ('draft', 'void'))
		FROM rent_periods rp
		JOIN leases l ON l.org_id = rp.org_id AND l.id = rp.lease_id
		JOIN properties pr ON pr.org_id = l.org_id AND pr.id = l.property_id
		LEFT JOIN invoices i ON i.org_id = rp.org_id AND i.id = rp.invoice_id
		WHERE rp.org_id = $1 AND rp.period_start BETWEEN $2 AND $3`, r.orgID, r.from, r.to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var leaseID, propertyID, amount int64
		var start time.Time
		var name string
		var invoiced bool
		if err := rows.Scan(&leaseID, &start, &amount, &propertyID, &name, &invoiced); err != nil {
			rows.Close()
			return nil, err
		}
		recorded[key{leaseID, start}] = true
		if !invoiced {
			items = append(items, rentItem(leaseID, propertyID, name, start, amount))
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	asOf := r.to
	if r.today.Before(asOf) {
		asOf = r.today
	}
	leaseRows, err := q.Query(ctx, `
		SELECT l.id FROM leases l
		WHERE l.org_id = $1 AND l.start_date <= $3 AND (l.termination_date IS NULL OR l.termination_date >= $2)
		ORDER BY l.id`, r.orgID, r.from, asOf)
	if err != nil {
		return nil, err
	}
	var leaseIDs []int64
	for leaseRows.Next() {
		var id int64
		if err := leaseRows.Scan(&id); err != nil {
			leaseRows.Close()
			return nil, err
		}
		leaseIDs = append(leaseIDs, id)
	}
	leaseRows.Close()
	if err := leaseRows.Err(); err != nil {
		return nil, err
	}
	for _, leaseID := range leaseIDs {
		lease, err := GetLease(ctx, q, r.orgID, leaseID)
		if err != nil {
			return nil, err
		}
		prop, err := GetProperty(ctx, q, r.orgID, lease.PropertyID)
		if err != nil {
			return nil, err
		}
		terms := lease.ToTerms()
		terms.PaidTo = lease.PaidToDate
		for _, p := range PeriodsToInvoice(terms, asOf, 0) {
			if p.Start.Before(r.from) || recorded[key{leaseID, p.Start}] {
				continue
			}
			items = append(items, rentItem(leaseID, prop.ID, prop.Name, p.Start, int64(periodTotal(p))))
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if *items[i].Date != *items[j].Date {
			return *items[i].Date < *items[j].Date
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

// rentItem is one uninvoiced rent period; its ID is the lease's, and it
// links to the lease's ledger.
func rentItem(leaseID, propertyID int64, name string, start time.Time, amount int64) CheckItem {
	date := start.Format(dateLayout)
	return CheckItem{ID: leaseID, Label: name, Date: &date, Amount: &amount, PropertyID: &propertyID, Link: "/leases/" + idStr(leaseID)}
}
