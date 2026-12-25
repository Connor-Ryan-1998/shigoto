//go:build integration

package sandbox

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/storage"
	"shigoto/internal/testkit"
)

func TestPopulateResetsMaintenanceOnlyInOwnedOrgs(t *testing.T) {
	e := testkit.New(t)
	result := populateTest(t, e.Pool)
	other := e.Org("unrelated")
	e.Property(other)
	var tickets []int64
	for _, org := range []int64{result.Orgs[0].ID, other.ID} {
		deps := addResetDependencies(t, e.Pool, org, fmt.Sprintf("maintenance-%d@example.test", org))
		var ticket int64
		if err := e.Pool.QueryRow(e.Ctx, `INSERT INTO maintenance_tickets
			(org_id,ref_no,property_id,title,description,category,urgency)
			SELECT $1,999,id,'Tester repair','Fictional repair','other','routine' FROM properties WHERE org_id=$1 LIMIT 1
			RETURNING id`, org).Scan(&ticket); err != nil {
			t.Fatal(err)
		}
		tickets = append(tickets, ticket)
		mustExec(t, e.Pool, `INSERT INTO maintenance_ticket_files (ticket_id,file_id) VALUES ($1,$2)`, ticket, deps.file)
		mustExec(t, e.Pool, `INSERT INTO maintenance_events (org_id,ticket_id,kind,tenant_visible) VALUES ($1,$2,'created',true)`, org, ticket)
		mustExec(t, e.Pool, `INSERT INTO maintenance_availability (org_id,ticket_id,date,slot) VALUES ($1,$2,$3,'morning')`, org, ticket, testDay)
		mustExec(t, e.Pool, `INSERT INTO maintenance_pending_files (org_id,file_id,user_id) VALUES ($1,$2,$3)`, org, deps.file, deps.user)
		mustExec(t, e.Pool, `INSERT INTO contacts (org_id,kind,name) VALUES ($1,'supplier','Test tradesperson')`, org)
		mustExec(t, e.Pool, `INSERT INTO maintenance_visits (org_id,ticket_id,supplier_contact_id,starts_at,ends_at)
			SELECT $1,$2,id,$3::timestamptz,$3::timestamptz+interval '1 hour' FROM contacts WHERE org_id=$1 AND kind='supplier' LIMIT 1`, org, ticket, testDay)
	}
	populateTest(t, e.Pool)
	for _, table := range []string{"maintenance_ticket_files", "maintenance_events", "maintenance_availability", "maintenance_visits"} {
		if got := count(t, e.Pool, `SELECT count(*) FROM `+table+` WHERE ticket_id=$1`, tickets[0]); got != 0 {
			t.Errorf("%s retained old sandbox rows", table)
		}
		if got := count(t, e.Pool, `SELECT count(*) FROM `+table+` WHERE ticket_id=$1`, tickets[1]); got != 1 {
			t.Errorf("%s changed unrelated rows", table)
		}
	}
	if got := count(t, e.Pool, `SELECT count(*) FROM maintenance_pending_files WHERE org_id=$1`, other.ID); got != 1 {
		t.Fatal("unrelated pending upload disappeared")
	}
}

func TestPopulateRefusesExternalMaintenanceReference(t *testing.T) {
	e := testkit.New(t)
	result := populateTest(t, e.Pool)
	other := e.Org("unrelated")
	mustExec(t, e.Pool, `INSERT INTO maintenance_tickets (org_id,ref_no,property_id,title,description,category,urgency)
		SELECT $1,999,id,'Shared repair','Fictional repair','other','routine' FROM properties WHERE org_id=$1 LIMIT 1`, result.Orgs[0].ID)
	mustExec(t, e.Pool, `INSERT INTO maintenance_events (org_id,ticket_id,kind,tenant_visible)
		SELECT $1,id,'comment',true FROM maintenance_tickets WHERE org_id=$2 AND ref_no=999`, other.ID, result.Orgs[0].ID)
	before := count(t, e.Pool, `SELECT count(*) FROM contacts`)
	if _, err := Populate(e.Ctx, e.Pool, storage.NewDisk(t.TempDir()), testDay); err == nil {
		t.Fatal("reset accepted an unrelated maintenance reference")
	}
	if got := count(t, e.Pool, `SELECT count(*) FROM maintenance_events WHERE org_id=$1`, other.ID); got != 1 {
		t.Fatal("reset deleted unrelated maintenance event")
	}
	if got := count(t, e.Pool, `SELECT count(*) FROM contacts`); got != before {
		t.Fatal("failed reset changed contacts")
	}
}

