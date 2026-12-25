package property

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/module"
)

type workScheme struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// WorkResponse is a ticket as staff see it. The fields it adds to
// TicketResponse stay off the tenant portal, which shares that type.
type WorkResponse struct {
	TicketResponse
	WorkType      string      `json:"work_type"`
	StrataScheme  *workScheme `json:"strata_scheme"`
	OpenTaskCount int         `json:"open_task_count"`
	NextDueOn     *string     `json:"next_due_on"`
	// Overdue is whether the earliest open task is past its due date.
	Overdue bool `json:"overdue"`
}

func withWork(t Ticket, r TicketResponse, today time.Time) WorkResponse {
	out := WorkResponse{TicketResponse: r, WorkType: t.WorkType, OpenTaskCount: t.OpenTaskCount,
		NextDueOn: DateString(t.NextDueOn), Overdue: t.NextDueOn != nil && t.NextDueOn.Before(today)}
	if t.StrataSchemeID != nil {
		out.StrataScheme = &workScheme{ID: *t.StrataSchemeID, Name: t.StrataSchemeName}
	}
	return out
}

// WorkToResponse converts t to its staff JSON shape.
func WorkToResponse(t Ticket, today time.Time) WorkResponse {
	return withWork(t, TicketToResponse(t), today)
}

// DateString formats an optional date as YYYY-MM-DD.
func DateString(d *time.Time) *string {
	if d == nil {
		return nil
	}
	s := d.Format(time.DateOnly)
	return &s
}

type taskResponse struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Details     string     `json:"details"`
	DueOn       *string    `json:"due_on"`
	Status      string     `json:"status"`
	Overdue     bool       `json:"overdue"`
	CompletedAt *time.Time `json:"completed_at"`
}

func taskToResponse(t WorkTask, today time.Time) taskResponse {
	return taskResponse{ID: t.ID, Title: t.Title, Details: t.Details, DueOn: DateString(t.DueOn),
		Status: t.Status, Overdue: t.Overdue(today), CompletedAt: t.CompletedAt}
}

func tasksToResponse(tasks []WorkTask, today time.Time) []taskResponse {
	out := make([]taskResponse, len(tasks))
	for i, t := range tasks {
		out[i] = taskToResponse(t, today)
	}
	return out
}

// taskRequest is the full-replacement body for a task; an empty status
// means todo and a null or empty due_on means no due date.
type taskRequest struct {
	Title   string  `json:"title"`
	Details string  `json:"details"`
	DueOn   *string `json:"due_on"`
	Status  string  `json:"status"`
}

func (b taskRequest) input() (TaskInput, error) {
	in := TaskInput{Title: b.Title, Details: b.Details, Status: b.Status}
	if in.Status == "" {
		in.Status = "todo"
	}
	if b.DueOn != nil && *b.DueOn != "" {
		d, err := time.Parse(time.DateOnly, *b.DueOn)
		if err != nil {
			return in, invalid("due_on must be YYYY-MM-DD")
		}
		in.DueOn = &d
	}
	return in, nil
}

func registerWorkRoutes(mux *http.ServeMux, d module.Deps) {
	write := func(f func(r *http.Request, tx pgx.Tx, p auth.Principal, id int64) (any, int, error)) http.Handler {
		h := ticketAction(f)
		return d.Auth.RequireOrg(auth.PermPropertyWrite)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(w, r, d) }))
	}
	const base = "/api/v1/orgs/{org}/maintenance/{ticketId}"
	mux.Handle("PUT "+base, write(func(r *http.Request, tx pgx.Tx, p auth.Principal, id int64) (any, int, error) {
		var body struct {
			WorkType    string `json:"work_type"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Urgency     string `json:"urgency"`
			Status      string `json:"status"`
			Strata      bool   `json:"strata"`
			// SeenScheme is the strata_scheme.id the item had when loaded.
			SeenScheme *int64 `json:"seen_scheme_id"`
		}
		if err := module.ReadJSON(r, &body); err != nil {
			return nil, 0, invalid("%v", err)
		}
		t, err := UpdateWork(r.Context(), tx, p.OrgID, id, p.UserID, WorkUpdate(body))
		return WorkToResponse(t, today(d)), http.StatusOK, err
	}))
	mux.Handle("POST "+base+"/tasks", write(func(r *http.Request, tx pgx.Tx, p auth.Principal, id int64) (any, int, error) {
		in, err := readTask(r)
		if err != nil {
			return nil, 0, err
		}
		t, err := CreateTask(r.Context(), tx, p.OrgID, id, p.UserID, in)
		return taskToResponse(t, today(d)), http.StatusCreated, err
	}))
	mux.Handle("PUT "+base+"/tasks/{taskId}", write(func(r *http.Request, tx pgx.Tx, p auth.Principal, id int64) (any, int, error) {
		taskID, ok := pathInt64(r, "taskId")
		if !ok {
			return nil, 0, core.ErrNotFound
		}
		in, err := readTask(r)
		if err != nil {
			return nil, 0, err
		}
		t, err := UpdateTask(r.Context(), tx, p.OrgID, id, taskID, p.UserID, in)
		return taskToResponse(t, today(d)), http.StatusOK, err
	}))
	mux.Handle("PUT "+base+"/events/{eventId}/share", write(func(r *http.Request, tx pgx.Tx, p auth.Principal, id int64) (any, int, error) {
		eventID, ok := pathInt64(r, "eventId")
		if !ok {
			return nil, 0, core.ErrNotFound
		}
		var body struct {
			Shared     bool   `json:"shared"`
			SeenScheme *int64 `json:"seen_scheme_id"`
		}
		if err := module.ReadJSON(r, &body); err != nil {
			return nil, 0, invalid("%v", err)
		}
		ev, err := SetNoteShared(r.Context(), tx, p.OrgID, id, eventID, p.UserID, body.SeenScheme, body.Shared)
		return EventToResponse(ev), http.StatusOK, err
	}))
	mux.Handle("GET /api/v1/orgs/{org}/strata-schemes/{id}/work",
		d.Auth.RequireOrg(auth.PermPropertyRead)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			listSchemeWork(w, r, d)
		})))
}

func readTask(r *http.Request) (TaskInput, error) {
	var body taskRequest
	if err := module.ReadJSON(r, &body); err != nil {
		return TaskInput{}, invalid("%v", err)
	}
	return body.input()
}

func listSchemeWork(w http.ResponseWriter, r *http.Request, d module.Deps) {
	id, ok := module.PathID(r)
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	orgID := auth.From(r.Context()).OrgID
	if _, err := GetStrataScheme(r.Context(), d.Pool, orgID, id); err != nil {
		module.WriteCoreError(w, err)
		return
	}
	items, err := ListSchemeWork(r.Context(), d.Pool, orgID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	out := make([]WorkResponse, len(items))
	for i, t := range items {
		out[i] = WorkToResponse(t, today(d))
	}
	module.WriteJSON(w, http.StatusOK, out)
}
