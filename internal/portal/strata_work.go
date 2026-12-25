package portal

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/module"
	"shigoto/internal/property"
)

// memberWork is a strata work item as a member sees it. It names nothing
// about the org's property, supplier, files or staff, nor why the item was
// closed: those can identify a lot, a person or a dispute.
type memberWork struct {
	ID            int64   `json:"id"`
	WorkType      string  `json:"work_type"`
	Title         string  `json:"title"`
	Status        string  `json:"status"`
	OpenTaskCount int     `json:"open_task_count"`
	NextDueOn     *string `json:"next_due_on"`
	Overdue       bool    `json:"overdue"`
}

type memberNote struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type memberTask struct {
	ID      int64        `json:"id"`
	Title   string       `json:"title"`
	Details string       `json:"details"`
	DueOn   *string      `json:"due_on"`
	Status  string       `json:"status"`
	Overdue bool         `json:"overdue"`
	Notes   []memberNote `json:"notes"`
}

type memberWorkDetail struct {
	memberWork
	Description string       `json:"description"`
	Tasks       []memberTask `json:"tasks"`
	// Notes are the shared notes about the item as a whole.
	Notes []memberNote `json:"notes"`
}

func toMemberWork(t property.Ticket, today time.Time) memberWork {
	return memberWork{ID: t.ID, WorkType: t.WorkType, Title: t.Title, Status: t.Status, OpenTaskCount: t.OpenTaskCount,
		NextDueOn: property.DateString(t.NextDueOn), Overdue: t.NextDueOn != nil && t.NextDueOn.Before(today)}
}

// memberSnapshot answers with what read returns, reading the member's
// scheme and the work from one snapshot: staff hiding an item, or moving
// the member, part way through a request can't mix old access with new
// content.
func memberSnapshot(w http.ResponseWriter, r *http.Request, d module.Deps, read func(ctx context.Context, q core.Querier, s property.StrataScheme) (any, error)) {
	ctx := r.Context()
	resp, err := func() (any, error) {
		tx, err := d.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(ctx) //nolint:errcheck // read-only; nothing to keep
		s, err := memberScheme(ctx, tx, auth.From(ctx))
		if err != nil {
			return nil, err
		}
		return read(ctx, tx, s)
	}()
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, resp)
}

func listMemberWork(w http.ResponseWriter, r *http.Request, d module.Deps, _ property.StrataScheme) {
	memberSnapshot(w, r, d, func(ctx context.Context, q core.Querier, s property.StrataScheme) (any, error) {
		items, err := property.ListSchemeWork(ctx, q, s.OrgID, s.ID)
		if err != nil {
			return nil, err
		}
		out := make([]memberWork, len(items))
		for i, t := range items {
			out[i] = toMemberWork(t, property.Today(d))
		}
		return out, nil
	})
}

func getMemberWork(w http.ResponseWriter, r *http.Request, d module.Deps, _ property.StrataScheme) {
	id, ok := module.PathID(r)
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	memberSnapshot(w, r, d, func(ctx context.Context, q core.Querier, s property.StrataScheme) (any, error) {
		return readMemberWork(ctx, q, s, id, property.Today(d))
	})
}

func readMemberWork(ctx context.Context, q core.Querier, s property.StrataScheme, id int64, today time.Time) (memberWorkDetail, error) {
	t, err := property.GetSchemeWork(ctx, q, s.OrgID, s.ID, id)
	if err != nil {
		return memberWorkDetail{}, err
	}
	tasks, err := property.ListTasks(ctx, q, s.OrgID, id)
	if err != nil {
		return memberWorkDetail{}, err
	}
	notes, err := property.ListSharedNotes(ctx, q, s.OrgID, s.ID, id)
	if err != nil {
		return memberWorkDetail{}, err
	}
	byTask := map[int64][]memberNote{}
	resp := memberWorkDetail{memberWork: toMemberWork(t, today), Description: t.Description,
		Tasks: make([]memberTask, len(tasks)), Notes: []memberNote{}}
	for _, n := range notes {
		note := memberNote{ID: n.ID, Body: n.Body, CreatedAt: n.CreatedAt}
		if n.TaskID == nil {
			resp.Notes = append(resp.Notes, note)
		} else {
			byTask[*n.TaskID] = append(byTask[*n.TaskID], note)
		}
	}
	for i, k := range tasks {
		taskNotes := byTask[k.ID]
		if taskNotes == nil {
			taskNotes = []memberNote{}
		}
		resp.Tasks[i] = memberTask{ID: k.ID, Title: k.Title, Details: k.Details, DueOn: property.DateString(k.DueOn),
			Status: k.Status, Overdue: k.Overdue(today), Notes: taskNotes}
	}
	return resp, nil
}
