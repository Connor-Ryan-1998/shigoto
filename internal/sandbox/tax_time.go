package sandbox

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/recon"
)

// seedTaxTime gives the main sandbox org one record for each
// pre-lodgement check that the general scenarios don't already trip, so
// the Reports page checklist fails every check for the current financial
// year:
//
//   - Aircon install: a capital Equipment expense on River Cottage, linked
//     to a depreciation item (re-splitting it warns about the link)
//   - Loan establishment fee: borrowing costs over $100 on River Cottage
//   - Locksmith: a custom category with no Item 21 label
//   - Hot water system: Garden Terrace depreciation entered last year only
//   - Harbour Flat: a lease whose last three weeks were never rent-run
//   - Bayside Unit: a fixed term that rolled over to periodic, with every
//     rent invoice this year unpaid
//   - Shared House, Own Home, Empty Unit: see seedOwnerStays
//
// Dates are clamped to the financial year's start, so a run early in the
// year still lands every record in it.
func seedTaxTime(ctx context.Context, tx pgx.Tx, orgID int64, today time.Time, properties []property.Property) error {
	from, to := property.FYRange(7, today)
	fy := to.Year()
	recent := func(days int) time.Time {
		if d := today.AddDate(0, 0, -days); d.After(from) {
			return d
		}
		return from
	}
	category := func(name string) (int64, error) {
		var id int64
		err := tx.QueryRow(ctx, `SELECT id FROM categories WHERE org_id=$1 AND name=$2`, orgID, name).Scan(&id)
		return id, err
	}
	equipment, err := category("Equipment")
	if err != nil {
		return err
	}
	borrowing, err := category("Borrowing costs")
	if err != nil {
		return err
	}
	locksmith, err := recon.CreateCategory(ctx, tx, orgID, "Locksmith", "expense", core.GST, false, nil)
	if err != nil {
		return err
	}
	river, garden, market := properties[0], properties[1], properties[2]
	expense := func(description string, spentOn time.Time, categoryID int64, amount core.Cents, propertyID int64) (recon.Expense, error) {
		e, _, err := recon.CreateExpense(ctx, tx, orgID, recon.NewExpense{
			SpentOn: spentOn, Description: description,
			Lines: []recon.NewExpenseLine{{CategoryID: categoryID, Amount: amount, PropertyID: &propertyID}},
		})
		return e, err
	}
	aircon, err := expense("Aircon install", recent(20), equipment, 352000, river.ID)
	if err != nil {
		return err
	}
	cost := core.Cents(320000)
	if _, err := property.CreateDepreciationItem(ctx, tx, orgID, property.DepreciationItem{
		PropertyID: river.ID, Name: "Split system air conditioner", Type: "plant_equipment",
		InstalledOn: aircon.SpentOn, Cost: &cost, ExpenseID: &aircon.ID,
		Amounts: []property.DepreciationAmount{{FY: fy, Amount: 42000}},
	}); err != nil {
		return err
	}
	if _, err := expense("Loan establishment fee", recent(40), borrowing, 65000, river.ID); err != nil {
		return err
	}
	if _, err := expense("Locksmith call-out", recent(10), locksmith.ID, 18700, market.ID); err != nil {
		return err
	}
	if _, err := property.CreateDepreciationItem(ctx, tx, orgID, property.DepreciationItem{
		PropertyID: garden.ID, Name: "Hot water system", Type: "plant_equipment",
		InstalledOn: from.AddDate(-2, 0, 0),
		Amounts:     []property.DepreciationAmount{{FY: fy - 1, Amount: 31000}},
	}); err != nil {
		return err
	}

	// Harbour Flat: rent-run and paid until three weeks ago, then the run
	// stopped, so the schedule has due periods with no rent_periods row.
	harbourStart := today.AddDate(0, 0, -63)
	if _, err := seedTaxTimeLease(ctx, tx, orgID, today, "Harbour Flat", "5 Example Wharf, Brisbane QLD", property.NewLease{
		StartDate: harbourStart, Frequency: property.Weekly, RentAmount: 61000,
	}, today.AddDate(0, 0, -21), "paid"); err != nil {
		return fmt.Errorf("harbour flat: %w", err)
	}
	// Bayside Unit: the fixed term ended two months ago without a
	// termination, so it continues periodic; paid to last year's end, and
	// every rent invoice since is unpaid.
	baysideEnd := today.AddDate(0, -2, 0)
	paidTo := from.AddDate(0, 0, -1)
	if _, err := seedTaxTimeLease(ctx, tx, orgID, today, "Bayside Unit", "9 Sample Esplanade, Brisbane QLD", property.NewLease{
		// 52 weekly periods before the year starts, so paidTo ends one.
		StartDate: from.AddDate(0, 0, -7*52), EndDate: &baysideEnd, PaidToDate: &paidTo,
		Frequency: property.Weekly, RentAmount: 48000,
	}, today, "overdue"); err != nil {
		return fmt.Errorf("bayside unit: %w", err)
	}
	if err := seedOwnerStays(ctx, tx, orgID, today, from, recent, category, expense); err != nil {
		return fmt.Errorf("owner stays: %w", err)
	}
	return nil
}

