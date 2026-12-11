//go:build integration

package property_test

import (
	"errors"
	"testing"
	"time"

	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/testkit"
)

func treasurerScheme(e *testkit.Env, org core.Org) property.StrataScheme {
	return e.StrataScheme(org, testkit.Positions(false, false, true))
}

func roofAsset() property.StrataAsset {
	return property.StrataAsset{Location: "Roof", WorkType: "Repair", Description: "Roof tiles",
		LifeYears: 12, NextDueFY: 2030, ReplacementCost: 2326700, Notes: "re-point"}
}

func mustAsset(t *testing.T, e *testkit.Env, org core.Org, schemeID int64, a property.StrataAsset) property.StrataAsset {
	t.Helper()
	got, err := property.CreateStrataAsset(e.Ctx, e.Pool, org.ID, schemeID, a)
	if err != nil {
		t.Fatalf("CreateStrataAsset: %v", err)
	}
	return got
}

func dbToday(t *testing.T, e *testkit.Env) time.Time {
	t.Helper()
	var d time.Time
	if err := e.Pool.QueryRow(e.Ctx, `SELECT current_date`).Scan(&d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestStrataAssetsScopedToOrgAndScheme(t *testing.T) {
	e := testkit.New(t)
	org, other := e.Org("acme"), e.Org("other")
	s, s2 := treasurerScheme(e, org), treasurerScheme(e, org)
	a := mustAsset(t, e, org, s.ID, roofAsset())

	if got, err := property.ListStrataAssets(e.Ctx, e.Pool, org.ID, s.ID); err != nil || len(got) != 1 || got[0].ID != a.ID {
		t.Fatalf("list = %+v, %v", got, err)
	}
	if got, err := property.ListStrataAssets(e.Ctx, e.Pool, org.ID, s2.ID); err != nil || len(got) != 0 {
		t.Fatalf("other scheme list = %+v, %v", got, err)
	}
	if _, err := property.ListStrataAssets(e.Ctx, e.Pool, other.ID, s.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("cross-org list: err = %v, want ErrNotFound", err)
	}
	if _, err := property.CreateStrataAsset(e.Ctx, e.Pool, other.ID, s.ID, roofAsset()); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("cross-org create: err = %v, want ErrNotFound", err)
	}
	moved := a
	if _, err := property.UpdateStrataAsset(e.Ctx, e.Pool, org.ID, s2.ID, moved); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("update via other scheme: err = %v, want ErrNotFound", err)
	}
	if _, err := property.UpdateStrataAsset(e.Ctx, e.Pool, other.ID, s.ID, moved); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("cross-org update: err = %v, want ErrNotFound", err)
	}
	if err := property.DeleteStrataAsset(e.Ctx, e.Pool, org.ID, s2.ID, a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("delete via other scheme: err = %v, want ErrNotFound", err)
	}
	if _, err := property.ListStrataAssetWorks(e.Ctx, e.Pool, other.ID, s.ID, a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("cross-org works: err = %v, want ErrNotFound", err)
	}
	if _, _, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s2.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("record via other scheme: err = %v, want ErrNotFound", err)
	}
}

func TestStrataAssetValidation(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	s := treasurerScheme(e, org)
	for name, mutate := range map[string]func(*property.StrataAsset){
		"blank description": func(a *property.StrataAsset) { a.Description = "  " },
		"blank location":    func(a *property.StrataAsset) { a.Location = "" },
		"zero life":         func(a *property.StrataAsset) { a.LifeYears = 0 },
		"negative cost":     func(a *property.StrataAsset) { a.ReplacementCost = -1 },
		"cost over bound":   func(a *property.StrataAsset) { a.ReplacementCost = 100_000_000_001 },
		"next due too late": func(a *property.StrataAsset) { a.NextDueFY = 2201 },
	} {
		a := roofAsset()
		mutate(&a)
		if _, err := property.CreateStrataAsset(e.Ctx, e.Pool, org.ID, s.ID, a); !errors.Is(err, core.ErrInvalidInput) {
			t.Errorf("%s: err = %v, want ErrInvalidInput", name, err)
		}
	}
	got := mustAsset(t, e, org, s.ID, property.StrataAsset{Location: " Roof ", WorkType: " Repair ", Description: " Gutters ",
		LifeYears: 25, NextDueFY: 2033, ReplacementCost: 526800})
	if got.Location != "Roof" || got.WorkType != "Repair" || got.Description != "Gutters" {
		t.Errorf("not trimmed: %+v", got)
	}
}

