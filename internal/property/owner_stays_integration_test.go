//go:build integration

package property_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
	"shigoto/internal/module"
	"shigoto/internal/property"
	"shigoto/internal/testkit"
)

// stay builds an owner stay; an empty end is open-ended.
func stay(propertyID int64, start, end string, useBP int) property.OwnerStay {
	s := property.OwnerStay{PropertyID: propertyID, StartDate: testkit.Date(start), UseBP: useBP}
	if end != "" {
		s.EndDate = ptr(testkit.Date(end))
	}
	return s
}

func createStay(e *testkit.Env, orgID int64, in property.OwnerStay) (out property.OwnerStay, err error) {
	err = module.RunInTx(e.Ctx, e.Pool, func(tx pgx.Tx) error {
		out, err = property.CreateOwnerStay(e.Ctx, tx, orgID, in)
		return err
	})
	return out, err
}

func updateStay(e *testkit.Env, orgID int64, in property.OwnerStay) (out property.OwnerStay, err error) {
	err = module.RunInTx(e.Ctx, e.Pool, func(tx pgx.Tx) error {
		out, err = property.UpdateOwnerStay(e.Ctx, tx, orgID, in)
		return err
	})
	return out, err
}

func wantOverlap(t *testing.T, err error, dates string) {
	t.Helper()
	want := "these dates overlap another owner stay (" + dates + ")"
	if !errors.Is(err, core.ErrInvalidInput) || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want invalid input %q", err, want)
	}
}

func TestOwnerStayOverlap(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	p, other := e.Property(org), e.Property(org, testkit.PropertyName("Other"))

	first, err := createStay(e, org.ID, stay(p.ID, "2026-07-01", "2026-12-31", 5000))
	if err != nil {
		t.Fatal(err)
	}
	_, err = createStay(e, org.ID, stay(p.ID, "2026-12-31", "2027-02-01", 3000))
	wantOverlap(t, err, "2026-07-01 to 2026-12-31")
	if _, err := createStay(e, org.ID, stay(other.ID, "2026-07-01", "2026-12-31", 5000)); err != nil {
		t.Errorf("same dates on another property: %v", err)
	}

	open, err := createStay(e, org.ID, stay(p.ID, "2027-01-01", "", 3000))
	if err != nil {
		t.Fatalf("the day after: %v", err)
	}
	_, err = createStay(e, org.ID, stay(p.ID, "2030-01-01", "2030-02-01", 3000))
	wantOverlap(t, err, "2027-01-01 to ongoing")

	// A stay never overlaps itself, but still can't grow into another.
	first.EndDate = ptr(testkit.Date("2026-11-30"))
	if got, err := updateStay(e, org.ID, first); err != nil || !got.EndDate.Equal(testkit.Date("2026-11-30")) {
		t.Errorf("shortening a stay = %+v, %v", got, err)
	}
	first.EndDate = ptr(testkit.Date("2027-01-01"))
	_, err = updateStay(e, org.ID, first)
	wantOverlap(t, err, "2027-01-01 to ongoing")

	list, err := property.ListOwnerStays(e.Ctx, e.Pool, org.ID, p.ID)
	if err != nil || len(list) != 2 || list[0].ID != open.ID {
		t.Errorf("List = %+v, %v; want the newest start first", list, err)
	}
}

// Two people saving overlapping stays at once: the second waits for the
// first and is then refused.
func TestOwnerStayConcurrentOverlap(t *testing.T) {
	e := testkit.New(t)
	org := e.Org("acme")
	p := e.Property(org)

	tx, err := e.Pool.Begin(e.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.Ctx) }()
	if _, err := property.CreateOwnerStay(e.Ctx, tx, org.ID, stay(p.ID, "2026-07-01", "", 5000)); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		_, err := createStay(e, org.ID, stay(p.ID, "2026-08-01", "", 5000))
		second <- err
	}()
	select {
	case err := <-second:
		t.Fatalf("second save did not wait for the first: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(e.Ctx); err != nil {
		t.Fatal(err)
	}
	wantOverlap(t, <-second, "2026-07-01 to ongoing")
	if list, err := property.ListOwnerStays(e.Ctx, e.Pool, org.ID, p.ID); err != nil || len(list) != 1 {
		t.Errorf("stays after both saves = %+v, %v; want only the first", list, err)
	}
}

func TestOwnerStayOrgScope(t *testing.T) {
	e := testkit.New(t)
	org, foreign := e.Org("acme"), e.Org("foreign")
	p, second := e.Property(org), e.Property(org)
	s := e.OwnerStay(org, p.ID, "2026-07-01", "", 5000)

	if _, err := createStay(e, foreign.ID, stay(p.ID, "2026-07-01", "", 5000)); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("foreign create err = %v", err)
	}
	if _, err := updateStay(e, foreign.ID, s); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("foreign update err = %v", err)
	}
	// An unknown stay is not found, even with dates another stay covers.
	missing := s
	missing.ID += 100
	if _, err := updateStay(e, org.ID, missing); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown stay update err = %v", err)
	}
	if err := property.DeleteOwnerStay(e.Ctx, e.Pool, foreign.ID, p.ID, s.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("foreign delete err = %v", err)
	}
	if err := property.DeleteOwnerStay(e.Ctx, e.Pool, org.ID, second.ID, s.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("delete through another property err = %v", err)
	}
	if _, err := property.ListOwnerStays(e.Ctx, e.Pool, foreign.ID, p.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("foreign list err = %v", err)
	}
}
