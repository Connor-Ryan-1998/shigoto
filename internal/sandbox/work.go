package sandbox

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
	"shigoto/internal/property"
)

// seedWork adds work items in every state a user can meet: strata work the
// resident account reads (one with an overdue task and both kinds of note,
// one with no tasks yet, one finished) and work only staff see. Garden
// Terrace and Vacant Apartment share a scheme.
func seedWork(ctx context.Context, tx pgx.Tx, orgID int64, today time.Time, staffID, residentUserID int64) error {
	propertyID := func(name string) (id int64, err error) {
		err = tx.QueryRow(ctx, `SELECT id FROM properties WHERE org_id=$1 AND name=$2`, orgID, name).Scan(&id)
		return id, err
	}
	var schemeID int64
	if err := tx.QueryRow(ctx, `SELECT strata_scheme_id FROM properties WHERE org_id=$1 AND name='Garden Terrace'`, orgID).Scan(&schemeID); err != nil {
		return err
	}
	resident, err := core.CreateContact(ctx, tx, orgID, core.Contact{
		Kind: core.KindStrataMember, Name: "Sandbox resident", Email: "resident@example.test", StrataSchemeID: &schemeID,
	})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (user_id, org_id, role, contact_id) VALUES ($1,$2,'strata_member',$3)`,
		residentUserID, orgID, resident.ID); err != nil {
		return err
	}

	type note struct {
		body   string
		shared bool
	}
	type task struct {
		title, details, status string
		dueIn                  *int // days from today
		notes                  []note
	}
	days := func(n int) *int { return &n }
	items := []struct {
		property, kind, title, description, urgency, state string
		strata                                             bool
		notes                                              []note
		tasks                                              []task
	}{
		{"Garden Terrace", "insurance", "Insurance Remediation", "Water came through the level 2 ceiling after the March storm. We are repairing the common roof and stairwell through the building insurance.", "soon", "in_progress", true,
			[]note{{"The insurer has accepted the claim. Repairs start once a quote is approved.", true}, {"Sandbox staff note: insurer is disputing the paint allowance.", false}},
			[]task{
				{"Lodge claim", "", "done", days(-30), nil},
				{"Chase quotes", "Three quotes for the roof membrane.", "todo", days(-7),
					[]note{{"One quote received, two still to come.", true}, {"Sandbox staff note: the first quote is over the approval limit.", false}}},
				{"Book assessor visit", "", "in_progress", days(14), nil},
				{"Repair stairwell ceiling", "After the roof is watertight.", "todo", nil, nil},
			}},
		{"Vacant Apartment", "planned", "Repaint the stairwell", "Repaint the common stairwell once the ceiling is repaired.", "routine", "open", true, nil, nil},
		{"Garden Terrace", "compliance", "Renew pool safety certificate", "Yearly inspection of the pool fence and gate.", "routine", "completed", true,
			[]note{{"The inspector passed the pool. The new certificate is under Documents once uploaded.", true}},
			[]task{{"Book inspector", "", "done", days(-20), nil}}},
		{"Garden Terrace", "insurance", "Compare landlord insurance", "Staff only: this is our own policy, not the scheme's.", "routine", "open", false, nil,
			[]task{{"Ask two brokers", "", "todo", days(21), nil}}},
		{"River Cottage", "planned", "Ongoing house maintenance", "Regular jobs that keep the house in good order.", "routine", "in_progress", false, nil,
			[]task{
				{"Service smoke alarms", "Test every alarm and replace batteries.", "todo", days(0), nil},
				{"Clean gutters", "", "todo", days(30), nil},
			}},
		{"River Cottage", "other", "Replace letterbox", "The tenant asked for a larger letterbox.", "routine", "cancelled", false, nil,
			[]task{{"Choose a letterbox", "", "todo", nil, nil}}},
	}
	for _, it := range items {
		pid, err := propertyID(it.property)
		if err != nil {
			return err
		}
		t, err := property.CreateTicket(ctx, tx, orgID, property.NewTicket{
			PropertyID: pid, UserID: staffID, WorkType: it.kind, Strata: it.strata,
			Title: it.title, Description: it.description, Urgency: it.urgency,
		}, today)
		if err != nil {
			return err
		}
		addNotes := func(taskID *int64, notes []note) error {
			for _, n := range notes {
				ev, err := property.AddTicketEvent(ctx, tx, orgID, t.ID, property.TicketEvent{Kind: "note", Body: n.body, TaskID: taskID, ActorUserID: &staffID})
				if err != nil {
					return err
				}
				if n.shared {
					if _, err := property.SetNoteShared(ctx, tx, orgID, t.ID, ev.ID, staffID, t.StrataSchemeID, true); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if err := addNotes(nil, it.notes); err != nil {
			return err
		}
		for _, k := range it.tasks {
			in := property.TaskInput{Title: k.title, Details: k.details, Status: k.status}
			if k.dueIn != nil {
				due := today.AddDate(0, 0, *k.dueIn)
				in.DueOn = &due
			}
			created, err := property.CreateTask(ctx, tx, orgID, t.ID, staffID, in)
			if err != nil {
				return err
			}
			if err := addNotes(&created.ID, k.notes); err != nil {
				return err
			}
		}
		switch it.state {
		case "in_progress":
			_, err = property.UpdateWork(ctx, tx, orgID, t.ID, staffID, property.WorkUpdate{WorkType: it.kind, Title: it.title,
				Description: it.description, Urgency: it.urgency, Status: "in_progress", Strata: it.strata, SeenScheme: t.StrataSchemeID})
		case "completed":
			_, err = property.CompleteTicket(ctx, tx, orgID, t.ID, staffID, "")
		case "cancelled":
			_, err = property.CancelTicket(ctx, tx, orgID, t.ID, staffID, "The current one is fine.", false)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