func TestRecordWorkRollsNextDue(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	s := treasurerScheme(e, org)
	a := mustAsset(t, e, org, s.ID, roofAsset())

	// No settings saved: FY starts in July.
	w, got, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), ActualCost: 2100000, Note: " done "})
	if err != nil {
		t.Fatalf("RecordStrataAssetWork: %v", err)
	}
	if got.NextDueFY != 2038 || w.ActualCost != 2100000 || w.Note != "done" {
		t.Fatalf("after works: asset %+v work %+v", got, w)
	}

	// Backfilling older history keeps the schedule from the latest renewal.
	if _, err := property.PutStrataForecastSettings(e.Ctx, e.Pool, org.ID, s.ID, validSettings()); err != nil {
		t.Fatal(err)
	}
	_, got, err = property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil || got.NextDueFY != 2038 {
		t.Fatalf("backfilled march completion: next due %d, %v; want 2038 kept", got.NextDueFY, err)
	}
	// A later renewal rolls it again: completed 2027-09-01 is FY 2027 → 2039.
	_, got, err = property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil || got.NextDueFY != 2039 {
		t.Fatalf("later completion: next due %d, %v; want 2039", got.NextDueFY, err)
	}
	works, err := property.ListStrataAssetWorks(e.Ctx, e.Pool, org.ID, s.ID, a.ID)
	if err != nil || len(works) != 3 {
		t.Fatalf("works = %+v, %v", works, err)
	}
	if _, _, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), ActualCost: -1}); !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("negative actual cost: err = %v, want ErrInvalidInput", err)
	}
	if _, _, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), ActualCost: 100_000_000_001}); !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("actual cost over bound: err = %v, want ErrInvalidInput", err)
	}
	if _, _, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID, property.StrataAssetWork{}); !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("missing date: err = %v, want ErrInvalidInput", err)
	}
}

func TestCostUpdatedOnChangesOnlyWithCost(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	s := treasurerScheme(e, org)
	a := mustAsset(t, e, org, s.ID, roofAsset())
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := e.Pool.Exec(e.Ctx, `UPDATE strata_assets SET cost_updated_on = $1 WHERE id = $2`, old, a.ID); err != nil {
		t.Fatal(err)
	}
	a.Notes = "checked"
	got, err := property.UpdateStrataAsset(e.Ctx, e.Pool, org.ID, s.ID, a)
	if err != nil || !got.CostUpdatedOn.Equal(old) || got.Notes != "checked" {
		t.Fatalf("notes edit: %+v, %v", got, err)
	}
	a.ReplacementCost++
	got, err = property.UpdateStrataAsset(e.Ctx, e.Pool, org.ID, s.ID, a)
	if err != nil || !got.CostUpdatedOn.Equal(dbToday(t, e)) {
		t.Fatalf("cost edit: cost_updated_on %v, %v; want today", got.CostUpdatedOn, err)
	}
}

func TestDeleteWorkKeepsNextDue(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	s := treasurerScheme(e, org)
	a := mustAsset(t, e, org, s.ID, roofAsset())
	w, rolled, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if err := property.DeleteStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID, w.ID); err != nil {
		t.Fatal(err)
	}
	if err := property.DeleteStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID, w.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
	list, _ := property.ListStrataAssets(e.Ctx, e.Pool, org.ID, s.ID)
	if len(list) != 1 || list[0].NextDueFY != rolled.NextDueFY {
		t.Fatalf("next due changed after deleting works: %+v", list)
	}
}

