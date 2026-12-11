package property

import (
	"fmt"
	"math/big"
	"strconv"
	"time"

	"shigoto/internal/core"
)

// Sinking fund forecast engine for a strata scheme's capital asset register.
//
// Money is cents and rates are basis points; all maths runs on exact
// rationals and is rounded half away from zero to whole cents once per
// figure. Year 1 is the scheme financial year containing the opening
// balance date, treated as a full year. Each FY is identified by the
// calendar year it starts in.

// LevyMethod selects how levies are suggested for years without an override.
type LevyMethod string

const (
	// LevySmooth is the lowest inflation-linked levy keeping every year at or
	// above the floor (or, if overrides make that impossible, failing the
	// fewest years).
	LevySmooth LevyMethod = "smooth"
	// LevyAccrual spreads each item's next inflated cost over its life, less
	// estimated net interest.
	LevyAccrual LevyMethod = "accrual"
)

// ComplianceWindowYears is the current year plus the nine after it.
const ComplianceWindowYears = 10

// ForecastAsset is the part of a register item the forecast needs.
type ForecastAsset struct {
	ID        int64
	LifeYears int
	NextDueFY int
	Cost      core.Cents
}

// ForecastSettings are a scheme's forecast assumptions.
type ForecastSettings struct {
	FYStartMonth   int // 1..12
	OpeningBalance core.Cents
	OpeningAsAt    time.Time
	InflationBP    int
	InterestBP     int
	TaxBP          int
	HorizonYears   int
	Floor          core.Cents
	Method         LevyMethod
	Overrides      map[int]core.Cents // by FY start year
	// RecordedWorks are actual costs of works completed after OpeningAsAt,
	// by FY. The opening balance predates them, so they are spent in their
	// year; the assets they renewed have already rolled forward.
	RecordedWorks map[int]core.Cents
}

// ForecastYear is one year of the cash flow.
type ForecastYear struct {
	N, FY                                              int
	Label                                              string
	Opening, Levy, Expenditure, Interest, Tax, Closing core.Cents
	// RecordedWorks is the part of Expenditure that is actual recorded works.
	RecordedWorks                        core.Cents
	LevyOverridden, BelowFloor, InWindow bool
}

// ForecastItem is one asset's per-year schedule, in horizon order.
type ForecastItem struct {
	AssetID     int64
	Overdue     bool
	Expenditure []core.Cents
	Accrual     []core.Cents // nil unless the method is accrual
}

// Compliance is the cash-adequacy check over the compliance window.
type Compliance struct {
	Pass           bool
	FirstFailingFY int   // 0 when Pass
	WindowFailures []int // FYs in the window below the floor
	LaterFailures  []int // FYs after the window below the floor (warnings)
}

// ForecastResult is a full forecast.
type ForecastResult struct {
	Years      []ForecastYear
	Items      []ForecastItem
	Compliance Compliance
	SmoothBase core.Cents // year-1 base levy for smooth; 0 for accrual
}

// YearOneFY is the start year of the scheme FY containing asAt.
func YearOneFY(asAt time.Time, fyStartMonth int) int {
	if int(asAt.Month()) >= fyStartMonth {
		return asAt.Year()
	}
	return asAt.Year() - 1
}

// FYLabel names an FY the way the rest of the app does: "FY2025–26", or
// "FY2025" for calendar-year schemes.
func FYLabel(fy, fyStartMonth int) string {
	if fyStartMonth == 1 {
		return "FY" + strconv.Itoa(fy)
	}
	return fmt.Sprintf("FY%d–%02d", fy, (fy+1)%100)
}

// Forecast computes the cash flow, per-item schedules, levies and
// compliance for s over assets.
func Forecast(s ForecastSettings, assets []ForecastAsset) ForecastResult {
	items := forecastItems(s, assets)
	var res ForecastResult
	switch s.Method {
	case LevyAccrual:
		res.Years = accrualYears(s, items)
	default:
		res.SmoothBase = solveSmooth(s, assets)
		res.Years = simulate(s, assets, smoothLevies(s, res.SmoothBase))
	}
	if s.Method != LevyAccrual {
		for i := range items {
			items[i].Accrual = nil
		}
	}
	res.Items = items
	res.Compliance = compliance(res.Years)
	return res
}

