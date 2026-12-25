//go:build integration

package sandbox

import (
	"testing"

	"shigoto/internal/property"
	"shigoto/internal/testkit"
)

// The resident account sees strata work in each state (overdue task with a
// shared note, no tasks, finished) and none of the staff-only work or notes.
func TestSandboxWorkShowsEachState(t *testing.T) {
	e := testkit.New(t)
	org := populateTest(t, e.Pool).Orgs[0].ID
	var scheme int64
	if err := e.Pool.QueryRow(e.Ctx, `SELECT c.strata_scheme_id FROM contacts c JOIN memberships m ON m.contact_id=c.id
		JOIN users u ON u.id=m.user_id WHERE u.email='resident@example.test' AND m.role='strata_member' AND m.org_id=$1`, org).Scan(&scheme); err != nil {
		t.Fatalf("resident account: %v", err)
	}
	items, err := property.ListSchemeWork(e.Ctx, e.Pool, org, scheme)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]property.Ticket{}
	for _, it := range items {
		got[it.Title] = it
	}
	if len(got) != 3 {
		t.Fatalf("strata work = %v, want three items", got)
	}
	ins := got["Insurance Remediation"]
	if ins.Status != "in_progress" || ins.OpenTaskCount != 3 || ins.NextDueOn == nil || !ins.NextDueOn.Before(testDay) {
		t.Errorf("insurance = %+v, want in progress with an overdue task", ins)
	}
	if got["Repaint the stairwell"].OpenTaskCount != 0 || got["Renew pool safety certificate"].Status != "completed" {
		t.Errorf("work = %+v, want one item without tasks and one completed", got)
	}
	notes, err := property.ListSharedNotes(e.Ctx, e.Pool, org, scheme, ins.ID)
	if err != nil || len(notes) != 2 {
		t.Errorf("shared notes = %+v, %v; want two", notes, err)
	}
	for what, query := range map[string]string{
		"private notes":      `SELECT count(*) FROM maintenance_events e JOIN maintenance_tickets t ON t.id=e.ticket_id WHERE t.org_id=$1 AND t.title='Insurance Remediation' AND e.kind='note' AND NOT e.resident_visible`,
		"house work":         `SELECT count(*) FROM maintenance_tickets t JOIN properties p ON p.id=t.property_id WHERE t.org_id=$1 AND p.name='River Cottage' AND t.work_type='planned' AND t.status='in_progress'`,
		"cancelled work":     `SELECT count(*) FROM maintenance_tickets WHERE org_id=$1 AND work_type='other' AND status='cancelled'`,
		"private strata lot": `SELECT count(*) FROM maintenance_tickets t JOIN properties p ON p.id=t.property_id WHERE t.org_id=$1 AND p.name='Garden Terrace' AND t.work_type<>'repair' AND t.strata_scheme_id IS NULL`,
	} {
		if n := count(t, e.Pool, query, org); n == 0 {
			t.Errorf("no example of %s", what)
		}
	}
	// Populating again must replace all of it.
	org = populateTest(t, e.Pool).Orgs[0].ID
	if n := count(t, e.Pool, `SELECT count(*) FROM maintenance_tasks WHERE org_id=$1`, org); n != count(t, e.Pool, `SELECT count(*) FROM maintenance_tasks`) || n == 0 {
		t.Errorf("tasks after repopulating belong to other orgs, or are missing")
	}
}
