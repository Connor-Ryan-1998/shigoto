//go:build integration

package db

import (
	"context"
	"testing"
)

func TestMigrateIdempotent(t *testing.T) {
	pool := TestPool(t)
	ctx := context.Background()

	// TestPool already ran Migrate once. A second call must not re-apply
	// or re-record any migration, however many migration files exist.
	var before int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&before); err != nil {
		t.Fatalf("counting schema_migrations: %v", err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("second Migrate call failed: %v", err)
	}

	var after int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&after); err != nil {
		t.Fatalf("counting schema_migrations: %v", err)
	}
	if after != before {
		t.Fatalf("schema_migrations count after second Migrate = %d, want %d (unchanged)", after, before)
	}
}

func TestCoreConstraints(t *testing.T) {
	pool := TestPool(t)
	ctx := context.Background()

	var orgID, contactID, invoiceID int64
	if err := pool.QueryRow(ctx,
		"INSERT INTO orgs (slug, name) VALUES ('acme', 'Acme') RETURNING id",
	).Scan(&orgID); err != nil {
		t.Fatalf("inserting org: %v", err)
	}
	if err := pool.QueryRow(ctx,
		"INSERT INTO contacts (org_id, kind, name) VALUES ($1, 'client', 'Bob') RETURNING id",
		orgID,
	).Scan(&contactID); err != nil {
		t.Fatalf("inserting contact: %v", err)
	}
	if err := pool.QueryRow(ctx,
		"INSERT INTO invoices (org_id, contact_id, number) VALUES ($1, $2, 1) RETURNING id",
		orgID, contactID,
	).Scan(&invoiceID); err != nil {
		t.Fatalf("inserting invoice: %v", err)
	}

	if _, err := pool.Exec(ctx,
		"INSERT INTO payments (org_id, invoice_id, amount, paid_on, method) VALUES ($1, $2, 0, now(), 'cash')",
		orgID, invoiceID,
	); err == nil {
		t.Fatal("expected error inserting payment with amount = 0, got nil")
	}

	if _, err := pool.Exec(ctx,
		"INSERT INTO invoices (org_id, contact_id, number) VALUES ($1, $2, 1)",
		orgID, contactID,
	); err == nil {
		t.Fatal("expected error inserting duplicate (org_id, number) invoice, got nil")
	}
}

func TestMigrateInstallsPgvector(t *testing.T) {
	pool := TestPool(t)
	ctx := context.Background()

	var version string
	if err := pool.QueryRow(ctx, "SELECT extversion FROM pg_extension WHERE extname = 'vector'").Scan(&version); err != nil {
		t.Fatalf("reading pgvector version: %v", err)
	}
	if version == "" {
		t.Fatal("pgvector extension version is empty")
	}

	var dist float64
	if err := pool.QueryRow(ctx, "SELECT '[1,2,3]'::public.vector(3) <=> '[1,2,4]'::public.vector(3)").Scan(&dist); err != nil {
		t.Fatalf("computing cosine distance: %v", err)
	}
	if dist <= 0 {
		t.Fatalf("cosine distance = %v, want > 0", dist)
	}
}

// TestRentalCategoryBackfill re-runs 0036 against an org that predates it:
// missing rental categories are added, and a category the org already has
// under the same name is left exactly as it was.
func TestRentalCategoryBackfill(t *testing.T) {
	pool := TestPool(t)
	ctx := context.Background()

	var orgID int64
	if err := pool.QueryRow(ctx, "INSERT INTO orgs (slug, name) VALUES ('old', 'Old') RETURNING id").Scan(&orgID); err != nil {
		t.Fatalf("inserting org: %v", err)
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO categories (org_id, name, type, default_gst_code, capital) VALUES ($1, 'Cleaning', 'expense', 'FRE', false)", orgID,
	); err != nil {
		t.Fatalf("inserting existing category: %v", err)
	}

	sql, err := migrationsFS.ReadFile("migrations/0036_rental_default_categories.sql")
	if err != nil {
		t.Fatalf("reading 0036: %v", err)
	}
	if _, err := pool.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("applying 0036: %v", err)
	}

	var gst string
	var label *string
	if err := pool.QueryRow(ctx, "SELECT default_gst_code, item21_label FROM categories WHERE org_id = $1 AND name = 'Cleaning'", orgID).Scan(&gst, &label); err != nil {
		t.Fatalf("reading Cleaning: %v", err)
	}
	if gst != "FRE" || label != nil {
		t.Errorf("existing Cleaning = %q %v, want FRE and no label", gst, label)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM categories WHERE org_id = $1 AND name IN
		('Land tax', 'Cleaning', 'Gardening & lawn mowing', 'Pest control', 'Stationery, phone & postage', 'Borrowing costs', 'Advertising for tenants')`, orgID).Scan(&n); err != nil {
		t.Fatalf("counting: %v", err)
	}
	if n != 7 {
		t.Errorf("rental categories = %d, want 7 (6 added + existing Cleaning)", n)
	}
	var borrowing string
	if err := pool.QueryRow(ctx, "SELECT default_gst_code || '/' || item21_label FROM categories WHERE org_id = $1 AND name = 'Borrowing costs'", orgID).Scan(&borrowing); err != nil {
		t.Fatalf("reading Borrowing costs: %v", err)
	}
	if borrowing != "INP/borrowing" {
		t.Errorf("Borrowing costs = %q, want INP/borrowing", borrowing)
	}
}