func TestPopulateRefusesExternalExpenseLine(t *testing.T) {
	e := testkit.New(t)
	pool := e.Pool
	result := populateTest(t, pool)
	other := e.Org("unrelated")
	mustExec(t, pool, `INSERT INTO expense_lines (org_id,expense_id,category_id,amount,gst_code,gst_amount)
		SELECT $1,e.id,c.id,1000,'FRE',0 FROM expenses e CROSS JOIN categories c
		WHERE e.org_id=$2 AND c.org_id=$1 LIMIT 1`, other.ID, result.Orgs[0].ID)
	before := count(t, pool, `SELECT count(*) FROM expenses`)
	if _, err := Populate(context.Background(), pool, storage.NewDisk(t.TempDir()), testDay); err == nil {
		t.Fatal("reset accepted a cascading external expense line")
	}
	if got := count(t, pool, `SELECT count(*) FROM expense_lines WHERE org_id=$1`, other.ID); got != 1 {
		t.Fatal("reset deleted an unrelated expense line through ON DELETE CASCADE")
	}
	if got := count(t, pool, `SELECT count(*) FROM expenses`); got != before {
		t.Fatal("reset did not restore owned expenses on refusal")
	}
}

type resetDependencies struct {
	user, file, expense, line, payout int64
}

// Add dependencies a tester can create after population, including payout FKs.
func addResetDependencies(t *testing.T, pool *pgxpool.Pool, orgID int64, email string) resetDependencies {
	t.Helper()
	ctx := context.Background()
	var r resetDependencies
	if err := pool.QueryRow(ctx, `INSERT INTO users (email,name) VALUES ($1,'Reset fixture')
		ON CONFLICT (email) DO UPDATE SET name=users.name RETURNING id`, email).Scan(&r.user); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO memberships (user_id,org_id,role) VALUES ($1,$2,'staff') ON CONFLICT DO NOTHING`, r.user, orgID)
	if err := pool.QueryRow(ctx, `INSERT INTO files (org_id,sha256,mime,size_bytes,original_name)
		VALUES ($1,decode('abcd','hex'),'application/pdf',4,'tester-receipt.pdf') RETURNING id`, orgID).Scan(&r.file); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO expenses (org_id,spent_on,description,receipt_file_id)
		VALUES ($1,$2,'Tester receipt expense',$3) RETURNING id`, orgID, testDay, r.file).Scan(&r.expense); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO expense_lines (org_id,expense_id,category_id,amount,gst_code,gst_amount)
		SELECT $1,$2,id,1000,'FRE',0 FROM categories WHERE org_id=$1 LIMIT 1`, orgID, r.expense)
	var account, imported int64
	if err := pool.QueryRow(ctx, `INSERT INTO bank_accounts (org_id,name,csv_mapping) VALUES ($1,'Reset fixture','{}') RETURNING id`, orgID).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO bank_imports (org_id,bank_account_id,file_sha256,rows_total,rows_new)
		VALUES ($1,$2,decode('abcd','hex'),1,1) RETURNING id`, orgID, account).Scan(&imported); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO bank_lines (org_id,bank_account_id,import_id,posted_on,amount,description,dedupe_key,status)
		VALUES ($1,$2,$3,$4,9000,'Reset payout',decode('abcd','hex'),'matched') RETURNING id`, orgID, account, imported, testDay).Scan(&r.line); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO payouts (org_id,provider_ref,amount,arrival_on,bank_line_id,fee_expense_id)
		VALUES ($1,'reset-test-payout',9000,$2,$3,$4) RETURNING id`, orgID, testDay, r.line, r.expense).Scan(&r.payout); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `UPDATE payments SET payout_id=$1 WHERE id=(SELECT id FROM payments WHERE org_id=$2 ORDER BY id LIMIT 1)`, r.payout, orgID)
	mustExec(t, pool, `INSERT INTO invites (org_id,email,role,token_hash,invited_by,expires_at)
		VALUES ($1,$2,'staff',decode($3,'hex'),$4,now()+interval '1 day')`, orgID, "pending-"+email, fmt.Sprintf("%016x", orgID), r.user)
	mustExec(t, pool, `INSERT INTO magic_links (token_hash,user_id,expires_at) VALUES (decode($1,'hex'),$2,now()+interval '1 hour')`, fmt.Sprintf("%016x", orgID), r.user)
	mustExec(t, pool, `INSERT INTO sessions (token_hash,user_id,expires_at) VALUES (decode($1,'hex'),$2,now()+interval '1 hour')`, fmt.Sprintf("%016x", orgID), r.user)
	return r
}