func TestDeleteAssetCascadesWorks(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	s := treasurerScheme(e, org)
	a := mustAsset(t, e, org, s.ID, roofAsset())
	if _, _, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID,
		property.StrataAssetWork{CompletedOn: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	if err := property.DeleteStrataAsset(e.Ctx, e.Pool, org.ID, s.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.Pool.QueryRow(e.Ctx, `SELECT count(*) FROM strata_asset_works WHERE asset_id = $1`, a.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("works left: %d, %v", n, err)
	}
	if err := property.DeleteStrataAsset(e.Ctx, e.Pool, org.ID, s.ID, a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

func validSettings() property.StrataForecastSettings {
	return property.StrataForecastSettings{FYStartMonth: 7, OpeningBalance: 3029000,
		OpeningAsAt: time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC), InflationBP: 350, InterestBP: 200, TaxBP: 3000,
		HorizonYears: 15, Floor: 0, Method: property.LevySmooth,
		Overrides: map[int]core.Cents{2025: 310000, 2026: 772000}}
}

func TestForecastSettingsRoundTrip(t *testing.T) {
	e := testkit.New(t)
	org, other := e.Org("acme"), e.Org("other")
	s := treasurerScheme(e, org)

	got, err := property.GetStrataForecastSettings(e.Ctx, e.Pool, org.ID, s.ID)
	if err != nil || got != nil {
		t.Fatalf("unset = %+v, %v; want nil", got, err)
	}
	want := validSettings()
	if _, err := property.PutStrataForecastSettings(e.Ctx, e.Pool, org.ID, s.ID, want); err != nil {
		t.Fatal(err)
	}
	want.Overrides = map[int]core.Cents{2027: 100}
	want.Method = property.LevyAccrual
	if _, err := property.PutStrataForecastSettings(e.Ctx, e.Pool, org.ID, s.ID, want); err != nil {
		t.Fatal(err)
	}
	got, err = property.GetStrataForecastSettings(e.Ctx, e.Pool, org.ID, s.ID)
	if err != nil || got == nil {
		t.Fatalf("get: %+v, %v", got, err)
	}
	if got.Method != property.LevyAccrual || len(got.Overrides) != 1 || got.Overrides[2027] != 100 ||
		!got.OpeningAsAt.Equal(want.OpeningAsAt) || got.InflationBP != 350 || got.HorizonYears != 15 {
		t.Fatalf("round trip = %+v", *got)
	}
	if _, err := property.GetStrataForecastSettings(e.Ctx, e.Pool, other.ID, s.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("cross-org get: err = %v, want ErrNotFound", err)
	}
	for name, mutate := range map[string]func(*property.StrataForecastSettings){
		"month 13":         func(s *property.StrataForecastSettings) { s.FYStartMonth = 13 },
		"no as-at":         func(s *property.StrataForecastSettings) { s.OpeningAsAt = time.Time{} },
		"horizon 9":        func(s *property.StrataForecastSettings) { s.HorizonYears = 9 },
		"horizon 31":       func(s *property.StrataForecastSettings) { s.HorizonYears = 31 },
		"inflation 2001":   func(s *property.StrataForecastSettings) { s.InflationBP = 2001 },
		"tax over 100%":    func(s *property.StrataForecastSettings) { s.TaxBP = 10001 },
		"negative floor":   func(s *property.StrataForecastSettings) { s.Floor = -1 },
		"bad method":       func(s *property.StrataForecastSettings) { s.Method = "average" },
		"negative levy":    func(s *property.StrataForecastSettings) { s.Overrides = map[int]core.Cents{2025: -1} },
		"levy over bound":  func(s *property.StrataForecastSettings) { s.Overrides = map[int]core.Cents{2025: 100_000_000_001} },
		"opening too high": func(s *property.StrataForecastSettings) { s.OpeningBalance = 100_000_000_001 },
		"opening too low":  func(s *property.StrataForecastSettings) { s.OpeningBalance = -100_000_000_001 },
		"floor over bound": func(s *property.StrataForecastSettings) { s.Floor = 100_000_000_001 },
	} {
		bad := validSettings()
		mutate(&bad)
		if _, err := property.PutStrataForecastSettings(e.Ctx, e.Pool, org.ID, s.ID, bad); !errors.Is(err, core.ErrInvalidInput) {
			t.Errorf("%s: err = %v, want ErrInvalidInput", name, err)
		}
	}
	if _, err := property.PutStrataForecastSettings(e.Ctx, e.Pool, other.ID, s.ID, validSettings()); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("cross-org put: err = %v, want ErrNotFound", err)
	}
}

// Works completed after the opening balance date are spent from that
// balance: their actual cost lands in their FY, while earlier works do not.
func TestComputeStrataForecastSpendsRecordedWorks(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	s := treasurerScheme(e, org)
	a := mustAsset(t, e, org, s.ID, property.StrataAsset{Location: "Roof", WorkType: "Repair", Description: "Roof",
		LifeYears: 20, NextDueFY: 2026, ReplacementCost: 800000})
	settings := property.StrataForecastSettings{FYStartMonth: 7, OpeningBalance: 1000000,
		OpeningAsAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), HorizonYears: 10, Floor: 500000,
		Method: property.LevySmooth, Overrides: map[int]core.Cents{2026: 0}}
	if _, err := property.PutStrataForecastSettings(e.Ctx, e.Pool, org.ID, s.ID, settings); err != nil {
		t.Fatal(err)
	}
	for _, w := range []property.StrataAssetWork{
		{CompletedOn: time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC), ActualCost: 111},    // before the balance date
		{CompletedOn: time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC), ActualCost: 800000}, // paid from the balance
	} {
		if _, _, err := property.RecordStrataAssetWork(e.Ctx, e.Pool, org.ID, s.ID, a.ID, w); err != nil {
			t.Fatal(err)
		}
	}
	got, err := property.ComputeStrataForecast(e.Ctx, e.Pool, org.ID, s.ID)
	if err != nil || got == nil {
		t.Fatalf("ComputeStrataForecast = %v, %v", got, err)
	}
	y := got.Result.Years[0]
	if y.RecordedWorks != 800000 || y.Expenditure != 800000 || y.Closing != 200000 {
		t.Fatalf("year 1 = %+v; want 800000 recorded works and closing 200000", y)
	}
	if got.Result.Compliance.Pass {
		t.Fatal("a shortfall after recorded works passed the funding check")
	}
	if len(got.Assets) != 1 || got.Assets[0].ID != a.ID || got.Settings.Floor != 500000 {
		t.Fatalf("inputs = %+v", got)
	}

	none, err := property.ComputeStrataForecast(e.Ctx, e.Pool, org.ID, treasurerScheme(e, org).ID)
	if err != nil || none != nil {
		t.Fatalf("unset forecast = %+v, %v; want nil", none, err)
	}
}
