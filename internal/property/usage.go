package property

import (
	"time"

	"shigoto/internal/core"
	"shigoto/internal/reports"
)

// UseState is how a property was used on one day.
type UseState string

const (
	// UseRented is leased, with the owner living elsewhere.
	UseRented UseState = "rented"
	// UseShared is leased while the owner also lives there.
	UseShared UseState = "shared"
	// UseOwner is the owner living there with no lease.
	UseOwner UseState = "owner"
	// UseVacant is neither leased nor lived in by the owner. It counts as
	// available to rent; the pre-lodgement checklist asks about it.
	UseVacant UseState = "vacant"
)

// fullBP is 100% in basis points.
const fullBP = 10000

// OwnerStay is a period the owner lived in a property. Dates are
// inclusive; a nil EndDate means they still live there. UseBP is the share
// of the home they used, in basis points.
type OwnerStay struct {
	ID, PropertyID int64
	StartDate      time.Time
	EndDate        *time.Time
	UseBP          int
	Notes          string
}

// dateSpan is an inclusive range of dates; a nil To is open-ended.
type dateSpan struct {
	From time.Time
	To   *time.Time
}

func (s dateSpan) contains(d time.Time) bool {
	return !d.Before(s.From) && (s.To == nil || !d.After(*s.To))
}

// UseSegment is a run of days used the same way.
type UseSegment struct {
	From, To time.Time
	Days     int
	State    UseState
	OwnerBP  int // share the owner used; 0 unless shared or owner
	ClaimBP  int // claimable share of these days
}

// YearUse is how a property was used over a financial year, and so what
// share of its shared running costs is claimable.
type YearUse struct {
	// From is the settlement date when that falls after the year starts.
	From, To time.Time
	Days     int
	// ClaimDayBP sums ClaimBP over every day: the exact claimable share is
	// ClaimDayBP / (Days * 10000).
	ClaimDayBP int64
	// Estimate is set while the year is unfinished: open-ended leases and
	// stays are assumed to continue.
	Estimate bool
	Segments []UseSegment
}

// yearUse works out the use of each day in [from, to]. Leases may overlap
// each other and stays; stays must not overlap one another.
func yearUse(from, to, today time.Time, settlement *time.Time, leases []dateSpan, stays []OwnerStay) YearUse {
	if settlement != nil && settlement.After(from) {
		from = *settlement
	}
	u := YearUse{From: from, To: to, Estimate: today.Before(to)}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		seg := useOn(d, leases, stays)
		u.Days++
		u.ClaimDayBP += int64(seg.ClaimBP)
		if n := len(u.Segments); n > 0 {
			last := &u.Segments[n-1]
			if last.State == seg.State && last.OwnerBP == seg.OwnerBP {
				last.To = d
				last.Days++
				continue
			}
		}
		u.Segments = append(u.Segments, seg)
	}
	return u
}

// useOn returns day d as a one-day segment.
func useOn(d time.Time, leases []dateSpan, stays []OwnerStay) UseSegment {
	leased := false
	for _, l := range leases {
		leased = leased || l.contains(d)
	}
	seg := UseSegment{From: d, To: d, Days: 1, State: UseVacant, ClaimBP: fullBP}
	if leased {
		seg.State = UseRented
	}
	for _, s := range stays {
		if !(dateSpan{From: s.StartDate, To: s.EndDate}).contains(d) {
			continue
		}
		seg.OwnerBP = s.UseBP
		if leased {
			seg.State, seg.ClaimBP = UseShared, fullBP-s.UseBP
		} else {
			seg.State, seg.ClaimBP = UseOwner, 0
		}
		break
	}
	return seg
}

// ClaimBP is the year's claimable share rounded to basis points. It is for
// display only: Claim uses the exact fraction.
func (u YearUse) ClaimBP() int {
	if u.Days == 0 {
		return fullBP
	}
	return int(reports.MulDivRound(u.ClaimDayBP, 1, int64(u.Days)))
}

// Claim returns the claimable part of amount, a cost with the given
// label. Costs that exist only because of the tenancy are never split.
func (u YearUse) Claim(amount core.Cents, label core.Item21Label) core.Cents {
	if u.Days == 0 || label == core.Item21AgentFees || label == core.Item21Advertising {
		return amount
	}
	return core.Cents(reports.MulDivRound(int64(amount), u.ClaimDayBP, int64(u.Days)*fullBP))
}
