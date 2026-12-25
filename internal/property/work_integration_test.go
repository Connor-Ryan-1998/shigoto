//go:build integration

package property_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
	"shigoto/internal/property"
	"shigoto/internal/testkit"
)

// strataWorld is a ticketWorld whose property is linked to a scheme.
func strataWorld(t *testing.T) (ticketWorld, property.StrataScheme) {
	t.Helper()
	w := newTicketWorld(t)
	s := w.e.StrataScheme(w.org, testkit.SchemeName("Harbour View"))
	w.linkScheme(t, &s.ID)
	return w, s
}

func (w ticketWorld) linkScheme(t *testing.T, id *int64) {
	t.Helper()
	if err := property.SetPropertyStrataScheme(w.e.Ctx, w.e.Pool, w.org.ID, w.propertyID, id); err != nil {
		t.Fatal(err)
	}
}

func (w ticketWorld) work(t *testing.T, in property.NewTicket) property.Ticket {
	t.Helper()
	if in.WorkType == "" {
		in.WorkType = "insurance"
	}
	in.UserID = w.staff.ID
	tk, err := w.raise(t, w.newTicket(in))
	if err != nil {
		t.Fatalf("creating work: %v", err)
	}
	return tk
}

func (w ticketWorld) task(t *testing.T, ticketID int64, in property.TaskInput) (property.WorkTask, error) {
	t.Helper()
	var out property.WorkTask
	err := w.tx(t, func(tx pgx.Tx) error {
		var err error
		out, err = property.CreateTask(w.e.Ctx, tx, w.org.ID, ticketID, w.staff.ID, in)
		return err
	})
	return out, err
}

func (w ticketWorld) note(t *testing.T, ticketID int64, taskID *int64, body string) (property.TicketEvent, error) {
	t.Helper()
	var out property.TicketEvent
	err := w.tx(t, func(tx pgx.Tx) error {
		var err error
		out, err = property.AddTicketEvent(w.e.Ctx, tx, w.org.ID, ticketID, property.TicketEvent{Kind: "note", Body: body, TaskID: taskID, ActorUserID: &w.staff.ID})
		return err
	})
	return out, err
}

// share shares a note as staff who see the item's current audience.
func (w ticketWorld) share(t *testing.T, ticketID, eventID int64) error {
	t.Helper()
	tk, err := property.GetTicket(w.e.Ctx, w.e.Pool, w.org.ID, ticketID)
	if err != nil {
		t.Fatal(err)
	}
	return w.shareWith(t, ticketID, eventID, tk.StrataSchemeID)
}

func (w ticketWorld) shareWith(t *testing.T, ticketID, eventID int64, scheme *int64) error {
	t.Helper()
	return w.tx(t, func(tx pgx.Tx) error {
		_, err := property.SetNoteShared(w.e.Ctx, tx, w.org.ID, ticketID, eventID, w.staff.ID, scheme, true)
		return err
	})
}

func (w ticketWorld) update(t *testing.T, tk property.Ticket, change func(*property.WorkUpdate)) (property.Ticket, error) {
	t.Helper()
	in := property.WorkUpdate{WorkType: tk.WorkType, Title: tk.Title, Description: tk.Description, Urgency: tk.Urgency,
		Status: tk.Status, Strata: tk.StrataSchemeID != nil, SeenScheme: tk.StrataSchemeID}
	change(&in)
	var out property.Ticket
	err := w.tx(t, func(tx pgx.Tx) error {
		var err error
		out, err = property.UpdateWork(w.e.Ctx, tx, w.org.ID, tk.ID, w.staff.ID, in)
		return err
	})
	return out, err
}

func wantErr(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: err = %v, want %v", what, err, want)
	}
}

