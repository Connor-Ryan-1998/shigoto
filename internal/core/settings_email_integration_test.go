//go:build integration

package core_test

import (
	"testing"

	"shigoto/internal/core"
	"shigoto/internal/mail"
	"shigoto/internal/testkit"
)

func TestEmailOrgUsesSettings(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	s, err := core.GetSettings(e.Ctx, e.Pool, org.ID)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	s.Address = "1 Main St, Brisbane QLD 4000"
	s.Phone = "07 3000 0000"
	s.Email = "hello@acme.example"
	if _, err := core.UpdateSettings(e.Ctx, e.Pool, org.ID, s); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	got := core.EmailOrg(e.Ctx, e.Pool, org.ID, "acme")
	want := mail.Org{Name: "acme org", Address: "1 Main St, Brisbane QLD 4000", Phone: "07 3000 0000", Email: "hello@acme.example"}
	if got != want {
		t.Fatalf("EmailOrg = %+v, want %+v", got, want)
	}
}

func TestEmailOrgFallsBack(t *testing.T) {
	e := testkit.New(t)
	if got := core.EmailOrg(e.Ctx, e.Pool, 999999, "acme"); got != (mail.Org{Name: "acme"}) {
		t.Fatalf("EmailOrg(unknown) = %+v, want fallback name only", got)
	}
}
