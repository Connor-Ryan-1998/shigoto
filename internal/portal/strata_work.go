package portal

import (
	"net/http"
	"time"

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

func listMemberWork(w http.ResponseWriter, r *http.Request, d module.Deps, s property.StrataScheme) {
	items, err := property.ListSchemeWork(r.Context(), d.Pool, s.OrgID, s.ID)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	out := make([]memberWork, len(items))
	for i, t := range items {
		out[i] = toMemberWork(t, property.Today(d))
	}
	module.WriteJSON(w, http.StatusOK, out)
}

func getMemberWork(w http.ResponseWriter, r *http.Request, d module.Deps, s property.StrataScheme) {
	id, ok := module.PathID(r)
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	ctx, today := r.Context(), property.Today(d)
	t, err := property.GetSchemeWork(ctx, d.Pool, s.OrgID, s.ID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	tasks, err := property.ListTasks(ctx, d.Pool, s.OrgID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	notes, err := property.ListSharedNotes(ctx, d.Pool, s.OrgID, s.ID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return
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
	module.WriteJSON(w, http.StatusOK, resp)
}