func TestPopulateResetsOwnedDependenciesOnly(t *testing.T) {
	e := testkit.New(t)
	pool := e.Pool
	result := populateTest(t, pool)
	other := e.Org("unrelated")
	owned := addResetDependencies(t, pool, result.Orgs[0].ID, "staff@example.test")
	unrelated := addResetDependencies(t, pool, other.ID, "unrelated@example.test")
	populateTest(t, pool)
	for _, row := range []struct {
		table            string
		owned, unrelated int64
	}{
		{"users", owned.user, unrelated.user}, {"files", owned.file, unrelated.file},
		{"expenses", owned.expense, unrelated.expense}, {"bank_lines", owned.line, unrelated.line},
		{"payouts", owned.payout, unrelated.payout},
	} {
		if got := count(t, pool, `SELECT count(*) FROM `+row.table+` WHERE id=$1`, row.owned); got != 0 {
			t.Errorf("owned %s survived", row.table)
		}
		if got := count(t, pool, `SELECT count(*) FROM `+row.table+` WHERE id=$1`, row.unrelated); got != 1 {
			t.Errorf("unrelated %s disappeared", row.table)
		}
	}
	for _, table := range []string{"sessions", "magic_links"} {
		if got := count(t, pool, `SELECT count(*) FROM `+table+` WHERE user_id=$1`, owned.user); got != 0 {
			t.Errorf("owned %s survived", table)
		}
		if got := count(t, pool, `SELECT count(*) FROM `+table+` WHERE user_id=$1`, unrelated.user); got != 1 {
			t.Errorf("unrelated %s disappeared", table)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM invites`); got != 1 {
		t.Fatal("unrelated invite not preserved or owned invite not removed")
	}
}

func TestPopulateRefusesExternalFileReference(t *testing.T) {
	e := testkit.New(t)
	pool := e.Pool
	result := populateTest(t, pool)
	owned := addResetDependencies(t, pool, result.Orgs[0].ID, "staff@example.test")
	other := e.Org("unrelated")
	mustExec(t, pool, `INSERT INTO expenses (org_id,spent_on,description,receipt_file_id) VALUES ($1,$2,'External file reference',$3)`, other.ID, testDay, owned.file)
	before := count(t, pool, `SELECT count(*) FROM expenses`)
	if _, err := Populate(context.Background(), pool, storage.NewDisk(t.TempDir()), testDay); err == nil {
		t.Fatal("reset accepted external receipt reference")
	}
	if got := count(t, pool, `SELECT count(*) FROM expenses`); got != before {
		t.Fatal("file reference refusal did not restore all expenses")
	}
	if got := count(t, pool, `SELECT count(*) FROM files WHERE id=$1`, owned.file); got != 1 {
		t.Fatal("shared file removed")
	}
}

// A tester who adds client-portal records (welcome notes, checklist,
// documents, a signature) to a sandbox org must still be able to reset it.
func TestPopulateResetsClientPortalRecords(t *testing.T) {
	e := testkit.New(t)
	result := populateTest(t, e.Pool)
	org := result.Orgs[0].ID
	deps := addResetDependencies(t, e.Pool, org, "client-portal-reset@example.test")
	var contact, project, doc, cert int64
	if err := e.Pool.QueryRow(e.Ctx, `SELECT client_contact_id, id FROM projects WHERE org_id=$1 LIMIT 1`, org).Scan(&contact, &project); err != nil {
		t.Fatal(err)
	}
	mustExec(t, e.Pool, `INSERT INTO client_welcome (org_id,contact_id,notes) VALUES ($1,$2,'Tester notes')
		ON CONFLICT (org_id,contact_id) DO UPDATE SET notes=EXCLUDED.notes`, org, contact)
	mustExec(t, e.Pool, `INSERT INTO client_checklist_items (org_id,contact_id,position,action) VALUES ($1,$2,99,'Tester item')`, org, contact)
	if err := e.Pool.QueryRow(e.Ctx, `INSERT INTO client_documents (org_id,contact_id,project_id,title,kind,file_id,file_sha256,status)
		VALUES ($1,$2,$3,'Tester SOW','signature',$4,decode('abcd','hex'),'signed') RETURNING id`, org, contact, project, deps.file).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(e.Ctx, `INSERT INTO files (org_id,sha256,mime,size_bytes,original_name)
		VALUES ($1,decode('beef','hex'),'application/pdf',4,'certificate.pdf') RETURNING id`, org).Scan(&cert); err != nil {
		t.Fatal(err)
	}
	mustExec(t, e.Pool, `INSERT INTO document_signatures (org_id,document_id,user_id,typed_name,email,consent_text,ip,file_sha256,certificate_file_id)
		VALUES ($1,$2,$3,'Tester','t@example.test','consent','192.0.2.1',decode('abcd','hex'),$4)`, org, doc, deps.user, cert)

	populateTest(t, e.Pool)
	if got := count(t, e.Pool, `SELECT count(*) FROM client_documents WHERE id=$1`, doc); got != 0 {
		t.Fatal("tester document survived the reset")
	}
	if got := count(t, e.Pool, `SELECT count(*) FROM client_checklist_items WHERE action='Tester item'`); got != 0 {
		t.Fatal("tester checklist item survived the reset")
	}
}

// An uploaded strata document (and everything read from it) on a sandbox
// scheme must not block rerunning populate-sbx; an unrelated org's
// documents are untouched.
func TestPopulateResetsStrataDocuments(t *testing.T) {
	e := testkit.New(t)
	result := populateTest(t, e.Pool)
	store := storage.NewDisk(t.TempDir())
	other := e.Org("unrelated")
	otherScheme := e.StrataScheme(other, testkit.Positions(true, false, true))
	var scheme int64
	if err := e.Pool.QueryRow(e.Ctx, `SELECT id FROM strata_schemes WHERE org_id=$1 AND name='Garden Terrace Body Corporate'`,
		result.Orgs[0].ID).Scan(&scheme); err != nil {
		t.Fatal(err)
	}
	owned := e.StrataDocument(store, result.Orgs[0], scheme, testkit.DocPDF(testkit.PDF("sandbox minutes")))
	kept := e.StrataDocument(store, other, otherScheme.ID, testkit.DocPDF(testkit.PDF("unrelated minutes")))
	for _, doc := range []int64{owned.ID, kept.ID} {
		mustExec(t, e.Pool, `INSERT INTO strata_document_pages (document_id,page_no,text) VALUES ($1,1,'Roof')`, doc)
		mustExec(t, e.Pool, `INSERT INTO strata_chunks (org_id,scheme_id,document_id,page_from,page_to,text)
			SELECT org_id,scheme_id,id,1,1,'Roof' FROM strata_documents WHERE id=$1`, doc)
		mustExec(t, e.Pool, `INSERT INTO strata_motions (org_id,scheme_id,document_id,meeting_date,meeting_kind,text,outcome,page_no)
			SELECT org_id,scheme_id,id,'2024-09-12','agm','Fix roof','carried',1 FROM strata_documents WHERE id=$1`, doc)
		mustExec(t, e.Pool, `INSERT INTO strata_figures (org_id,scheme_id,document_id,fund,metric,label,period_end,amount_cents,page_no)
			SELECT org_id,scheme_id,id,'sinking','balance','Closing','2025-06-30',100,1 FROM strata_documents WHERE id=$1`, doc)
	}

	populateTest(t, e.Pool)

	if got := count(t, e.Pool, `SELECT count(*) FROM strata_documents WHERE id=$1`, owned.ID); got != 0 {
		t.Error("strata_documents retained the old sandbox document")
	}
	for _, table := range []string{"strata_document_pages", "strata_chunks", "strata_motions", "strata_figures"} {
		if got := count(t, e.Pool, `SELECT count(*) FROM `+table+` WHERE document_id=$1`, owned.ID); got != 0 {
			t.Errorf("%s retained old sandbox rows", table)
		}
		if got := count(t, e.Pool, `SELECT count(*) FROM `+table+` WHERE document_id=$1`, kept.ID); got != 1 {
			t.Errorf("%s changed unrelated rows", table)
		}
	}
	if got := count(t, e.Pool, `SELECT count(*) FROM strata_documents WHERE id=$1`, kept.ID); got != 1 {
		t.Fatal("unrelated strata document disappeared")
	}
}

// A sandbox scheme's asset register, works and forecast must not block
// rerunning populate-sbx; an unrelated org's register is untouched.
func TestPopulateResetsStrataAssets(t *testing.T) {
	e := testkit.New(t)
	populateTest(t, e.Pool)
	other := e.Org("unrelated")
	otherScheme := e.StrataScheme(other, testkit.Positions(false, false, true))
	kept, err := property.CreateStrataAsset(e.Ctx, e.Pool, other.ID, otherScheme.ID, property.StrataAsset{
		Location: "Roof", WorkType: "Repair", Description: "Gutters", LifeYears: 25, NextDueFY: 2033, ReplacementCost: 526800})
	if err != nil {
		t.Fatal(err)
	}
	before := count(t, e.Pool, `SELECT count(*) FROM strata_assets`)

	result := populateTest(t, e.Pool)

	if got := count(t, e.Pool, `SELECT count(*) FROM strata_assets`); got != before {
		t.Errorf("strata_assets = %d after repopulating, want %d", got, before)
	}
	if got := count(t, e.Pool, `SELECT count(*) FROM strata_assets WHERE id=$1`, kept.ID); got != 1 {
		t.Error("unrelated strata asset disappeared")
	}
	if got := count(t, e.Pool, `SELECT count(*) FROM strata_assets WHERE org_id=$1`, result.Orgs[0].ID); got < 8 {
		t.Errorf("repopulated sandbox has %d assets, want at least 8", got)
	}
}

// A strata member a staff user added to a sandbox scheme must not block
// rerunning populate-sbx: the contact goes before its scheme.
func TestPopulateResetsStrataMembers(t *testing.T) {
	e := testkit.New(t)
	populateTest(t, e.Pool)
	var orgID, schemeID int64
	if err := e.Pool.QueryRow(e.Ctx, `SELECT org_id, id FROM strata_schemes WHERE org_id IN (SELECT org_id FROM sandbox_orgs) ORDER BY id LIMIT 1`).Scan(&orgID, &schemeID); err != nil {
		t.Fatalf("sandbox scheme: %v", err)
	}
	if _, err := core.CreateContact(e.Ctx, e.Pool, orgID, core.Contact{Kind: core.KindStrataMember, Name: "Lot 4", StrataSchemeID: &schemeID}); err != nil {
		t.Fatal(err)
	}

	populateTest(t, e.Pool)

	if got := count(t, e.Pool, `SELECT count(*) FROM contacts WHERE kind = 'strata_member' AND name = 'Lot 4'`); got != 0 {
		t.Errorf("staff-added strata members after repopulating = %d, want 0", got)
	}
}
