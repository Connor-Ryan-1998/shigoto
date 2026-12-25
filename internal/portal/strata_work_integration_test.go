//go:build integration

package portal_test

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/testkit"
)

// residentWorld is a strata item with a task and a shared note on each,
// a supplier and a staff-only note, and a resident of its scheme.
type residentWorld struct {
	e         *testkit.Env
	org       core.Org
	scheme    property.StrataScheme
	contactID int64
	staffID   int64
	prop      property.Property
	item      property.Ticket
	task      property.WorkTask
	resident  testkit.User
}

func newResidentWorld(t *testing.T, due time.Time) residentWorld {
	t.Helper()
	e := testkit.New(t)
	w := residentWorld{e: e, org: e.Org("acme")}
	w.scheme = e.StrataScheme(w.org, testkit.SchemeName("A CTS"))
	w.contactID = e.Contact(w.org, testkit.Kind("strata_member"), testkit.Scheme(w.scheme.ID)).ID
	w.resident = e.PortalUser("lot4@example.com", w.org, auth.StrataMember, w.contactID)
	w.staffID = e.User("staff@example.com").ID
	w.prop = e.Property(w.org)
	if err := property.SetPropertyStrataScheme(e.Ctx, e.Pool, w.org.ID, w.prop.ID, &w.scheme.ID); err != nil {
		t.Fatal(err)
	}
	w.item = e.Ticket(w.org, property.NewTicket{PropertyID: w.prop.ID, WorkType: "insurance", Strata: true, Title: "Roof"}, "", "Private")
	var err error
	if w.task, err = property.CreateTask(e.Ctx, e.Pool, w.org.ID, w.item.ID, w.staffID, property.TaskInput{Title: "Quotes", Status: "todo", DueOn: &due}); err != nil {
		t.Fatal(err)
	}
	for _, taskID := range []*int64{nil, &w.task.ID} {
		ev, err := property.AddTicketEvent(e.Ctx, e.Pool, w.org.ID, w.item.ID, property.TicketEvent{Kind: "note", Body: "Shared", TaskID: taskID, ActorUserID: &w.staffID})
		if err == nil {
			_, err = property.SetNoteShared(e.Ctx, e.Pool, w.org.ID, w.item.ID, ev.ID, w.staffID, &w.scheme.ID, true)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func (w residentWorld) path() string {
	return fmt.Sprintf("/api/v1/portal/acme/strata/work/%d", w.item.ID)
}

// hide switches the item's strata sharing off.
func (w residentWorld) hide(q core.Querier) error {
	_, err := property.UpdateWork(w.e.Ctx, q, w.org.ID, w.item.ID, w.staffID, property.WorkUpdate{WorkType: "insurance",
		Title: w.item.Title, Description: w.item.Description, Urgency: w.item.Urgency, Status: "open", SeenScheme: &w.scheme.ID})
	return err
}

func wantKeys(t *testing.T, what string, got map[string]any, want ...string) {
	t.Helper()
	slices.Sort(want)
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, want) {
		t.Errorf("%s fields = %v, want exactly %v", what, keys, want)
	}
}

// A resident's view names these fields and no others: nothing identifies
// the property, supplier, files or staff, or says why an item closed.
func TestResidentWorkFields(t *testing.T) {
	w := newResidentWorld(t, testkit.Date("2026-01-31"))
	rr := w.e.Login(w.resident, w.e.Handler()).Do(http.MethodGet, w.path(), nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body)
	}
	var body map[string]any
	rr.JSON(&body)
	wantKeys(t, "work", body, "id", "work_type", "title", "status", "open_task_count", "next_due_on", "overdue", "description", "tasks", "notes")
	tasks, notes := body["tasks"].([]any), body["notes"].([]any)
	if len(tasks) != 1 || len(notes) != 1 {
		t.Fatalf("tasks %v, notes %v; want one of each", tasks, notes)
	}
	task := tasks[0].(map[string]any)
	wantKeys(t, "task", task, "id", "title", "details", "due_on", "status", "overdue", "notes")
	wantKeys(t, "note", notes[0].(map[string]any), "id", "body", "created_at")
	wantKeys(t, "task note", task["notes"].([]any)[0].(map[string]any), "id", "body", "created_at")
}

func TestResidentWorkFollowsContactNotProperty(t *testing.T) {
	w := newResidentWorld(t, testkit.Date("2026-01-31"))
	other := w.e.StrataScheme(w.org, testkit.SchemeName("B CTS"))
	s := w.e.Login(w.resident, w.e.Handler())
	list := func() int {
		var items []any
		rr := s.Do(http.MethodGet, "/api/v1/portal/acme/strata/work", nil)
		if rr.Code != http.StatusOK {
			t.Fatalf("list status %d", rr.Code)
		}
		rr.JSON(&items)
		return len(items)
	}
	if err := property.SetPropertyStrataScheme(w.e.Ctx, w.e.Pool, w.org.ID, w.prop.ID, &other.ID); err != nil {
		t.Fatal(err)
	}
	if code := s.Do(http.MethodGet, w.path(), nil).Code; code != http.StatusOK || list() != 1 {
		t.Errorf("after the property moved: %d, want the item still shown", code)
	}
	if _, err := core.UpdateContact(w.e.Ctx, w.e.Pool, w.org.ID, w.contactID, core.Contact{Name: "Lot 4", StrataSchemeID: &other.ID}); err != nil {
		t.Fatal(err)
	}
	if code := s.Do(http.MethodGet, w.path(), nil).Code; code != http.StatusNotFound || list() != 0 {
		t.Errorf("after the resident moved: %d, want 404 and an empty list", code)
	}
}

// One request reads one snapshot. The request is held at its last read
// while staff hide the item; it must answer as of when it began.
func TestResidentWorkIsOneSnapshot(t *testing.T) {
	w := newResidentWorld(t, testkit.Date("2026-01-31"))
	s := w.e.Login(w.resident, w.e.Handler())
	tx, err := w.e.Pool.Begin(w.e.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(w.e.Ctx) //nolint:errcheck // committed below
	if _, err := tx.Exec(w.e.Ctx, `LOCK TABLE maintenance_events IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	type result struct {
		code  int
		notes int
	}
	done := make(chan result, 1)
	go func() {
		rr := s.Do(http.MethodGet, w.path(), nil)
		var body struct{ Notes []any }
		if rr.Code == http.StatusOK {
			rr.JSON(&body)
		}
		done <- result{rr.Code, len(body.Notes)}
	}()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var waiting bool
		if err := tx.QueryRow(w.e.Ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE relation = 'maintenance_events'::regclass AND NOT granted)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the request never reached the notes")
		}
	}
	if err := w.hide(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(w.e.Ctx); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got.code != http.StatusOK || got.notes != 1 {
		t.Errorf("held request = %+v, want the item as it was with its note", got)
	}
	if code := s.Do(http.MethodGet, w.path(), nil).Code; code != http.StatusNotFound {
		t.Errorf("next request = %d, want 404", code)
	}
}

// Overdue follows the configured timezone. At any instant the date in at
// least one of these zones differs from the UTC date.
func TestResidentTaskDueTodayInLocalTime(t *testing.T) {
	for name, offset := range map[string]int{"UTC+14": 14 * 3600, "UTC-12": -12 * 3600} {
		t.Run(name, func(t *testing.T) {
			loc := time.FixedZone(name, offset)
			w := newResidentWorld(t, property.TodayIn(loc))
			s := w.e.Login(w.resident, w.e.Handler(testkit.Location(loc)))
			overdue := func() bool {
				var body struct{ Overdue bool }
				s.Do(http.MethodGet, w.path(), nil).JSON(&body)
				return body.Overdue
			}
			if overdue() {
				t.Error("a task due today is overdue")
			}
			yesterday := property.TodayIn(loc).AddDate(0, 0, -1)
			if _, err := property.UpdateTask(w.e.Ctx, w.e.Pool, w.org.ID, w.item.ID, w.task.ID, w.staffID, property.TaskInput{Title: "Quotes", Status: "todo", DueOn: &yesterday}); err != nil {
				t.Fatal(err)
			}
			if !overdue() {
				t.Error("a task due yesterday is not overdue")
			}
		})
	}
}
