package property

import (
	"slices"
	"testing"
)

func TestValidityYears(t *testing.T) {
	want := []struct {
		t     StrataDocType
		years int
	}{
		{DocInsuranceValuation, 5},
		{DocPoolSafetyCertificate, 1},
		{DocFireSafetyStatement, 1},
		{DocFireEvacuationPlan, 1},
		{DocAsbestosRegister, 5},
		{DocWHSAudit, 2},
		{DocLiftInspection, 1},
		{DocSinkingFundForecast, 5},
	}
	order := make([]StrataDocType, len(want))
	for i, w := range want {
		order[i] = w.t
		if n, ok := w.t.ValidityYears(); !ok || n != w.years {
			t.Errorf("%s.ValidityYears() = %d, %v; want %d, true", w.t, n, ok, w.years)
		}
		if !w.t.Valid() {
			t.Errorf("%s is not Valid()", w.t)
		}
	}
	for _, other := range []StrataDocType{DocMinutes, DocBudget, DocOther} {
		if n, ok := other.ValidityYears(); ok || n != 0 {
			t.Errorf("%s.ValidityYears() = %d, %v; want 0, false", other, n, ok)
		}
	}
	if !slices.Equal(ComplianceDocTypes, order) {
		t.Errorf("ComplianceDocTypes = %v, want %v", ComplianceDocTypes, order)
	}
}
