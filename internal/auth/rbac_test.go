package auth

import "testing"

func TestCanMatrix(t *testing.T) {
	allPerms := []Perm{
		PermOrgAdmin,
		PermContactsWrite,
		PermInvoicesWrite,
		PermInvoicesRead,
		PermPaymentsWrite,
		PermReportsRead,
		PermReconWrite,
		PermTimesheetsWrite,
		PermTimesheetsRead,
		PermTimesheetsAdmin,
		PermImport,
		PermQuotesRead,
		PermQuotesWrite,
	}

	staffPerms := map[Perm]bool{
		PermContactsWrite:   true,
		PermInvoicesWrite:   true,
		PermInvoicesRead:    true,
		PermPaymentsWrite:   true,
		PermReportsRead:     true,
		PermReconWrite:      true,
		PermTimesheetsWrite: true,
		PermTimesheetsRead:  true,
		PermQuotesRead:      true,
		PermQuotesWrite:     true,
	}

	bookkeeperPerms := map[Perm]bool{
		PermInvoicesRead:   true,
		PermReportsRead:    true,
		PermReconWrite:     true,
		PermPaymentsWrite:  true,
		PermTimesheetsRead: true,
		PermQuotesRead:     true,
	}

	tests := []struct {
		role  Role
		allow map[Perm]bool
	}{
		{Owner, nil}, // nil means "every permission"
		{Staff, staffPerms},
		{Bookkeeper, bookkeeperPerms},
		{Tenant, map[Perm]bool{}},
		{Client, map[Perm]bool{}},
		{StrataMember, map[Perm]bool{}},
	}

	for _, tt := range tests {
		for _, p := range allPerms {
			want := tt.allow == nil || tt.allow[p]
			if got := Can(tt.role, p); got != want {
				t.Errorf("Can(%s, %s) = %v, want %v", tt.role, p, got, want)
			}
		}
	}
}

func TestIsPortalRole(t *testing.T) {
	for _, r := range []Role{Tenant, Client, StrataMember} {
		if !IsPortalRole(r) {
			t.Errorf("IsPortalRole(%s) = false, want true", r)
		}
	}
	for _, r := range []Role{Owner, Staff, Bookkeeper, Role("")} {
		if IsPortalRole(r) {
			t.Errorf("IsPortalRole(%q) = true, want false", r)
		}
	}
	if got := PortalRoleNames(); len(got) != 3 || got[2] != "strata_member" {
		t.Errorf("PortalRoleNames() = %v", got)
	}
}