func bpRat(bp int) *big.Rat { return big.NewRat(int64(bp), 10000) }

// growth is (1 + bp/10000)^n.
func growth(bp, n int) *big.Rat {
	g := new(big.Rat).Add(big.NewRat(1, 1), bpRat(bp))
	out := big.NewRat(1, 1)
	for range n {
		out.Mul(out, g)
	}
	return out
}

func ratCents(c core.Cents) *big.Rat { return new(big.Rat).SetInt64(int64(c)) }

// roundRat rounds r to whole cents, half away from zero.
func roundRat(r *big.Rat) core.Cents {
	n := new(big.Int).Abs(r.Num())
	d := r.Denom()
	q := new(big.Int).Add(new(big.Int).Lsh(n, 1), d)
	q.Quo(q, new(big.Int).Lsh(d, 1))
	if r.Sign() < 0 {
		q.Neg(q)
	}
	return core.Cents(q.Int64())
}

// occurrences lists the 1-based year indices in which a falls due within
// the horizon, and whether it is overdue (first due before year 1).
func occurrences(s ForecastSettings, a ForecastAsset) ([]int, bool) {
	first := a.NextDueFY - YearOneFY(s.OpeningAsAt, s.FYStartMonth) + 1
	overdue := first < 1
	if overdue {
		first = 1
	}
	var out []int
	for n := first; n <= s.HorizonYears; n += max(a.LifeYears, 1) {
		out = append(out, n)
		if a.LifeYears < 1 {
			break
		}
	}
	return out, overdue
}

func inflated(s ForecastSettings, cost core.Cents, n int) *big.Rat {
	return new(big.Rat).Mul(ratCents(cost), growth(s.InflationBP, n))
}

func forecastItems(s ForecastSettings, assets []ForecastAsset) []ForecastItem {
	items := make([]ForecastItem, len(assets))
	for i, a := range assets {
		occ, overdue := occurrences(s, a)
		it := ForecastItem{AssetID: a.ID, Overdue: overdue,
			Expenditure: make([]core.Cents, s.HorizonYears), Accrual: make([]core.Cents, s.HorizonYears)}
		for _, n := range occ {
			it.Expenditure[n-1] = roundRat(inflated(s, a.Cost, n))
		}
		j := 0
		for n := 1; n <= s.HorizonYears; n++ {
			for j < len(occ) && occ[j] < n {
				j++
			}
			if j < len(occ) {
				it.Accrual[n-1] = roundRat(new(big.Rat).Quo(inflated(s, a.Cost, occ[j]), big.NewRat(int64(max(a.LifeYears, 1)), 1)))
			}
		}
		items[i] = it
	}
	return items
}

func yearExpenditure(items []ForecastItem, horizon int) []core.Cents {
	out := make([]core.Cents, horizon)
	for _, it := range items {
		for n, e := range it.Expenditure {
			out[n] += e
		}
	}
	return out
}

// step runs one year: interest is earned on the average of the opening and
// closing balances, solved in closed form, and is nil when that base is not
// positive (no tax credit).
func step(s ForecastSettings, n int, opening, levy, exp core.Cents, overridden bool) ForecastYear {
	fy := YearOneFY(s.OpeningAsAt, s.FYStartMonth) + n - 1
	recorded := s.RecordedWorks[fy]
	exp += recorded
	y := ForecastYear{N: n, FY: fy, Label: FYLabel(fy, s.FYStartMonth), Opening: opening, Levy: levy,
		Expenditure: exp, RecordedWorks: recorded, LevyOverridden: overridden, InWindow: n <= ComplianceWindowYears}
	base := 2*opening + levy - exp
	if base > 0 && s.InterestBP > 0 {
		r, t := bpRat(s.InterestBP), bpRat(s.TaxBP)
		// I = r·base / (2 − r(1 − t))
		den := new(big.Rat).Sub(big.NewRat(2, 1), new(big.Rat).Mul(r, new(big.Rat).Sub(big.NewRat(1, 1), t)))
		y.Interest = roundRat(new(big.Rat).Quo(new(big.Rat).Mul(r, ratCents(base)), den))
		y.Tax = roundRat(new(big.Rat).Mul(t, ratCents(y.Interest)))
	}
	y.Closing = opening + levy - exp + y.Interest - y.Tax
	y.BelowFloor = y.Closing < s.Floor
	return y
}

