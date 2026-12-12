package property

import (
	"slices"
	"testing"
	"time"

	"shigoto/internal/testkit/table"
)

type complianceCase struct {
	Name       string `yaml:"name"`
	Today      string `yaml:"today"`
	SetAGM     string `yaml:"set_agm"`
	LastAGM    string `yaml:"last_agm"`
	ValidUntil string `yaml:"valid_until"`
	WantNext   string `yaml:"want_next"`
	WantSource string `yaml:"want_source"`
	WantLapsed string `yaml:"want_lapsed"`
	WantStatus string `yaml:"want_status"`
}

func complianceDate(t *testing.T, s string) *time.Time {
	t.Helper()
	if s == "" {
		return nil
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return &d
}

func fmtDate(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(time.DateOnly)
}

func TestStrataComplianceTable(t *testing.T) {
	for _, c := range table.Load[complianceCase](t, "testdata/strata_compliance.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			today := *complianceDate(t, c.Today)
			next, lapsed := ResolveNextAGM(complianceDate(t, c.SetAGM), complianceDate(t, c.LastAGM), today)
			var gotNext, gotSource string
			if next != nil {
				gotNext, gotSource = next.Date.Format(time.DateOnly), next.Source
			}
			if gotNext != c.WantNext || gotSource != c.WantSource {
				t.Errorf("next AGM = %q (%q), want %q (%q)", gotNext, gotSource, c.WantNext, c.WantSource)
			}
			if got := fmtDate(lapsed); got != c.WantLapsed {
				t.Errorf("lapsed = %q, want %q", got, c.WantLapsed)
			}
			if c.ValidUntil != "" {
				if got := ComplianceStatusOf(*complianceDate(t, c.ValidUntil), next, today); string(got) != c.WantStatus {
					t.Errorf("status = %q, want %q", got, c.WantStatus)
				}
			}
		})
	}
}

func TestSortCompliance(t *testing.T) {
	d := func(s string) time.Time { return *complianceDate(t, s) }
	reports := []ComplianceReport{
		{DocumentID: 1, Status: ComplianceCurrent, ValidUntil: d("2029-08-10")},
		{DocumentID: 2, Status: ComplianceBeforeAGM, ValidUntil: d("2027-02-01")},
		{DocumentID: 3, Status: ComplianceExpired, ValidUntil: d("2026-06-02")},
		{DocumentID: 4, Status: ComplianceCurrent, ValidUntil: d("2028-03-15")},
		{DocumentID: 5, Status: ComplianceBeforeAGM, ValidUntil: d("2027-01-20")},
	}
	SortCompliance(reports)
	got := make([]int64, len(reports))
	for i, r := range reports {
		got[i] = r.DocumentID
	}
	if want := []int64{3, 5, 2, 4, 1}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}
