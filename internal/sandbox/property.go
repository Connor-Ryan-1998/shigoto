package sandbox

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
	"shigoto/internal/property"
)

func seedProperties(ctx context.Context, tx pgx.Tx, orgID int64, today time.Time, tenant, otherTenant int64, main bool) ([]property.Property, error) {
	definitions := []struct {
		name, address string
		residential   bool
		frequency     property.Frequency
		rent          core.Cents
		ended         bool
	}{
		{"River Cottage", "12 Example Street, Brisbane QLD", true, property.Weekly, 52000, false},
		{"Garden Terrace", "24 Sample Avenue, Brisbane QLD", true, property.Fortnightly, 98000, false},
		{"Market Studio", "3 Demo Lane, Brisbane QLD", false, property.Monthly, 180000, false},
		{"Previous Home", "8 Fiction Road, Brisbane QLD", true, property.Weekly, 45000, true},
	}
	if !main {
		definitions = definitions[:1]
	}
	var properties []property.Property
	for i, def := range definitions {
		p, err := property.CreateProperty(ctx, tx, orgID, property.Property{
			Name: def.name, Address: def.address, Kind: "house", Residential: def.residential,
		})
		if err != nil {
			return nil, err
		}
		properties = append(properties, p)
		contact := tenant
		if main && (i == 1 || i == 2) {
			contact = otherTenant
		}
		start := today.AddDate(0, 0, -84)
		end := today.AddDate(1, 0, 0)
		if def.ended {
			start, end = today.AddDate(0, 0, -168), today.AddDate(0, 0, -91)
		}
		lease, err := property.CreateLease(ctx, tx, orgID, property.NewLease{
			PropertyID: p.ID, Tenants: []property.NewLeaseTenant{{ContactID: contact, Primary: true}},
			StartDate: start, EndDate: &end, Frequency: def.frequency, RentAmount: def.rent, BondAmount: 208000,
		})
		if err != nil {
			return nil, err
		}
		if def.ended {
			lease, err = property.TerminateLease(ctx, tx, orgID, lease.ID, end)
			if err != nil {
				return nil, err
			}
		} else {
			if _, _, err := property.CreateRentChange(ctx, tx, orgID, lease.ID, today.AddDate(0, 0, -28), def.rent+2500); err != nil {
				return nil, err
			}
			if _, err := property.CreateCharge(ctx, tx, orgID, lease.ID, property.NewCharge{
				Description: "Water usage", Amount: 1500, StartDate: start,
			}); err != nil {
				return nil, err
			}
			lease, err = property.GetLease(ctx, tx, orgID, lease.ID)
			if err != nil {
				return nil, err
			}
		}
		code := "INP"
		if !def.residential {
			code = "GST"
		}
		periods := property.PeriodsToInvoice(lease.ToTerms(), today, 7)
		states := []string{"paid", "paid", "partial", "overdue", "draft"}
		for j, period := range periods {
			lines := []core.NewLine{{Description: fmt.Sprintf("Rent %s–%s", period.Start.Format("2006-01-02"), period.End.Format("2006-01-02")),
				QuantityMilli: 1000, UnitAmount: period.Rent, GSTCode: code, PropertyID: &p.ID}}
			for _, charge := range period.Charges {
				lines = append(lines, core.NewLine{Description: charge.Description, QuantityMilli: 1000, UnitAmount: charge.Amount, GSTCode: code, PropertyID: &p.ID})
			}
			state := states[j%len(states)]
			if main && i == 0 {
				if j == 0 {
					state = "write_off"
				} else if j == 1 {
					state = "recovered"
				}
			}
			if period.Start.After(today) {
				state = "draft"
			}
			inv, err := seedInvoice(ctx, tx, orgID, core.NewInvoice{
				ContactID: contact, Source: "rent", DueOn: &period.Start, Lines: lines,
			}, today, state)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO rent_periods (org_id,lease_id,period_start,period_end,amount_due,invoice_id) VALUES ($1,$2,$3,$4,$5,$6)`,
				orgID, lease.ID, period.Start, period.End, int64(inv.Total), inv.ID); err != nil {
				return nil, err
			}
		}
		bond, err := seedInvoice(ctx, tx, orgID, core.NewInvoice{
			ContactID: contact, Source: "bond", DueInDays: 14,
			Lines: []core.NewLine{{Description: "Rental bond — " + p.Name, QuantityMilli: 1000, UnitAmount: lease.BondAmount, GSTCode: "N-T", PropertyID: &p.ID}},
		}, today, "paid")
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE leases SET bond_invoice_id=$1 WHERE id=$2`, bond.ID, lease.ID); err != nil {
			return nil, err
		}
	}
	vacant, err := property.CreateProperty(ctx, tx, orgID, property.Property{Name: "Vacant Apartment", Address: "6 Test Court, Brisbane QLD", Kind: "unit", Residential: true})
	if err != nil {
		return nil, err
	}
	if main {
		// properties is River Cottage, Garden Terrace, Market Studio, Previous Home.
		if err := seedStrata(ctx, tx, orgID, today, properties[1], vacant, properties[2]); err != nil {
			return nil, err
		}
	}
	return properties, nil
}

