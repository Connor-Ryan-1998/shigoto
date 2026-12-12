package property

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/module"
)

type nextAGMResponse struct {
	Date   string `json:"date"`
	Source string `json:"source"`
}

type complianceReportResponse struct {
	DocType      string `json:"doc_type"`
	DocumentID   int64  `json:"document_id"`
	Title        string `json:"title"`
	DocumentDate string `json:"document_date"`
	ValidUntil   string `json:"valid_until"`
	Status       string `json:"status"`
}

// StrataComplianceResponse is a scheme compliance summary as JSON, shared
// by the staff and strata member portal routes.
type StrataComplianceResponse struct {
	Today         string                     `json:"today"`
	NextAGM       *nextAGMResponse           `json:"next_agm"`
	LapsedAGMDate *string                    `json:"lapsed_agm_date"`
	Reports       []complianceReportResponse `json:"reports"`
}

// StrataComplianceJSON renders c for the API.
func StrataComplianceJSON(c StrataCompliance) StrataComplianceResponse {
	out := StrataComplianceResponse{Today: c.Today.Format(time.DateOnly), LapsedAGMDate: dateOnlyPtr(c.LapsedAGM),
		Reports: make([]complianceReportResponse, len(c.Reports))}
	if c.NextAGM != nil {
		out.NextAGM = &nextAGMResponse{Date: c.NextAGM.Date.Format(time.DateOnly), Source: c.NextAGM.Source}
	}
	for i, r := range c.Reports {
		out.Reports[i] = complianceReportResponse{DocType: string(r.DocType), DocumentID: r.DocumentID, Title: r.Title,
			DocumentDate: r.DocumentDate.Format(time.DateOnly), ValidUntil: r.ValidUntil.Format(time.DateOnly),
			Status: string(r.Status)}
	}
	return out
}

func getStrataComplianceHandler(w http.ResponseWriter, r *http.Request, d module.Deps, scheme StrataScheme) {
	c, err := GetStrataCompliance(r.Context(), d.Pool, scheme.OrgID, scheme.ID, today(d))
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, StrataComplianceJSON(c))
}

// nextAGMRequest is PUT /strata-schemes/{id}/next-agm's body. The field is
// required; an explicit null clears the date, so a body that omits it
// cannot clear a saved date by accident.
type nextAGMRequest struct {
	NextAGMDate *string `json:"next_agm_date"`
}

func (b *nextAGMRequest) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	field, ok := raw["next_agm_date"]
	if !ok {
		return errNextAGMMissing
	}
	if len(raw) != 1 {
		// Keep ReadJSON's DisallowUnknownFields behaviour.
		return errors.New("unknown field in next-agm body")
	}
	return json.Unmarshal(field, &b.NextAGMDate)
}

var errNextAGMMissing = fmt.Errorf("%w: next_agm_date is required (null clears it)", core.ErrInvalidInput)

func setNextAGMHandler(w http.ResponseWriter, r *http.Request, d module.Deps, scheme StrataScheme) {
	var body nextAGMRequest
	if err := module.ReadJSON(r, &body); err != nil {
		if errors.Is(err, errNextAGMMissing) {
			module.WriteCoreError(w, errNextAGMMissing)
			return
		}
		module.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var date *time.Time
	if body.NextAGMDate != nil {
		parsed, err := time.Parse(time.DateOnly, *body.NextAGMDate)
		if err != nil {
			module.WriteCoreError(w, fmt.Errorf("%w: next_agm_date must be YYYY-MM-DD", core.ErrInvalidInput))
			return
		}
		date = &parsed
	}
	p := auth.From(r.Context())
	now := today(d)
	var c StrataCompliance
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		if err := SetNextAGMDate(r.Context(), tx, scheme.OrgID, scheme.ID, date, now); err != nil {
			return err
		}
		if err := core.Audit(r.Context(), tx, p.OrgID, &p.UserID, "strata_scheme", scheme.ID, "set_next_agm", body); err != nil {
			return err
		}
		var err error
		c, err = GetStrataCompliance(r.Context(), tx, scheme.OrgID, scheme.ID, now)
		return err
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, StrataComplianceJSON(c))
}
