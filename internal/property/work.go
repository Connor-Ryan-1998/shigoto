package property

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
)

// WorkRepair is the only work type tenants can raise and see.
const WorkRepair = "repair"

// WorkTypes and TaskStatuses are the accepted values.
var (
	WorkTypes    = []string{WorkRepair, "planned", "insurance", "compliance", "other"}
	TaskStatuses = []string{"todo", "in_progress", "done", "cancelled"}
)

// WorkTask is one step of a work item. DueOn is optional.
type WorkTask struct {
	ID          int64
	TicketID    int64
	Title       string
	Details     string
	DueOn       *time.Time
	Status      string
	CompletedAt *time.Time
}

// Overdue reports whether t is still open after its due date.
func (t WorkTask) Overdue(today time.Time) bool {
	return (t.Status == "todo" || t.Status == "in_progress") && t.DueOn != nil && t.DueOn.Before(today)
}

// TaskInput is the editable part of a task, replaced as a whole.
type TaskInput struct {
	Title   string
	Details string
	DueOn   *time.Time
	Status  string
}

// WorkUpdate is the editable part of a work item, replaced as a whole.
type WorkUpdate struct {
	WorkType    string
	Title       string
	Description string
	Urgency     string
	Status      string
	Strata      bool
	// SeenScheme is the scheme the editor saw the item shared with (nil:
	// staff-only). An edit made against any other audience is refused.
	SeenScheme *int64
}

// checkAudience refuses a change made from a page that showed the item
// shared with seen when it is now shared with someone else (or no one), so
// a stale page cannot publish to residents its user never saw named.
func checkAudience(t Ticket, seen *int64) error {
	if (seen == nil) == (t.StrataSchemeID == nil) && (seen == nil || *seen == *t.StrataSchemeID) {
		return nil
	}
	return &core.PublicError{Err: core.ErrInvalidState, Msg: "who can see this item has changed; reload the page and try again"}
}

