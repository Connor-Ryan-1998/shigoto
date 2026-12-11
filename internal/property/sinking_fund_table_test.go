package property

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"shigoto/internal/core"
	"shigoto/internal/testkit/table"
)

type forecastSettingsYAML struct {
	FYStartMonth int    `yaml:"fy_start_month"`
	Opening      int64  `yaml:"opening"`
	AsAt         string `yaml:"as_at"`
	InflationBP  int    `yaml:"inflation_bp"`
	InterestBP   int    `yaml:"interest_bp"`
	TaxBP        int    `yaml:"tax_bp"`
	Horizon      int    `yaml:"horizon"`
	Floor        int64  `yaml:"floor"`
	Method       string `yaml:"method"`
	Overrides    []struct {
		FY     int   `yaml:"fy"`
		Amount int64 `yaml:"amount"`
	} `yaml:"overrides"`
	RecordedWorks []struct {
		FY     int   `yaml:"fy"`
		Amount int64 `yaml:"amount"`
	} `yaml:"recorded_works"`
}

type forecastAssetYAML struct {
	ID          int64  `yaml:"id"`
	Description string `yaml:"description"`
	Life        int    `yaml:"life"`
	NextDueFY   int    `yaml:"next_due_fy"`
	Cost        int64  `yaml:"cost"`
}

type forecastYearYAML struct {
	Opening        int64 `yaml:"opening"`
	Levy           int64 `yaml:"levy"`
	Expenditure    int64 `yaml:"expenditure"`
	Interest       int64 `yaml:"interest"`
	Tax            int64 `yaml:"tax"`
	Closing        int64 `yaml:"closing"`
	LevyOverridden bool  `yaml:"levy_overridden"`
}

type complianceYAML struct {
	Pass           bool  `yaml:"pass"`
	FirstFailingFY int   `yaml:"first_failing_fy"`
	WindowFailures []int `yaml:"window_failures"`
	LaterFailures  []int `yaml:"later_failures"`
}

type forecastCase struct {
	Name     string               `yaml:"name"`
	Settings forecastSettingsYAML `yaml:"settings"`
	Assets   []forecastAssetYAML  `yaml:"assets"`
	Want     struct {
		YearOneFY   *int              `yaml:"year_one_fy"`
		Labels      []string          `yaml:"labels"`
		Expenditure []int64           `yaml:"expenditure"`
		Levy        []int64           `yaml:"levy"`
		Recorded    []int64           `yaml:"recorded_works"`
		FirstYear   *forecastYearYAML `yaml:"first_year"`
		Overdue     []int64           `yaml:"overdue"`
		Compliance  *complianceYAML   `yaml:"compliance"`
		SmoothBase  *int64            `yaml:"smooth_base"`
		Items       []struct {
			AssetID     int64   `yaml:"asset_id"`
			Expenditure []int64 `yaml:"expenditure"`
			Accrual     []int64 `yaml:"accrual"`
		} `yaml:"items"`
	} `yaml:"want"`
}

func (y forecastSettingsYAML) build(t *testing.T) ForecastSettings {
	t.Helper()
	s := ForecastSettings{
		FYStartMonth: y.FYStartMonth, OpeningBalance: core.Cents(y.Opening), OpeningAsAt: mustDay(t, y.AsAt),
		InflationBP: y.InflationBP, InterestBP: y.InterestBP, TaxBP: y.TaxBP, HorizonYears: y.Horizon,
		Floor: core.Cents(y.Floor), Method: LevyMethod(y.Method), Overrides: map[int]core.Cents{},
	}
	for _, o := range y.Overrides {
		s.Overrides[o.FY] = core.Cents(o.Amount)
	}
	if y.RecordedWorks != nil {
		s.RecordedWorks = map[int]core.Cents{}
		for _, w := range y.RecordedWorks {
			s.RecordedWorks[w.FY] += core.Cents(w.Amount)
		}
	}
	return s
}

func buildForecastAssets(in []forecastAssetYAML) []ForecastAsset {
	out := make([]ForecastAsset, len(in))
	for i, a := range in {
		out[i] = ForecastAsset{ID: a.ID, LifeYears: a.Life, NextDueFY: a.NextDueFY, Cost: core.Cents(a.Cost)}
	}
	return out
}

func centsOf(xs []core.Cents) []int64 {
	out := make([]int64, len(xs))
	for i, x := range xs {
		out[i] = int64(x)
	}
	return out
}

func yearColumn(r ForecastResult, f func(ForecastYear) core.Cents) []int64 {
	out := make([]int64, len(r.Years))
	for i, y := range r.Years {
		out[i] = int64(f(y))
	}
	return out
}

