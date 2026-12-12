//go:build integration

package core_test

import (
	"errors"
	"strings"
	"testing"

	"shigoto/internal/core"
	"shigoto/internal/testkit"
)

// wantInvalid fails unless err is core.ErrInvalidInput ending in suffix.
func wantInvalid(t *testing.T, err error, suffix string) {
	t.Helper()
	if !errors.Is(err, core.ErrInvalidInput) || !strings.HasSuffix(err.Error(), suffix) {
		t.Fatalf("err = %v, want invalid input ending %q", err, suffix)
	}
}

func TestStrataMemberContactNeedsOwnOrgScheme(t *testing.T) {
	e := testkit.New(t)
	org, other := e.Org("acme"), e.Org("other")
	mine, theirs := e.StrataScheme(org), e.StrataScheme(other)

	c, err := core.CreateContact(e.Ctx, e.Pool, org.ID, core.Contact{Kind: "strata_member", Name: "Lot 4", StrataSchemeID: &mine.ID})
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	if c.StrataSchemeID == nil || *c.StrataSchemeID != mine.ID {
		t.Fatalf("StrataSchemeID = %v, want %d", c.StrataSchemeID, mine.ID)
	}
	got, err := core.GetContact(e.Ctx, e.Pool, org.ID, c.ID)
	if err != nil || got.StrataSchemeID == nil || *got.StrataSchemeID != mine.ID {
		t.Fatalf("GetContact = %+v, %v; want scheme %d", got, err, mine.ID)
	}

	_, err = core.CreateContact(e.Ctx, e.Pool, org.ID, core.Contact{Kind: "strata_member", Name: "No scheme"})
	wantInvalid(t, err, "strata_scheme_id is required for a strata member")

	_, err = core.CreateContact(e.Ctx, e.Pool, org.ID, core.Contact{Kind: "client", Name: "C", StrataSchemeID: &mine.ID})
	wantInvalid(t, err, "strata_scheme_id is only for strata members")

	_, err = core.CreateContact(e.Ctx, e.Pool, org.ID, core.Contact{Kind: "strata_member", Name: "X", StrataSchemeID: &theirs.ID})
	wantInvalid(t, err, "strata_scheme_id is not a scheme in this organisation")

	if n := e.Count("contacts", "org_id = $1", org.ID); n != 1 {
		t.Fatalf("contacts in acme = %d, want 1", n)
	}
}

func TestUpdateContactMovesMemberScheme(t *testing.T) {
	e := testkit.New(t)
	org, other := e.Org("acme"), e.Org("other")
	a, b, theirs := e.StrataScheme(org), e.StrataScheme(org, testkit.SchemeName("B CTS")), e.StrataScheme(other)
	member := e.Contact(org, testkit.Kind("strata_member"), testkit.Name("Lot 4"), testkit.Scheme(a.ID))
	client := e.Contact(org, testkit.Kind("client"), testkit.Name("Client"))

	moved, err := core.UpdateContact(e.Ctx, e.Pool, org.ID, member.ID, core.Contact{Name: "Lot 4", StrataSchemeID: &b.ID})
	if err != nil || moved.StrataSchemeID == nil || *moved.StrataSchemeID != b.ID {
		t.Fatalf("move = %+v, %v; want scheme %d", moved, err, b.ID)
	}

	_, err = core.UpdateContact(e.Ctx, e.Pool, org.ID, member.ID, core.Contact{Name: "Lot 4"})
	wantInvalid(t, err, "strata_scheme_id is required for a strata member")

	_, err = core.UpdateContact(e.Ctx, e.Pool, org.ID, member.ID, core.Contact{Name: "Lot 4", StrataSchemeID: &theirs.ID})
	wantInvalid(t, err, "strata_scheme_id is not a scheme in this organisation")

	got, _ := core.GetContact(e.Ctx, e.Pool, org.ID, member.ID)
	if got.StrataSchemeID == nil || *got.StrataSchemeID != b.ID {
		t.Fatalf("after rejected updates scheme = %v, want %d", got.StrataSchemeID, b.ID)
	}

	_, err = core.UpdateContact(e.Ctx, e.Pool, org.ID, client.ID, core.Contact{Name: "Client", StrataSchemeID: &a.ID})
	wantInvalid(t, err, "strata_scheme_id is only for strata members")

	renamed, err := core.UpdateContact(e.Ctx, e.Pool, org.ID, client.ID, core.Contact{Name: "Client Two"})
	if err != nil || renamed.StrataSchemeID != nil || renamed.Kind != "client" {
		t.Fatalf("client update = %+v, %v", renamed, err)
	}
}
