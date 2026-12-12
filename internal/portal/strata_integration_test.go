//go:build integration

package portal_test

import (
	"net/http"
	"testing"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/testkit"
)

// TestMemberSchemeFollowsContact: what a member reviews is read from their
// contact on every request, so moving the contact moves their access and
// a contact that stops being a member loses it.
func TestMemberSchemeFollowsContact(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	a := e.StrataScheme(org, testkit.SchemeName("A CTS"))
	b := e.StrataScheme(org, testkit.SchemeName("B CTS"))
	member := e.Contact(org, testkit.Kind("strata_member"), testkit.Name("Lot 4"), testkit.Scheme(a.ID))
	s := e.Login(e.PortalUser("lot4@example.com", org, auth.StrataMember, member.ID), e.Handler())

	name := func() (int, string) {
		rr := s.Do(http.MethodGet, "/api/v1/portal/acme/strata", nil)
		var body struct{ Name string }
		if rr.Code == http.StatusOK {
			rr.JSON(&body)
		}
		return rr.Code, body.Name
	}

	if code, got := name(); code != http.StatusOK || got != "A CTS" {
		t.Fatalf("before move: %d %q, want 200 A CTS", code, got)
	}
	if _, err := core.UpdateContact(e.Ctx, e.Pool, org.ID, member.ID, core.Contact{Name: "Lot 4", StrataSchemeID: &b.ID}); err != nil {
		t.Fatalf("move: %v", err)
	}
	if code, got := name(); code != http.StatusOK || got != "B CTS" {
		t.Fatalf("after move: %d %q, want 200 B CTS", code, got)
	}
	if _, err := e.Pool.Exec(e.Ctx, `UPDATE contacts SET kind = 'client', strata_scheme_id = NULL WHERE id = $1`, member.ID); err != nil {
		t.Fatalf("demote: %v", err)
	}
	if code, _ := name(); code != http.StatusNotFound {
		t.Fatalf("after demote: %d, want 404", code)
	}
}