func TestForecastTable(t *testing.T) {
	const path = "testdata/sinking_fund.yaml"
	for _, c := range table.Load[forecastCase](t, path) {
		t.Run(c.Name, func(t *testing.T) {
			s := c.Settings.build(t)
			got := Forecast(s, buildForecastAssets(c.Assets))
			if len(got.Years) != s.HorizonYears {
				t.Fatalf("%q: %d years, want %d", c.Name, len(got.Years), s.HorizonYears)
			}
			w := c.Want
			if w.YearOneFY != nil {
				if fy := YearOneFY(s.OpeningAsAt, s.FYStartMonth); fy != *w.YearOneFY {
					t.Errorf("YearOneFY = %d, want %d", fy, *w.YearOneFY)
				}
				if got.Years[0].FY != *w.YearOneFY || got.Years[0].N != 1 {
					t.Errorf("year 1 = n%d fy%d, want n1 fy%d", got.Years[0].N, got.Years[0].FY, *w.YearOneFY)
				}
			}
			for i, l := range w.Labels {
				if got.Years[i].Label != l {
					t.Errorf("label %d = %q, want %q", i, got.Years[i].Label, l)
				}
			}
			if w.Expenditure != nil {
				if e := yearColumn(got, func(y ForecastYear) core.Cents { return y.Expenditure }); !slices.Equal(e, w.Expenditure) {
					t.Errorf("expenditure = %v, want %v", e, w.Expenditure)
				}
			}
			if w.Levy != nil {
				if l := yearColumn(got, func(y ForecastYear) core.Cents { return y.Levy }); !slices.Equal(l, w.Levy) {
					t.Errorf("levy = %v, want %v", l, w.Levy)
				}
			}
			if w.Recorded != nil {
				if r := yearColumn(got, func(y ForecastYear) core.Cents { return y.RecordedWorks }); !slices.Equal(r, w.Recorded) {
					t.Errorf("recorded works = %v, want %v", r, w.Recorded)
				}
			}
			if f := w.FirstYear; f != nil {
				y := got.Years[0]
				gotY := forecastYearYAML{int64(y.Opening), int64(y.Levy), int64(y.Expenditure), int64(y.Interest), int64(y.Tax), int64(y.Closing), y.LevyOverridden}
				if gotY != *f {
					t.Errorf("year 1 = %+v, want %+v", gotY, *f)
				}
			}
			if w.Overdue != nil {
				var ids []int64
				for _, it := range got.Items {
					if it.Overdue {
						ids = append(ids, it.AssetID)
					}
				}
				if !slices.Equal(ids, w.Overdue) {
					t.Errorf("overdue = %v, want %v", ids, w.Overdue)
				}
			}
			if wc := w.Compliance; wc != nil {
				gc := got.Compliance
				if gc.Pass != wc.Pass || gc.FirstFailingFY != wc.FirstFailingFY ||
					!slices.Equal(nonNil(gc.WindowFailures), nonNil(wc.WindowFailures)) ||
					!slices.Equal(nonNil(gc.LaterFailures), nonNil(wc.LaterFailures)) {
					t.Errorf("compliance = %+v, want %+v", gc, *wc)
				}
			}
			if w.SmoothBase != nil && int64(got.SmoothBase) != *w.SmoothBase {
				t.Errorf("smooth base = %d, want %d", got.SmoothBase, *w.SmoothBase)
			}
			for _, wi := range w.Items {
				idx := slices.IndexFunc(got.Items, func(it ForecastItem) bool { return it.AssetID == wi.AssetID })
				if idx < 0 {
					t.Fatalf("no item for asset %d", wi.AssetID)
				}
				it := got.Items[idx]
				if wi.Expenditure != nil && !slices.Equal(centsOf(it.Expenditure), wi.Expenditure) {
					t.Errorf("asset %d expenditure = %v, want %v", wi.AssetID, centsOf(it.Expenditure), wi.Expenditure)
				}
				if wi.Accrual != nil && !slices.Equal(centsOf(it.Accrual), wi.Accrual) {
					t.Errorf("asset %d accrual = %v, want %v", wi.AssetID, centsOf(it.Accrual), wi.Accrual)
				}
			}
		})
	}
}

func nonNil(xs []int) []int {
	if xs == nil {
		return []int{}
	}
	return xs
}

// The smooth solver's base is the lowest: one dollar less leaves a year
// below the floor.
func TestForecastSmoothBaseIsLowest(t *testing.T) {
	s := ForecastSettings{FYStartMonth: 7, OpeningAsAt: mustDay(t, "2025-09-30"), InflationBP: 350,
		HorizonYears: 10, Method: LevySmooth}
	assets := []ForecastAsset{{ID: 1, LifeYears: 5, NextDueFY: 2027, Cost: 100000}}
	got := Forecast(s, assets)
	if !got.Compliance.Pass {
		t.Fatalf("smooth forecast fails compliance: %+v", got.Compliance)
	}
	lower := smoothLevies(s, got.SmoothBase-100)
	years := simulate(s, assets, lower)
	if !slices.ContainsFunc(years, func(y ForecastYear) bool { return y.BelowFloor }) {
		t.Fatalf("base %d minus $1 still passes", got.SmoothBase)
	}
}

func TestForecastSouthPineLodge(t *testing.T) {
	data, err := os.ReadFile("testdata/south_pine_lodge.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Settings        forecastSettingsYAML `yaml:"settings"`
		Assets          []forecastAssetYAML  `yaml:"assets"`
		WantExpenditure []int64              `yaml:"want_expenditure"`
		WantClosing     []int64              `yaml:"want_closing"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&fx); err != nil {
		t.Fatal(err)
	}
	got := Forecast(fx.Settings.build(t), buildForecastAssets(fx.Assets))
	if len(got.Years) != 15 {
		t.Fatalf("%d years, want 15", len(got.Years))
	}
	for i, y := range got.Years {
		// The report rounds each line item to whole dollars before summing,
		// so a year may differ by up to 50 cents per item due in it.
		due := int64(0)
		for _, it := range got.Items {
			if it.Expenditure[i] != 0 {
				due++
			}
		}
		if d := abs(int64(y.Expenditure) - fx.WantExpenditure[i]); d > 50*due {
			t.Errorf("%s expenditure = %d, report %d (off by %d cents)", y.Label, y.Expenditure, fx.WantExpenditure[i], d)
		}
		if d := abs(int64(y.Closing) - fx.WantClosing[i]); d > 500 {
			t.Errorf("%s closing = %d, report %d (off by %d cents)", y.Label, y.Closing, fx.WantClosing[i], d)
		}
	}
}

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