// seedStrata adds two example strata schemes: one shared by two lots with
// every executive position held (one lot owner can hold them all in QLD),
// and one single-lot scheme with only the secretary position held.
func seedStrata(ctx context.Context, tx pgx.Tx, orgID int64, today time.Time, terrace, vacant, studio property.Property) error {
	examples := []struct {
		scheme     property.StrataScheme
		properties []property.Property
	}{
		{property.StrataScheme{Name: "Garden Terrace Body Corporate", CTSNumber: "54321",
			IsChairperson: true, IsSecretary: true, IsTreasurer: true}, []property.Property{terrace, vacant}},
		{property.StrataScheme{Name: "Market Studio Owners", IsSecretary: true}, []property.Property{studio}},
	}
	for _, ex := range examples {
		s, err := property.CreateStrataScheme(ctx, tx, orgID, ex.scheme)
		if err != nil {
			return err
		}
		for _, p := range ex.properties {
			if err := property.SetPropertyStrataScheme(ctx, tx, orgID, p.ID, &s.ID); err != nil {
				return err
			}
		}
		if s.IsTreasurer {
			if err := seedSinkingFund(ctx, tx, orgID, s.ID, today); err != nil {
				return err
			}
		}
	}
	return nil
}

// seedSinkingFund gives a treasurer scheme an asset register (one item
// overdue, one due beyond the 15-year horizon), one recorded work, and
// forecast settings with the current year's levy already adopted. Due years
// are relative to today's FY so the example stays current.
func seedSinkingFund(ctx context.Context, tx pgx.Tx, orgID, schemeID int64, today time.Time) error {
	y1 := property.YearOneFY(today, property.DefaultFYStartMonth)
	assets := []property.StrataAsset{
		{Location: "Roof", WorkType: "Repair", Description: "Roof membrane and flashings (progressive)", LifeYears: 25, NextDueFY: y1 + 8, ReplacementCost: 3800000},
		{Location: "External", WorkType: "Repaint", Description: "Paint external surfaces", LifeYears: 12, NextDueFY: y1 + 3, ReplacementCost: 2450000},
		{Location: "Security", WorkType: "Replace / repair", Description: "Intercom system", LifeYears: 15, NextDueFY: y1 - 1, ReplacementCost: 420000,
			Notes: "Handsets failing; quotes requested."},
		{Location: "Siteworks", WorkType: "Repair", Description: "Driveways, pathways and pavements", LifeYears: 20, NextDueFY: y1 + 11, ReplacementCost: 680000},
		{Location: "Electrical", WorkType: "Replace", Description: "Lighting fixtures (progressive)", LifeYears: 6, NextDueFY: y1 + 2, ReplacementCost: 260000},
		{Location: "Siteworks", WorkType: "Rejuvenate", Description: "Gardens and grounds", LifeYears: 5, NextDueFY: y1 + 1, ReplacementCost: 180000},
		{Location: "General Allowances", WorkType: "Repair", Description: "Plumbing / pipework (allowance)", LifeYears: 5, NextDueFY: y1, ReplacementCost: 240000},
		{Location: "Electrical", WorkType: "Replace / repair", Description: "Switchboard", LifeYears: 30, NextDueFY: y1 + 20, ReplacementCost: 1450000},
	}
	var gardens int64
	for _, a := range assets {
		created, err := property.CreateStrataAsset(ctx, tx, orgID, schemeID, a)
		if err != nil {
			return err
		}
		if a.Description == "Gardens and grounds" {
			gardens = created.ID
		}
	}
	// Completed four FYs ago, so a five-year life rolls to next FY.
	if _, _, err := property.RecordStrataAssetWork(ctx, tx, orgID, schemeID, gardens, property.StrataAssetWork{
		CompletedOn: time.Date(y1-4, time.September, 15, 0, 0, 0, 0, time.UTC), ActualCost: 165000, Note: "Replanted front beds.",
	}); err != nil {
		return err
	}
	_, err := property.PutStrataForecastSettings(ctx, tx, orgID, schemeID, property.StrataForecastSettings{
		FYStartMonth: property.DefaultFYStartMonth, OpeningBalance: 4200000,
		OpeningAsAt: time.Date(y1, time.July, 1, 0, 0, 0, 0, time.UTC),
		InflationBP: 350, InterestBP: 200, TaxBP: 3000, HorizonYears: 15, Method: property.LevySmooth,
		Overrides: map[int]core.Cents{y1: 600000},
	})
	return err
}