func TestWorkKeepsTenantsAndResidentsApart(t *testing.T) {
	w, s := strataWorld(t)

	_, err := w.raise(t, w.newTicket(property.NewTicket{WorkType: "planned", LeaseID: &w.lease.ID, UserID: w.staff.ID}))
	wantErr(t, "planned work on a lease", err, core.ErrInvalidInput)
	_, err = w.raise(t, w.newTicket(property.NewTicket{WorkType: "repair", Strata: true, UserID: w.staff.ID}))
	wantErr(t, "strata repair", err, core.ErrInvalidInput)
	_, err = w.raise(t, w.newTicket(property.NewTicket{WorkType: "party", UserID: w.staff.ID}))
	wantErr(t, "unknown type", err, core.ErrInvalidInput)

	tk := w.work(t, property.NewTicket{Strata: true})
	if tk.Status != "open" || tk.Category != "other" || tk.StrataSchemeID == nil || *tk.StrataSchemeID != s.ID {
		t.Fatalf("work = %+v", tk)
	}
	err = w.tx(t, func(tx pgx.Tx) error {
		_, err := property.AddTicketEvent(w.e.Ctx, tx, w.org.ID, tk.ID, property.TicketEvent{Kind: "comment", Body: "Hi", ActorUserID: &w.staff.ID})
		return err
	})
	wantErr(t, "tenant message on work", err, core.ErrInvalidInput)
	start := time.Date(2030, 1, 7, 9, 0, 0, 0, time.UTC)
	err = w.tx(t, func(tx pgx.Tx) error {
		_, err := property.BookVisit(w.e.Ctx, tx, w.org.ID, tk.ID, w.staff.ID, &w.supplier, start, start.Add(time.Hour))
		return err
	})
	wantErr(t, "visit on work", err, core.ErrInvalidInput)

	repair, err := w.raise(t, w.newTicket(property.NewTicket{UserID: w.staff.ID}))
	if err != nil || repair.WorkType != "repair" || repair.Status != "new" {
		t.Fatalf("default type: %+v, %v", repair, err)
	}
	_, err = w.update(t, repair, func(in *property.WorkUpdate) { in.WorkType = "planned" })
	wantErr(t, "editing a repair", err, core.ErrInvalidInput)
	_, err = w.update(t, tk, func(in *property.WorkUpdate) { in.WorkType = "repair" })
	wantErr(t, "work becoming a repair", err, core.ErrInvalidInput)
	n, err := w.note(t, repair.ID, nil, "tenant details")
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, "sharing a repair's note", w.share(t, repair.ID, n.ID), core.ErrInvalidInput)

	open, err := property.OpenRepairs(w.e.Ctx, w.e.Pool, w.org.ID)
	if err != nil || open.OpenCount != 1 || len(open.Items) != 1 || open.Items[0].TicketID != repair.ID {
		t.Errorf("open repairs = %+v, %v; want only the repair", open, err)
	}

	w.linkScheme(t, nil)
	_, err = w.raise(t, w.newTicket(property.NewTicket{WorkType: "planned", Strata: true, UserID: w.staff.ID}))
	wantErr(t, "strata without a scheme", err, core.ErrInvalidInput)
}

