package property

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/module"
	"shigoto/internal/reports"
)

// registerOwnerStayRoutes registers a property's owner stays and its use
// through a financial year.
func registerOwnerStayRoutes(mux *http.ServeMux, d module.Deps) {
	handle := func(pattern string, perm auth.Perm, h func(http.ResponseWriter, *http.Request, module.Deps)) {
		mux.Handle(pattern, d.Auth.RequireOrg(perm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(w, r, d) })))
	}
	handle("GET /api/v1/orgs/{org}/properties/{id}/owner-stays", auth.PermPropertyRead, listOwnerStaysHandler)
	handle("POST /api/v1/orgs/{org}/properties/{id}/owner-stays", auth.PermPropertyWrite, createOwnerStayHandler)
	handle("PUT /api/v1/orgs/{org}/properties/{id}/owner-stays/{stayId}", auth.PermPropertyWrite, updateOwnerStayHandler)
	handle("DELETE /api/v1/orgs/{org}/properties/{id}/owner-stays/{stayId}", auth.PermPropertyWrite, deleteOwnerStayHandler)
	handle("GET /api/v1/orgs/{org}/properties/{id}/use", auth.PermPropertyRead, propertyUseHandler)
}

type ownerStayRequest struct {
	StartDate string  `json:"start_date"`
	EndDate   *string `json:"end_date"`
	UseBP     int     `json:"use_bp"`
	Notes     string  `json:"notes"`
}

type ownerStayResponse struct {
	ID         int64   `json:"id"`
	PropertyID int64   `json:"property_id"`
	StartDate  string  `json:"start_date"`
	EndDate    *string `json:"end_date"`
	UseBP      int     `json:"use_bp"`
	Notes      string  `json:"notes"`
}

func ownerStayToResponse(s OwnerStay) ownerStayResponse {
	resp := ownerStayResponse{ID: s.ID, PropertyID: s.PropertyID, StartDate: s.StartDate.Format(dateLayout), UseBP: s.UseBP, Notes: s.Notes}
	if s.EndDate != nil {
		end := s.EndDate.Format(dateLayout)
		resp.EndDate = &end
	}
	return resp
}

// readOwnerStay decodes the request body into a stay on propertyID,
// writing a 400/422 and returning false on failure.
func readOwnerStay(w http.ResponseWriter, r *http.Request, propertyID int64) (OwnerStay, ownerStayRequest, bool) {
	var body ownerStayRequest
	if err := module.ReadJSON(r, &body); err != nil {
		module.WriteError(w, http.StatusBadRequest, "invalid request body")
		return OwnerStay{}, body, false
	}
	in := OwnerStay{PropertyID: propertyID, UseBP: body.UseBP, Notes: body.Notes}
	var err error
	if in.StartDate, err = parseDate(body.StartDate); err != nil {
		module.WriteError(w, http.StatusUnprocessableEntity, "start_date must be YYYY-MM-DD")
		return OwnerStay{}, body, false
	}
	if body.EndDate != nil {
		var end time.Time
		if end, err = parseDate(*body.EndDate); err != nil {
			module.WriteError(w, http.StatusUnprocessableEntity, "end_date must be YYYY-MM-DD or null")
			return OwnerStay{}, body, false
		}
		in.EndDate = &end
	}
	return in, body, true
}

func listOwnerStaysHandler(w http.ResponseWriter, r *http.Request, d module.Deps) {
	id, ok := module.PathID(r)
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	stays, err := ListOwnerStays(r.Context(), d.Pool, auth.From(r.Context()).OrgID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	resp := make([]ownerStayResponse, len(stays))
	for i, s := range stays {
		resp[i] = ownerStayToResponse(s)
	}
	module.WriteJSON(w, http.StatusOK, resp)
}

func createOwnerStayHandler(w http.ResponseWriter, r *http.Request, d module.Deps) {
	id, ok := module.PathID(r)
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	in, body, ok := readOwnerStay(w, r, id)
	if !ok {
		return
	}
	p := auth.From(r.Context())
	var created OwnerStay
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		var err error
		if created, err = CreateOwnerStay(r.Context(), tx, p.OrgID, in); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, p.OrgID, &p.UserID, "owner_stay", created.ID, "create", body)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusCreated, ownerStayToResponse(created))
}

func updateOwnerStayHandler(w http.ResponseWriter, r *http.Request, d module.Deps) {
	id, ok1 := module.PathID(r)
	stayID, ok2 := pathInt64(r, "stayId")
	if !ok1 || !ok2 {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	in, body, ok := readOwnerStay(w, r, id)
	if !ok {
		return
	}
	in.ID = stayID
	p := auth.From(r.Context())
	var updated OwnerStay
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		var err error
		if updated, err = UpdateOwnerStay(r.Context(), tx, p.OrgID, in); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, p.OrgID, &p.UserID, "owner_stay", stayID, "update", body)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, ownerStayToResponse(updated))
}

func deleteOwnerStayHandler(w http.ResponseWriter, r *http.Request, d module.Deps) {
	id, ok1 := module.PathID(r)
	stayID, ok2 := pathInt64(r, "stayId")
	if !ok1 || !ok2 {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	p := auth.From(r.Context())
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		if err := DeleteOwnerStay(r.Context(), tx, p.OrgID, id, stayID); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, p.OrgID, &p.UserID, "owner_stay", stayID, "delete", nil)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type useSegmentJSON struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Days    int      `json:"days"`
	State   UseState `json:"state"`
	OwnerBP int      `json:"owner_bp"`
	ClaimBP int      `json:"claim_bp"`
}

// useJSON is a property's YearUse on the wire. ClaimBP is rounded for
// display.
type useJSON struct {
	FY       int              `json:"fy"`
	From     string           `json:"from"`
	To       string           `json:"to"`
	Days     int              `json:"days"`
	ClaimBP  int              `json:"claim_bp"`
	Estimate bool             `json:"estimate"`
	Segments []useSegmentJSON `json:"segments"`
}

func useToJSON(u YearUse, fy int) useJSON {
	out := useJSON{
		FY: fy, From: u.From.Format(dateLayout), To: u.To.Format(dateLayout), Days: u.Days,
		ClaimBP: u.ClaimBP(), Estimate: u.Estimate, Segments: make([]useSegmentJSON, len(u.Segments)),
	}
	for i, s := range u.Segments {
		out.Segments[i] = useSegmentJSON{
			From: s.From.Format(dateLayout), To: s.To.Format(dateLayout), Days: s.Days,
			State: s.State, OwnerBP: s.OwnerBP, ClaimBP: s.ClaimBP,
		}
	}
	return out
}

func propertyUseHandler(w http.ResponseWriter, r *http.Request, d module.Deps) {
	id, ok := module.PathID(r)
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	fy, ok := parseFY(w, r)
	if !ok {
		return
	}
	orgID := auth.From(r.Context()).OrgID
	p, err := GetProperty(r.Context(), d.Pool, orgID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	month, err := reports.OrgFYStartMonth(r.Context(), d.Pool, orgID)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	from, to, err := reports.FinancialYear(fy, month)
	if err != nil {
		module.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	use, err := loadYearUse(r.Context(), d.Pool, orgID, []Property{p}, from, to, today(d))
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, useToJSON(use[p.ID], fy))
}