// seedOwnerStays adds one property for each way a year's costs can split:
//
//   - Shared House: leased all year, with the owner in half of it for the
//     first half, so shared costs are partly claimable and agent fees fully
//   - Own Home: the owner's home, never leased, so nothing is claimable
//   - Empty Unit: no lease or stay, which the checklist asks about
func seedOwnerStays(ctx context.Context, tx pgx.Tx, orgID int64, today, from time.Time, recent func(int) time.Time,
	category func(string) (int64, error), expense func(string, time.Time, int64, core.Cents, int64) (recon.Expense, error)) error {
	shared, err := seedTaxTimeLease(ctx, tx, orgID, today, "Shared House", "16 Pretend Parade, Brisbane QLD", property.NewLease{
		StartDate: from, Frequency: property.Monthly, RentAmount: 130000,
	}, today, "paid")
	if err != nil {
		return err
	}
	home, err := property.CreateProperty(ctx, tx, orgID, property.Property{Name: "Own Home", Address: "2 Imaginary Court, Brisbane QLD", Kind: "house", Residential: true})
	if err != nil {
		return err
	}
	empty, err := property.CreateProperty(ctx, tx, orgID, property.Property{Name: "Empty Unit", Address: "7 Invented Close, Brisbane QLD", Kind: "unit", Residential: true})
	if err != nil {
		return err
	}
	halfYear := from.AddDate(0, 6, -1)
	for _, stay := range []property.OwnerStay{
		{PropertyID: shared, StartDate: from, EndDate: &halfYear, UseBP: 5000, Notes: "Two of four bedrooms, plus half the shared rooms"},
		{PropertyID: home.ID, StartDate: from.AddDate(-2, 0, 0), UseBP: 10000, Notes: "Our home"},
	} {
		if _, err := property.CreateOwnerStay(ctx, tx, orgID, stay); err != nil {
			return err
		}
	}
	for _, e := range []struct {
		description, category string
		daysAgo               int
		amount                core.Cents
		propertyID            int64
	}{
		{"Home loan interest", "Loan interest", 15, 960000, shared},
		{"Letting fee", "Agent & advertising fees", 25, 66000, shared},
		{"Own home rates", "Council rates", 30, 72000, home.ID},
		{"Empty unit rates", "Council rates", 30, 54000, empty.ID},
	} {
		id, err := category(e.category)
		if err != nil {
			return err
		}
		if _, err := expense(e.description, recent(e.daysAgo), id, e.amount, e.propertyID); err != nil {
			return err
		}
	}
	return nil
}

// seedTaxTimeLease creates a residential property and its lease (in gives
// the dates and rent), then rent-runs it up to runTo, issuing each period's
// invoice in state. It returns the property's ID.
func seedTaxTimeLease(ctx context.Context, tx pgx.Tx, orgID int64, today time.Time, name, address string, in property.NewLease, runTo time.Time, state string) (int64, error) {
	p, err := property.CreateProperty(ctx, tx, orgID, property.Property{Name: name, Address: address, Kind: "unit", Residential: true})
	if err != nil {
		return 0, err
	}
	tenant, err := core.CreateContact(ctx, tx, orgID, core.Contact{Kind: "tenant", Name: name + " tenant (fictional)", Email: "tenant-" + fmt.Sprint(p.ID) + "@example.test"})
	if err != nil {
		return 0, err
	}
	in.PropertyID = p.ID
	in.Tenants = []property.NewLeaseTenant{{ContactID: tenant.ID, Primary: true}}
	lease, err := property.CreateLease(ctx, tx, orgID, in)
	if err != nil {
		return 0, err
	}
	terms := lease.ToTerms()
	terms.PaidTo = lease.PaidToDate
	for _, period := range property.PeriodsToInvoice(terms, runTo, 0) {
		if period.Start.After(today) {
			continue
		}
		inv, err := seedInvoice(ctx, tx, orgID, core.NewInvoice{
			ContactID: tenant.ID, Source: "rent", DueOn: &period.Start,
			Lines: []core.NewLine{{Description: fmt.Sprintf("Rent %s–%s", period.Start.Format("2006-01-02"), period.End.Format("2006-01-02")),
				QuantityMilli: 1000, UnitAmount: period.Rent, GSTCode: "INP", PropertyID: &p.ID}},
		}, today, state)
		if err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO rent_periods (org_id,lease_id,period_start,period_end,amount_due,invoice_id) VALUES ($1,$2,$3,$4,$5,$6)`,
			orgID, lease.ID, period.Start, period.End, int64(inv.Total), inv.ID); err != nil {
			return 0, err
		}
	}
	return p.ID, nil
}