func TestWorkTasksGateClosing(t *testing.T) {
	w := newTicketWorld(t)
	tk := w.work(t, property.NewTicket{WorkType: "planned"})
	due := testkit.Date("2026-12-01")
	task, err := w.task(t, tk.ID, property.TaskInput{Title: " Chase quotes ", DueOn: &due, Status: "todo"})
	if err != nil || task.Title != "Chase quotes" || !task.DueOn.Equal(due) {
		t.Fatalf("task = %+v, %v", task, err)
	}
	complete := func(id int64) error {
		return w.tx(t, func(tx pgx.Tx) error {
			_, err := property.CompleteTicket(w.e.Ctx, tx, w.org.ID, id, w.staff.ID, "")
			return err
		})
	}
	wantErr(t, "completing with an open task", complete(tk.ID), core.ErrInvalidState)
	setTask := func(status string) error {
		return w.tx(t, func(tx pgx.Tx) error {
			_, err := property.UpdateTask(w.e.Ctx, tx, w.org.ID, tk.ID, task.ID, w.staff.ID, property.TaskInput{Title: "Chase quotes", Status: status})
			return err
		})
	}
	if err := setTask("done"); err != nil {
		t.Fatal(err)
	}
	if err := complete(tk.ID); err != nil {
		t.Fatalf("completing with every task done: %v", err)
	}
	wantErr(t, "changing a closed item's task", setTask("todo"), core.ErrInvalidState)
	_, err = w.task(t, tk.ID, property.TaskInput{Title: "Late", Status: "todo"})
	wantErr(t, "adding a task to a closed item", err, core.ErrInvalidState)

	other := w.work(t, property.NewTicket{WorkType: "planned"})
	if _, err := w.task(t, other.ID, property.TaskInput{Title: "Never mind", Status: "in_progress"}); err != nil {
		t.Fatal(err)
	}
	if err := w.tx(t, func(tx pgx.Tx) error {
		_, err := property.CancelTicket(w.e.Ctx, tx, w.org.ID, other.ID, w.staff.ID, "Not needed", false)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tasks, err := property.ListTasks(w.e.Ctx, w.e.Pool, w.org.ID, other.ID)
	if err != nil || len(tasks) != 1 || tasks[0].Status != "cancelled" {
		t.Errorf("tasks of a cancelled item = %+v, %v", tasks, err)
	}
	_, err = w.note(t, other.ID, &task.ID, "wrong item")
	wantErr(t, "note on another item's task", err, core.ErrInvalidInput)
}

func TestSwitchingStrataOffUnsharesNotes(t *testing.T) {
	w, s := strataWorld(t)
	tk := w.work(t, property.NewTicket{Strata: true})
	n, err := w.note(t, tk.ID, nil, "Two quotes in")
	if err != nil {
		t.Fatal(err)
	}
	if n.ResidentVisible || n.TenantVisible {
		t.Errorf("a new note is visible: %+v", n)
	}
	if err := w.share(t, tk.ID, n.ID); err != nil {
		t.Fatal(err)
	}
	shared := func() int {
		notes, err := property.ListSharedNotes(w.e.Ctx, w.e.Pool, w.org.ID, s.ID, tk.ID)
		if err != nil {
			t.Fatal(err)
		}
		return len(notes)
	}
	if got := shared(); got != 1 {
		t.Fatalf("shared notes = %d, want 1", got)
	}
	// Hiding must still work once the item is closed.
	if err := w.tx(t, func(tx pgx.Tx) error {
		var err error
		tk, err = property.CompleteTicket(w.e.Ctx, tx, w.org.ID, tk.ID, w.staff.ID, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if tk, err = w.update(t, tk, func(in *property.WorkUpdate) { in.Strata = false }); err != nil || tk.StrataSchemeID != nil {
		t.Fatalf("strata off: %+v, %v", tk, err)
	}
	wantErr(t, "sharing without strata", w.share(t, tk.ID, n.ID), core.ErrInvalidInput)
	if _, err = w.update(t, tk, func(in *property.WorkUpdate) { in.Strata = true }); err != nil {
		t.Fatal(err)
	}
	if got := shared(); got != 0 {
		t.Errorf("shared notes after off and on = %d, want 0", got)
	}
	_, err = w.update(t, tk, func(in *property.WorkUpdate) { in.Status = "open" })
	wantErr(t, "reopening by edit", err, core.ErrInvalidState)
}

// Staff acting on a page loaded before the audience changed must not
// publish to a scheme they did not see.
func TestStalePagesCannotPublish(t *testing.T) {
	w, _ := strataWorld(t)
	stale := w.work(t, property.NewTicket{Strata: true})
	n, err := w.note(t, stale.ID, nil, "For the first scheme only")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := w.update(t, stale, func(in *property.WorkUpdate) { in.Strata = false })
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.update(t, stale, func(in *property.WorkUpdate) { in.Title = "Typo fixed" })
	wantErr(t, "stale edit of a hidden item", err, core.ErrInvalidState)
	second := w.e.StrataScheme(w.org, testkit.SchemeName("Elsewhere"))
	w.linkScheme(t, &second.ID)
	if _, err := w.update(t, hidden, func(in *property.WorkUpdate) { in.Strata = true }); err != nil {
		t.Fatal(err)
	}
	wantErr(t, "stale share after the scheme changed", w.shareWith(t, stale.ID, n.ID, stale.StrataSchemeID), core.ErrInvalidState)
	notes, err := property.ListSharedNotes(w.e.Ctx, w.e.Pool, w.org.ID, second.ID, stale.ID)
	if err != nil || len(notes) != 0 {
		t.Errorf("notes shared with the new scheme = %+v, %v; want none", notes, err)
	}
}

func TestStrataWorkStaysWithItsScheme(t *testing.T) {
	w, first := strataWorld(t)
	tk := w.work(t, property.NewTicket{Strata: true})
	second := w.e.StrataScheme(w.org, testkit.SchemeName("Elsewhere"))
	w.linkScheme(t, &second.ID)
	// An unrelated edit must not re-home the item either.
	if _, err := w.update(t, tk, func(in *property.WorkUpdate) { in.Title = "Renamed" }); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]int{first.ID: 1, second.ID: 0} {
		items, err := property.ListSchemeWork(w.e.Ctx, w.e.Pool, w.org.ID, id)
		if err != nil || len(items) != want {
			t.Errorf("scheme %d work = %d, %v; want %d", id, len(items), err, want)
		}
	}
	_, err := property.GetSchemeWork(w.e.Ctx, w.e.Pool, w.org.ID, second.ID, tk.ID)
	wantErr(t, "reading through the new scheme", err, core.ErrNotFound)
}