// propertyScheme returns the strata scheme propertyID is linked to, or
// core.ErrInvalidInput when it has none.
func propertyScheme(ctx context.Context, q core.Querier, orgID, propertyID int64) (*int64, error) {
	var id *int64
	err := q.QueryRow(ctx, `SELECT strata_scheme_id FROM properties WHERE org_id = $1 AND id = $2`, orgID, propertyID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if id == nil {
		return nil, invalid("the property is not in a strata scheme")
	}
	return id, nil
}

// UpdateWork replaces the editable fields of a work item other than a
// repair. Status moves between open and in_progress; a closed item keeps
// its status but can still be corrected or hidden. Switching Strata on
// shares the item with the property's current scheme; an item already
// shared keeps its scheme. Switching it off also unshares every note, so
// sharing again later exposes nothing old.
func UpdateWork(ctx context.Context, tx core.Querier, orgID, id, userID int64, in WorkUpdate) (Ticket, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	switch {
	case in.WorkType == WorkRepair || !oneOf(in.WorkType, WorkTypes):
		return Ticket{}, invalid("unknown work type %q", in.WorkType)
	case in.Title == "" || len([]rune(in.Title)) > 120:
		return Ticket{}, invalid("title must be 1 to 120 characters")
	case in.Description == "" || len([]rune(in.Description)) > 4000:
		return Ticket{}, invalid("description must be 1 to 4000 characters")
	case !oneOf(in.Urgency, TicketUrgencies):
		return Ticket{}, invalid("unknown urgency %q", in.Urgency)
	}
	t, err := lockTicket(ctx, tx, orgID, id)
	if err != nil {
		return Ticket{}, err
	}
	if t.WorkType == WorkRepair {
		return Ticket{}, invalid("repairs cannot be edited")
	}
	if err := checkAudience(t, in.SeenScheme); err != nil {
		return Ticket{}, err
	}
	if t.Terminal() {
		if in.Status != t.Status {
			return Ticket{}, core.ErrInvalidState
		}
	} else if in.Status != "open" && in.Status != "in_progress" {
		return Ticket{}, invalid("status must be open or in_progress")
	}
	scheme := t.StrataSchemeID
	switch {
	case in.Strata && scheme == nil:
		if scheme, err = propertyScheme(ctx, tx, orgID, t.PropertyID); err != nil {
			return Ticket{}, err
		}
	case !in.Strata && scheme != nil:
		scheme = nil
		if _, err := tx.Exec(ctx, `UPDATE maintenance_events SET resident_visible = false
			WHERE org_id = $1 AND ticket_id = $2 AND resident_visible`, orgID, id); err != nil {
			return Ticket{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE maintenance_tickets SET work_type = $3, title = $4, description = $5, urgency = $6, status = $7, strata_scheme_id = $8
		WHERE org_id = $1 AND id = $2`,
		orgID, id, in.WorkType, in.Title, in.Description, in.Urgency, in.Status, scheme); err != nil {
		return Ticket{}, err
	}
	if err := core.Audit(ctx, tx, orgID, &userID, "maintenance_ticket", id, "update", map[string]any{
		"work_type": in.WorkType, "status": in.Status, "strata_scheme_id": scheme,
	}); err != nil {
		return Ticket{}, err
	}
	return GetTicket(ctx, tx, orgID, id)
}

const taskSelect = `SELECT id, ticket_id, title, details, due_on, status, completed_at FROM maintenance_tasks`

func scanWorkTask(row pgx.Row) (WorkTask, error) {
	var t WorkTask
	err := row.Scan(&t.ID, &t.TicketID, &t.Title, &t.Details, &t.DueOn, &t.Status, &t.CompletedAt)
	return t, err
}

func getTask(ctx context.Context, q core.Querier, orgID, ticketID, id int64) (WorkTask, error) {
	t, err := scanWorkTask(q.QueryRow(ctx, taskSelect+` WHERE org_id = $1 AND ticket_id = $2 AND id = $3`, orgID, ticketID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkTask{}, core.ErrNotFound
	}
	return t, err
}

// ListTasks returns an item's tasks: open ones first, soonest due first
// (undated last), then closed ones.
func ListTasks(ctx context.Context, q core.Querier, orgID, ticketID int64) ([]WorkTask, error) {
	rows, err := q.Query(ctx, taskSelect+` WHERE org_id = $1 AND ticket_id = $2
		ORDER BY status IN ('done', 'cancelled'), due_on NULLS LAST, id`, orgID, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkTask{}
	for rows.Next() {
		t, err := scanWorkTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// checkTask validates in and locks its item, which must be open.
func checkTask(ctx context.Context, tx core.Querier, orgID, ticketID int64, in TaskInput) (TaskInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Details = strings.TrimSpace(in.Details)
	switch {
	case in.Title == "" || len([]rune(in.Title)) > 120:
		return in, invalid("title must be 1 to 120 characters")
	case len([]rune(in.Details)) > 4000:
		return in, invalid("details must be at most 4000 characters")
	case !oneOf(in.Status, TaskStatuses):
		return in, invalid("unknown task status %q", in.Status)
	}
	t, err := lockTicket(ctx, tx, orgID, ticketID)
	if err != nil {
		return in, err
	}
	if t.Terminal() {
		return in, &core.PublicError{Err: core.ErrInvalidState, Msg: "this item is closed"}
	}
	return in, nil
}

// CreateTask adds a task to an open item.
func CreateTask(ctx context.Context, tx core.Querier, orgID, ticketID, userID int64, in TaskInput) (WorkTask, error) {
	in, err := checkTask(ctx, tx, orgID, ticketID, in)
	if err != nil {
		return WorkTask{}, err
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO maintenance_tasks (org_id, ticket_id, title, details, due_on, status, completed_at)
		VALUES ($1, $2, $3, $4, $5, $6, CASE WHEN $6 = 'done' THEN now() END) RETURNING id`,
		orgID, ticketID, in.Title, in.Details, in.DueOn, in.Status).Scan(&id); err != nil {
		return WorkTask{}, err
	}
	if err := core.Audit(ctx, tx, orgID, &userID, "maintenance_ticket", ticketID, "task_create", map[string]any{"task_id": id}); err != nil {
		return WorkTask{}, err
	}
	return getTask(ctx, tx, orgID, ticketID, id)
}

// UpdateTask replaces a task's fields while its item is open.
func UpdateTask(ctx context.Context, tx core.Querier, orgID, ticketID, taskID, userID int64, in TaskInput) (WorkTask, error) {
	in, err := checkTask(ctx, tx, orgID, ticketID, in)
	if err != nil {
		return WorkTask{}, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE maintenance_tasks SET title = $4, details = $5, due_on = $6, status = $7,
			completed_at = CASE WHEN $7 = 'done' THEN coalesce(completed_at, now()) END
		WHERE org_id = $1 AND ticket_id = $2 AND id = $3`,
		orgID, ticketID, taskID, in.Title, in.Details, in.DueOn, in.Status)
	if err != nil {
		return WorkTask{}, err
	}
	if tag.RowsAffected() == 0 {
		return WorkTask{}, core.ErrNotFound
	}
	if err := core.Audit(ctx, tx, orgID, &userID, "maintenance_ticket", ticketID, "task_update", map[string]any{"task_id": taskID, "status": in.Status}); err != nil {
		return WorkTask{}, err
	}
	return getTask(ctx, tx, orgID, ticketID, taskID)
}

// SetNoteShared shares a note with the residents of the item's strata
// scheme, or makes it staff-only again. Sharing needs seen, the scheme the
// user saw the item shared with, to still be its scheme.
func SetNoteShared(ctx context.Context, tx core.Querier, orgID, ticketID, eventID, userID int64, seen *int64, shared bool) (TicketEvent, error) {
	t, err := lockTicket(ctx, tx, orgID, ticketID)
	if err != nil {
		return TicketEvent{}, err
	}
	if shared && t.StrataSchemeID == nil {
		return TicketEvent{}, invalid("only notes on strata items can be shared")
	}
	if shared {
		if err := checkAudience(t, seen); err != nil {
			return TicketEvent{}, err
		}
	}
	events, err := ListTicketEvents(ctx, tx, orgID, ticketID, false)
	if err != nil {
		return TicketEvent{}, err
	}
	for _, ev := range events {
		if ev.ID != eventID {
			continue
		}
		if ev.Kind != "note" {
			return TicketEvent{}, invalid("only notes can be shared")
		}
		if _, err := tx.Exec(ctx, `UPDATE maintenance_events SET resident_visible = $3 WHERE org_id = $1 AND id = $2`, orgID, eventID, shared); err != nil {
			return TicketEvent{}, err
		}
		ev.ResidentVisible = shared
		return ev, core.Audit(ctx, tx, orgID, &userID, "maintenance_ticket", ticketID, "note_share", map[string]any{"event_id": eventID, "shared": shared})
	}
	return TicketEvent{}, core.ErrNotFound
}

// ListSchemeWork returns the items shared with a strata scheme, across the
// org's properties: open ones first, soonest due first.
func ListSchemeWork(ctx context.Context, q core.Querier, orgID, schemeID int64) ([]Ticket, error) {
	rows, err := q.Query(ctx, ticketSelect+` WHERE t.org_id = $1 AND t.strata_scheme_id = $2
		ORDER BY t.status IN ('completed', 'cancelled'),
			(SELECT min(k.due_on) FROM maintenance_tasks k WHERE k.ticket_id = t.id AND k.status IN ('todo', 'in_progress')) NULLS LAST,
			t.created_at DESC, t.id DESC`, orgID, schemeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ticket{}
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetSchemeWork returns item id if it is shared with scheme schemeID, else
// core.ErrNotFound.
func GetSchemeWork(ctx context.Context, q core.Querier, orgID, schemeID, id int64) (Ticket, error) {
	t, err := GetTicket(ctx, q, orgID, id)
	if err != nil {
		return Ticket{}, err
	}
	if t.StrataSchemeID == nil || *t.StrataSchemeID != schemeID {
		return Ticket{}, core.ErrNotFound
	}
	return t, nil
}

// ListSharedNotes returns the notes on item ticketID shared with scheme
// schemeID's residents, oldest first.
func ListSharedNotes(ctx context.Context, q core.Querier, orgID, schemeID, ticketID int64) ([]TicketEvent, error) {
	rows, err := q.Query(ctx, `
		SELECT e.id, e.kind, e.body, e.task_id, e.resident_visible, e.created_at
		FROM maintenance_events e JOIN maintenance_tickets t ON t.id = e.ticket_id
		WHERE e.org_id = $1 AND t.strata_scheme_id = $2 AND e.ticket_id = $3 AND e.kind = 'note' AND e.resident_visible
		ORDER BY e.created_at, e.id`, orgID, schemeID, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TicketEvent{}
	for rows.Next() {
		var ev TicketEvent
		if err := rows.Scan(&ev.ID, &ev.Kind, &ev.Body, &ev.TaskID, &ev.ResidentVisible, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}