func override(s ForecastSettings, n int) (core.Cents, bool) {
	v, ok := s.Overrides[YearOneFY(s.OpeningAsAt, s.FYStartMonth)+n-1]
	return v, ok
}

// simulate runs the cash flow for the given per-year levies.
func simulate(s ForecastSettings, assets []ForecastAsset, levies []core.Cents) []ForecastYear {
	exp := yearExpenditure(forecastItems(s, assets), s.HorizonYears)
	years := make([]ForecastYear, s.HorizonYears)
	opening := s.OpeningBalance
	for n := 1; n <= s.HorizonYears; n++ {
		_, overridden := override(s, n)
		years[n-1] = step(s, n, opening, levies[n-1], exp[n-1], overridden)
		opening = years[n-1].Closing
	}
	return years
}

// smoothLevies is the levy schedule for base L: overrides where set,
// otherwise L grown by inflation from year 1.
func smoothLevies(s ForecastSettings, base core.Cents) []core.Cents {
	out := make([]core.Cents, s.HorizonYears)
	for n := 1; n <= s.HorizonYears; n++ {
		if v, ok := override(s, n); ok {
			out[n-1] = v
			continue
		}
		out[n-1] = roundRat(new(big.Rat).Mul(ratCents(base), growth(s.InflationBP, n-1)))
	}
	return out
}

func failures(years []ForecastYear) int {
	n := 0
	for _, y := range years {
		if y.BelowFloor {
			n++
		}
	}
	return n
}

// solveSmooth finds the lowest whole-dollar base achieving the fewest
// failing years. Closing balances rise with the base, so the failure count
// never rises with it and a binary search applies. At hi, every free year's
// levy alone covers all expenditure, the floor and any opening deficit.
func solveSmooth(s ForecastSettings, assets []ForecastAsset) core.Cents {
	var total core.Cents
	for _, e := range yearExpenditure(forecastItems(s, assets), s.HorizonYears) {
		total += e
	}
	for _, c := range s.RecordedWorks {
		total += max(c, 0)
	}
	hiDollars := int64(total+max(s.Floor, 0)+max(-s.OpeningBalance, 0))/100 + 1
	fails := func(d int64) int { return failures(simulate(s, assets, smoothLevies(s, core.Cents(d*100)))) }
	best := fails(hiDollars)
	lo, hi := int64(0), hiDollars
	for lo < hi {
		mid := (lo + hi) / 2
		if fails(mid) <= best {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return core.Cents(lo * 100)
}

// accrualYears runs the cash flow with accrual levies: the sum of the
// items' accruals less estimated net interest on the opening balance,
// never below zero. Computed year by year because each year's interest
// estimate depends on the previous closing balance.
func accrualYears(s ForecastSettings, items []ForecastItem) []ForecastYear {
	exp := yearExpenditure(items, s.HorizonYears)
	years := make([]ForecastYear, s.HorizonYears)
	opening := s.OpeningBalance
	r := bpRat(s.InterestBP)
	keep := new(big.Rat).Sub(big.NewRat(1, 1), bpRat(s.TaxBP))
	for n := 1; n <= s.HorizonYears; n++ {
		levy, overridden := override(s, n)
		if !overridden {
			var sum core.Cents
			for _, it := range items {
				sum += it.Accrual[n-1]
			}
			var net core.Cents
			if opening > 0 {
				net = roundRat(new(big.Rat).Mul(new(big.Rat).Mul(r, ratCents(opening)), keep))
			}
			levy = max(sum-net, 0)
		}
		years[n-1] = step(s, n, opening, levy, exp[n-1], overridden)
		opening = years[n-1].Closing
	}
	return years
}

func compliance(years []ForecastYear) Compliance {
	c := Compliance{WindowFailures: []int{}, LaterFailures: []int{}}
	for _, y := range years {
		switch {
		case !y.BelowFloor:
		case y.InWindow:
			c.WindowFailures = append(c.WindowFailures, y.FY)
		default:
			c.LaterFailures = append(c.LaterFailures, y.FY)
		}
	}
	c.Pass = len(c.WindowFailures) == 0
	if !c.Pass {
		c.FirstFailingFY = c.WindowFailures[0]
	}
	return c
}
