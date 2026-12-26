package property

import (
	"reflect"
	"testing"
	"time"

	"shigoto/internal/core"
	"shigoto/internal/testkit/table"
)

type usageSpan struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
	BP   int    `yaml:"bp"`
}

type usageSegment struct {
	State   string `yaml:"state"`
	From    string `yaml:"from"`
	Days    int    `yaml:"days"`
	OwnerBP int    `yaml:"owner_bp"`
	ClaimBP int    `yaml:"claim_bp"`
}

type usageCase struct {
	Name       string      `yaml:"name"`
	From       string      `yaml:"from"`
	To         string      `yaml:"to"`
	Today      string      `yaml:"today"`
	Settlement string      `yaml:"settlement"`
	Leases     []usageSpan `yaml:"leases"`
	Stays      []usageSpan `yaml:"stays"`
	Want       struct {
		Days       int            `yaml:"days"`
		ClaimDayBP int64          `yaml:"claim_day_bp"`
		ClaimBP    int            `yaml:"claim_bp"`
		Estimate   bool           `yaml:"estimate"`
		Segments   []usageSegment `yaml:"segments"`
		Claims     []struct {
			Label  string `yaml:"label"`
			Amount int64  `yaml:"amount"`
			Want   int64  `yaml:"want"`
		} `yaml:"claims"`
	} `yaml:"want"`
}

func TestYearUseTable(t *testing.T) {
	for _, c := range table.Load[usageCase](t, "testdata/usage.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			day := func(s, fallback string) time.Time {
				if s == "" {
					s = fallback
				}
				d, err := parseDate(s)
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			optional := func(s string) *time.Time {
				if s == "" {
					return nil
				}
				d := day(s, "")
				return &d
			}
			var leases []dateSpan
			for _, l := range c.Leases {
				leases = append(leases, dateSpan{From: day(l.From, ""), To: optional(l.To)})
			}
			var stays []OwnerStay
			for _, s := range c.Stays {
				stays = append(stays, OwnerStay{StartDate: day(s.From, ""), EndDate: optional(s.To), UseBP: s.BP})
			}

			got := yearUse(day(c.From, "2026-07-01"), day(c.To, "2027-06-30"), day(c.Today, "2027-07-01"), optional(c.Settlement), leases, stays)
			if got.Days != c.Want.Days || got.ClaimDayBP != c.Want.ClaimDayBP || got.ClaimBP() != c.Want.ClaimBP || got.Estimate != c.Want.Estimate {
				t.Errorf("days/claim_day_bp/claim_bp/estimate = %d/%d/%d/%v, want %d/%d/%d/%v", got.Days, got.ClaimDayBP, got.ClaimBP(), got.Estimate,
					c.Want.Days, c.Want.ClaimDayBP, c.Want.ClaimBP, c.Want.Estimate)
			}
			var segments []usageSegment
			for _, s := range got.Segments {
				segments = append(segments, usageSegment{State: string(s.State), From: s.From.Format(dateLayout), Days: s.Days, OwnerBP: s.OwnerBP, ClaimBP: s.ClaimBP})
				if n := int(daysInclusive(s.From, s.To)); n != s.Days {
					t.Errorf("segment %s to %s spans %d days, not %d", s.From, s.To, n, s.Days)
				}
			}
			if !reflect.DeepEqual(segments, c.Want.Segments) {
				t.Errorf("segments = %+v, want %+v", segments, c.Want.Segments)
			}
			for _, cl := range c.Want.Claims {
				if got := got.Claim(core.Cents(cl.Amount), core.Item21Label(cl.Label)); int64(got) != cl.Want {
					t.Errorf("Claim(%d, %s) = %d, want %d", cl.Amount, cl.Label, got, cl.Want)
				}
			}
		})
	}
}
