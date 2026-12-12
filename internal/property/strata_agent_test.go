package property

import (
	"slices"
	"testing"
)

func TestRoleProfilesReadComplianceReports(t *testing.T) {
	chair, _ := profileFor(RoleChairperson)
	for _, ct := range ComplianceDocTypes {
		if ct == DocSinkingFundForecast {
			continue
		}
		if !slices.Contains(chair.DocTypes, ct) {
			t.Errorf("chairperson assistant cannot read %s", ct)
		}
	}
	treasurer, _ := profileFor(RoleTreasurer)
	if !slices.Contains(treasurer.DocTypes, DocInsuranceValuation) {
		t.Errorf("treasurer assistant cannot read %s", DocInsuranceValuation)
	}
	for _, ct := range ComplianceDocTypes {
		if ct.Financial() != (ct == DocSinkingFundForecast) {
			t.Errorf("%s.Financial() = %v", ct, ct.Financial())
		}
	}
}
