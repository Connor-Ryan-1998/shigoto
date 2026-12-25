package portal

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/module"
	"shigoto/internal/property"
)

// registerStrataRoutes mounts the strata member portal API: GET-only,
// read-only views of the one strata scheme the member's contact is linked
// to. Anyone but a strata member - and a member asking for another scheme's
// records - gets a bare 404. Strata belongs to the property module, so the
// routes exist only with it enabled. What a member sees never depends on
// the committee positions the org holds.
func registerStrataRoutes(mux *http.ServeMux, d module.Deps) {
	if !d.Cfg.Modules["property"] {
		return
	}
	handle := func(pattern string, fn func(http.ResponseWriter, *http.Request, module.Deps, property.StrataScheme)) {
		mux.Handle(pattern, d.Auth.RequirePortal(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Never cached: access follows the member's contact on every
			// request, so a moved or removed member must not reopen a
			// stored copy.
			w.Header().Set("Cache-Control", "no-store")
			p := auth.From(r.Context())
			if p.Role != auth.StrataMember || p.ContactID == nil {
				module.WriteError(w, http.StatusNotFound, "not found")
				return
			}
			scheme, err := memberScheme(r.Context(), d, p)
			if err != nil {
				module.WriteCoreError(w, err)
				return
			}
			fn(w, r, d, scheme)
		})))
	}
	const base = "GET /api/v1/portal/{org}/strata"
	handle(base, getMemberStrata)
	handle(base+"/documents", listMemberStrataDocuments)
	handle(base+"/documents/{doc}/file", serveMemberStrataDocument)
	handle(base+"/assets", listMemberStrataAssets)
	handle(base+"/forecast", getMemberStrataForecast)
	handle(base+"/work", listMemberWork)
	handle(base+"/work/{id}", getMemberWork)
}

// memberScheme reads the scheme p's strata member contact is linked to on
// every request, so moving or demoting the contact takes effect at once.
// It returns core.ErrNotFound when the contact is not a strata member.
func memberScheme(ctx context.Context, d module.Deps, p auth.Principal) (property.StrataScheme, error) {
	var schemeID int64
	err := d.Pool.QueryRow(ctx,
		`SELECT strata_scheme_id FROM contacts WHERE org_id = $1 AND id = $2 AND kind = $3 AND strata_scheme_id IS NOT NULL`,
		p.OrgID, *p.ContactID, core.KindStrataMember).Scan(&schemeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return property.StrataScheme{}, core.ErrNotFound
	}
	if err != nil {
		return property.StrataScheme{}, err
	}
	return property.GetStrataScheme(ctx, d.Pool, p.OrgID, schemeID)
}

type memberStrataResponse struct {
	Name       string                            `json:"name"`
	CTSNumber  string                            `json:"cts_number"`
	Compliance property.StrataComplianceResponse `json:"compliance"`
}

func getMemberStrata(w http.ResponseWriter, r *http.Request, d module.Deps, s property.StrataScheme) {
	c, err := property.GetStrataCompliance(r.Context(), d.Pool, s.OrgID, s.ID, property.Today(d))
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, memberStrataResponse{Name: s.Name, CTSNumber: s.CTSNumber, Compliance: property.StrataComplianceJSON(c)})
}

// memberStrataDocument is a strata document as a member sees it: what it
// is, without the indexing internals staff see.
type memberStrataDocument struct {
	ID           int64   `json:"id"`
	DocType      string  `json:"doc_type"`
	Title        string  `json:"title"`
	DocumentDate string  `json:"document_date"`
	ValidUntil   *string `json:"valid_until"`
	PageCount    int     `json:"page_count"`
}

func listMemberStrataDocuments(w http.ResponseWriter, r *http.Request, d module.Deps, s property.StrataScheme) {
	docs, err := property.ListStrataDocuments(r.Context(), d.Pool, s.OrgID, s.ID, "")
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	out := make([]memberStrataDocument, len(docs))
	for i, doc := range docs {
		var until *string
		if doc.ValidUntil != nil {
			v := doc.ValidUntil.Format(time.DateOnly)
			until = &v
		}
		out[i] = memberStrataDocument{ID: doc.ID, DocType: string(doc.DocType), Title: doc.Title,
			DocumentDate: doc.DocumentDate.Format(time.DateOnly), ValidUntil: until, PageCount: doc.PageCount}
	}
	module.WriteJSON(w, http.StatusOK, out)
}

func serveMemberStrataDocument(w http.ResponseWriter, r *http.Request, d module.Deps, s property.StrataScheme) {
	docID, err := strconv.ParseInt(r.PathValue("doc"), 10, 64)
	if err != nil {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	doc, err := property.GetStrataDocument(r.Context(), d.Pool, s.OrgID, s.ID, docID)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	f, err := core.GetFile(r.Context(), d.Pool, s.OrgID, doc.FileID)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.ServePDFInline(w, r, d.Store, f)
}

func listMemberStrataAssets(w http.ResponseWriter, r *http.Request, d module.Deps, s property.StrataScheme) {
	resp, err := property.ListStrataAssetsJSON(r.Context(), d.Pool, s.OrgID, s.ID)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, resp)
}

func getMemberStrataForecast(w http.ResponseWriter, r *http.Request, d module.Deps, s property.StrataScheme) {
	resp, err := property.ReadStrataForecast(r.Context(), d.Pool, s)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, resp)
}
