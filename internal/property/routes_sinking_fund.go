package property

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shigoto/internal/auth"
	"shigoto/internal/core"
	"shigoto/internal/module"
)

const errNotTreasurer = "the organisation does not hold the treasurer position on this scheme"

type sinkingFundHandler func(http.ResponseWriter, *http.Request, module.Deps, StrataScheme)

func registerSinkingFundRoutes(mux *http.ServeMux, d module.Deps) {
	handle := func(pattern string, perm auth.Perm, fn sinkingFundHandler) {
		mux.Handle(pattern, d.Auth.RequireOrg(perm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, ok := requireStrataTreasurer(w, r, d)
			if !ok {
				return
			}
			fn(w, r, d, scheme)
		})))
	}
	const base = "/api/v1/orgs/{org}/strata-schemes/{id}"
	handle("GET "+base+"/assets", auth.PermPropertyRead, listStrataAssetsHandler)
	handle("POST "+base+"/assets", auth.PermPropertyWrite, createStrataAssetHandler)
	handle("PUT "+base+"/assets/{asset}", auth.PermPropertyWrite, updateStrataAssetHandler)
	handle("DELETE "+base+"/assets/{asset}", auth.PermPropertyWrite, deleteStrataAssetHandler)
	handle("GET "+base+"/assets/{asset}/works", auth.PermPropertyRead, listStrataWorksHandler)
	handle("POST "+base+"/assets/{asset}/works", auth.PermPropertyWrite, recordStrataWorkHandler)
	handle("DELETE "+base+"/assets/{asset}/works/{work}", auth.PermPropertyWrite, deleteStrataWorkHandler)
	handle("GET "+base+"/forecast", auth.PermPropertyRead, getStrataForecastHandler)
	handle("PUT "+base+"/forecast", auth.PermPropertyWrite, putStrataForecastHandler)
}

// requireStrataTreasurer loads path scheme {id} of the request's org (404
// when absent) and requires the org to hold the treasurer position on it
// (403 otherwise). On failure it writes the response and returns false.
func requireStrataTreasurer(w http.ResponseWriter, r *http.Request, d module.Deps) (StrataScheme, bool) {
	id, ok := module.PathID(r)
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return StrataScheme{}, false
	}
	scheme, err := GetStrataScheme(r.Context(), d.Pool, auth.From(r.Context()).OrgID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return StrataScheme{}, false
	}
	if !scheme.IsTreasurer {
		module.WriteError(w, http.StatusForbidden, errNotTreasurer)
		return StrataScheme{}, false
	}
	return scheme, true
}

func pathInt(r *http.Request, name string) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return v, err == nil
}

type strataAssetBody struct {
	Location        string `json:"location"`
	WorkType        string `json:"work_type"`
	Description     string `json:"description"`
	LifeYears       int    `json:"life_years"`
	NextDueFY       int    `json:"next_due_fy"`
	ReplacementCost int64  `json:"replacement_cost"`
	Notes           string `json:"notes"`
}

func (b strataAssetBody) asset(id int64) StrataAsset {
	return StrataAsset{ID: id, Location: b.Location, WorkType: b.WorkType, Description: b.Description,
		LifeYears: b.LifeYears, NextDueFY: b.NextDueFY, ReplacementCost: core.Cents(b.ReplacementCost), Notes: b.Notes}
}

// StrataAssetResponse is an asset register item as JSON, shared by the
// staff and strata member portal routes.
type StrataAssetResponse struct {
	ID              int64  `json:"id"`
	Location        string `json:"location"`
	WorkType        string `json:"work_type"`
	Description     string `json:"description"`
	LifeYears       int    `json:"life_years"`
	NextDueFY       int    `json:"next_due_fy"`
	ReplacementCost int64  `json:"replacement_cost"`
	CostUpdatedOn   string `json:"cost_updated_on"`
	Notes           string `json:"notes"`
	Overdue         bool   `json:"overdue"`
}

// yearOne is the forecast's year-1 FY, or 0 when no settings are saved (so
// nothing reads as overdue).
func yearOne(ctx context.Context, q core.Querier, orgID, schemeID int64) (int, error) {
	s, err := GetStrataForecastSettings(ctx, q, orgID, schemeID)
	if err != nil || s == nil {
		return 0, err
	}
	return YearOneFY(s.OpeningAsAt, s.FYStartMonth), nil
}

func assetResponse(a StrataAsset, y1 int) StrataAssetResponse {
	return StrataAssetResponse{ID: a.ID, Location: a.Location, WorkType: a.WorkType, Description: a.Description,
		LifeYears: a.LifeYears, NextDueFY: a.NextDueFY, ReplacementCost: int64(a.ReplacementCost),
		CostUpdatedOn: a.CostUpdatedOn.Format(time.DateOnly), Notes: a.Notes, Overdue: y1 > 0 && a.NextDueFY < y1}
}

// ListStrataAssetsJSON lists scheme schemeID's register with overdue flags
// against the forecast's year 1.
func ListStrataAssetsJSON(ctx context.Context, q core.Querier, orgID, schemeID int64) ([]StrataAssetResponse, error) {
	assets, err := ListStrataAssets(ctx, q, orgID, schemeID)
	if err != nil {
		return nil, err
	}
	y1, err := yearOne(ctx, q, orgID, schemeID)
	if err != nil {
		return nil, err
	}
	resp := make([]StrataAssetResponse, len(assets))
	for i, a := range assets {
		resp[i] = assetResponse(a, y1)
	}
	return resp, nil
}

func listStrataAssetsHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	resp, err := ListStrataAssetsJSON(r.Context(), d.Pool, s.OrgID, s.ID)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, resp)
}

// writeAsset runs fn in a transaction with an audit row and responds with
// the resulting asset.
func writeAsset(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme, status int, action string, body any,
	fn func(tx pgx.Tx) (StrataAsset, error)) {
	p := auth.From(r.Context())
	var a StrataAsset
	var y1 int
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		var err error
		if a, err = fn(tx); err != nil {
			return err
		}
		if y1, err = yearOne(r.Context(), tx, s.OrgID, s.ID); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, s.OrgID, &p.UserID, "strata_asset", a.ID, action, body)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, status, assetResponse(a, y1))
}

func createStrataAssetHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	var body strataAssetBody
	if err := module.ReadJSON(r, &body); err != nil {
		module.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	writeAsset(w, r, d, s, http.StatusCreated, "create", body, func(tx pgx.Tx) (StrataAsset, error) {
		return CreateStrataAsset(r.Context(), tx, s.OrgID, s.ID, body.asset(0))
	})
}

func updateStrataAssetHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	id, ok := pathInt(r, "asset")
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var body strataAssetBody
	if err := module.ReadJSON(r, &body); err != nil {
		module.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	writeAsset(w, r, d, s, http.StatusOK, "update", body, func(tx pgx.Tx) (StrataAsset, error) {
		return UpdateStrataAsset(r.Context(), tx, s.OrgID, s.ID, body.asset(id))
	})
}

func deleteStrataAssetHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	id, ok := pathInt(r, "asset")
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	p := auth.From(r.Context())
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		if err := DeleteStrataAsset(r.Context(), tx, s.OrgID, s.ID, id); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, s.OrgID, &p.UserID, "strata_asset", id, "delete", nil)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type strataWorkBody struct {
	CompletedOn string `json:"completed_on"`
	ActualCost  int64  `json:"actual_cost"`
	Note        string `json:"note"`
}

type strataWorkResponse struct {
	ID          int64  `json:"id"`
	CompletedOn string `json:"completed_on"`
	ActualCost  int64  `json:"actual_cost"`
	Note        string `json:"note"`
}

func workResponse(wk StrataAssetWork) strataWorkResponse {
	return strataWorkResponse{ID: wk.ID, CompletedOn: wk.CompletedOn.Format(time.DateOnly), ActualCost: int64(wk.ActualCost), Note: wk.Note}
}

func listStrataWorksHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	id, ok := pathInt(r, "asset")
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	works, err := ListStrataAssetWorks(r.Context(), d.Pool, s.OrgID, s.ID, id)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	resp := make([]strataWorkResponse, len(works))
	for i, wk := range works {
		resp[i] = workResponse(wk)
	}
	module.WriteJSON(w, http.StatusOK, resp)
}

func recordStrataWorkHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	id, ok := pathInt(r, "asset")
	if !ok {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var body strataWorkBody
	if err := module.ReadJSON(r, &body); err != nil {
		module.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var completed time.Time
	if body.CompletedOn != "" {
		var err error
		if completed, err = time.Parse(time.DateOnly, body.CompletedOn); err != nil {
			module.WriteError(w, http.StatusUnprocessableEntity, "completed_on must be YYYY-MM-DD")
			return
		}
	}
	p := auth.From(r.Context())
	var wk StrataAssetWork
	var a StrataAsset
	var y1 int
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		var err error
		if wk, a, err = RecordStrataAssetWork(r.Context(), tx, s.OrgID, s.ID, id,
			StrataAssetWork{CompletedOn: completed, ActualCost: core.Cents(body.ActualCost), Note: body.Note}); err != nil {
			return err
		}
		if y1, err = yearOne(r.Context(), tx, s.OrgID, s.ID); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, s.OrgID, &p.UserID, "strata_asset_work", wk.ID, "create", body)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusCreated, struct {
		Work  strataWorkResponse  `json:"work"`
		Asset StrataAssetResponse `json:"asset"`
	}{workResponse(wk), assetResponse(a, y1)})
}

func deleteStrataWorkHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	asset, ok1 := pathInt(r, "asset")
	work, ok2 := pathInt(r, "work")
	if !ok1 || !ok2 {
		module.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	p := auth.From(r.Context())
	err := module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		if err := DeleteStrataAssetWork(r.Context(), tx, s.OrgID, s.ID, asset, work); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, s.OrgID, &p.UserID, "strata_asset_work", work, "delete", nil)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type levyOverrideJSON struct {
	FY     int   `json:"fy"`
	Amount int64 `json:"amount"`
}

type forecastSettingsJSON struct {
	FYStartMonth   int                `json:"fy_start_month"`
	OpeningBalance int64              `json:"opening_balance"`
	OpeningAsAt    string             `json:"opening_as_at"`
	InflationBP    int                `json:"inflation_bp"`
	InterestBP     int                `json:"interest_bp"`
	TaxBP          int                `json:"tax_bp"`
	HorizonYears   int                `json:"horizon_years"`
	Floor          int64              `json:"floor"`
	LevyMethod     string             `json:"levy_method"`
	Overrides      []levyOverrideJSON `json:"overrides"`
}

type forecastYearJSON struct {
	N              int    `json:"n"`
	FY             int    `json:"fy"`
	Label          string `json:"label"`
	Opening        int64  `json:"opening"`
	Levy           int64  `json:"levy"`
	Expenditure    int64  `json:"expenditure"`
	RecordedWorks  int64  `json:"recorded_works"`
	Interest       int64  `json:"interest"`
	Tax            int64  `json:"tax"`
	Closing        int64  `json:"closing"`
	LevyOverridden bool   `json:"levy_overridden"`
	BelowFloor     bool   `json:"below_floor"`
	InWindow       bool   `json:"in_window"`
}

type forecastItemJSON struct {
	AssetID     int64   `json:"asset_id"`
	Overdue     bool    `json:"overdue"`
	Expenditure []int64 `json:"expenditure"`
	Accrual     []int64 `json:"accrual"`
}

type complianceJSON struct {
	Pass           bool  `json:"pass"`
	FirstFailingFY int   `json:"first_failing_fy"`
	WindowFailures []int `json:"window_failures"`
	LaterFailures  []int `json:"later_failures"`
}

type forecastResultJSON struct {
	Years      []forecastYearJSON `json:"years"`
	Items      []forecastItemJSON `json:"items"`
	Compliance complianceJSON     `json:"compliance"`
	SmoothBase int64              `json:"smooth_base"`
}

// StrataForecastResponse carries the register the forecast was computed
// from, so a page never pairs one revision's assets with another's
// forecast. Shared by the staff and strata member portal routes.
type StrataForecastResponse struct {
	Settings *forecastSettingsJSON `json:"settings"`
	Forecast *forecastResultJSON   `json:"forecast"`
	Assets   []StrataAssetResponse `json:"assets"`
}

func cents64(xs []core.Cents) []int64 {
	if xs == nil {
		return nil
	}
	out := make([]int64, len(xs))
	for i, x := range xs {
		out[i] = int64(x)
	}
	return out
}

func settingsJSON(s StrataForecastSettings) *forecastSettingsJSON {
	out := &forecastSettingsJSON{FYStartMonth: s.FYStartMonth, OpeningBalance: int64(s.OpeningBalance),
		OpeningAsAt: s.OpeningAsAt.Format(time.DateOnly), InflationBP: s.InflationBP, InterestBP: s.InterestBP,
		TaxBP: s.TaxBP, HorizonYears: s.HorizonYears, Floor: int64(s.Floor), LevyMethod: string(s.Method),
		Overrides: []levyOverrideJSON{}}
	for fy := range s.Overrides {
		out.Overrides = append(out.Overrides, levyOverrideJSON{FY: fy, Amount: int64(s.Overrides[fy])})
	}
	slices.SortFunc(out.Overrides, func(a, b levyOverrideJSON) int { return a.FY - b.FY })
	return out
}

// forecastFor computes the scheme's forecast; settings and forecast are nil
// (and assets empty) when no settings are saved.
func forecastFor(ctx context.Context, q core.Querier, s StrataScheme) (StrataForecastResponse, error) {
	fc, err := ComputeStrataForecast(ctx, q, s.OrgID, s.ID)
	if err != nil || fc == nil {
		return StrataForecastResponse{Assets: []StrataAssetResponse{}}, err
	}
	res := fc.Result
	out := &forecastResultJSON{SmoothBase: int64(res.SmoothBase),
		Years: make([]forecastYearJSON, len(res.Years)), Items: make([]forecastItemJSON, len(res.Items)),
		Compliance: complianceJSON{Pass: res.Compliance.Pass, FirstFailingFY: res.Compliance.FirstFailingFY,
			WindowFailures: res.Compliance.WindowFailures, LaterFailures: res.Compliance.LaterFailures}}
	for i, y := range res.Years {
		out.Years[i] = forecastYearJSON{N: y.N, FY: y.FY, Label: y.Label, Opening: int64(y.Opening), Levy: int64(y.Levy),
			Expenditure: int64(y.Expenditure), RecordedWorks: int64(y.RecordedWorks), Interest: int64(y.Interest),
			Tax: int64(y.Tax), Closing: int64(y.Closing),
			LevyOverridden: y.LevyOverridden, BelowFloor: y.BelowFloor, InWindow: y.InWindow}
	}
	for i, it := range res.Items {
		out.Items[i] = forecastItemJSON{AssetID: it.AssetID, Overdue: it.Overdue,
			Expenditure: cents64(it.Expenditure), Accrual: cents64(it.Accrual)}
	}
	y1 := YearOneFY(fc.Settings.OpeningAsAt, fc.Settings.FYStartMonth)
	assets := make([]StrataAssetResponse, len(fc.Assets))
	for i, a := range fc.Assets {
		assets[i] = assetResponse(a, y1)
	}
	return StrataForecastResponse{Settings: settingsJSON(fc.Settings), Forecast: out, Assets: assets}, nil
}

// ReadStrataForecast computes scheme s's forecast from one read-only
// snapshot, so settings, overrides, register and works agree.
func ReadStrataForecast(ctx context.Context, pool *pgxpool.Pool, s StrataScheme) (StrataForecastResponse, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return StrataForecastResponse{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // read-only; nothing to keep
	return forecastFor(ctx, tx, s)
}

func getStrataForecastHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	resp, err := ReadStrataForecast(r.Context(), d.Pool, s)
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, resp)
}

func putStrataForecastHandler(w http.ResponseWriter, r *http.Request, d module.Deps, s StrataScheme) {
	var body forecastSettingsJSON
	if err := module.ReadJSON(r, &body); err != nil {
		module.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	asAt, err := time.Parse(time.DateOnly, body.OpeningAsAt)
	if err != nil {
		module.WriteError(w, http.StatusUnprocessableEntity, "opening_as_at must be YYYY-MM-DD")
		return
	}
	settings := StrataForecastSettings{FYStartMonth: body.FYStartMonth, OpeningBalance: core.Cents(body.OpeningBalance),
		OpeningAsAt: asAt, InflationBP: body.InflationBP, InterestBP: body.InterestBP, TaxBP: body.TaxBP,
		HorizonYears: body.HorizonYears, Floor: core.Cents(body.Floor), Method: LevyMethod(body.LevyMethod),
		Overrides: map[int]core.Cents{}}
	for _, o := range body.Overrides {
		if _, dup := settings.Overrides[o.FY]; dup {
			module.WriteError(w, http.StatusUnprocessableEntity, "each levy override year must appear once")
			return
		}
		settings.Overrides[o.FY] = core.Cents(o.Amount)
	}
	p := auth.From(r.Context())
	var resp StrataForecastResponse
	err = module.RunInTx(r.Context(), d.Pool, func(tx pgx.Tx) error {
		if _, err := PutStrataForecastSettings(r.Context(), tx, s.OrgID, s.ID, settings); err != nil {
			return err
		}
		var err error
		if resp, err = forecastFor(r.Context(), tx, s); err != nil {
			return err
		}
		return core.Audit(r.Context(), tx, s.OrgID, &p.UserID, "strata_forecast", s.ID, "update", body)
	})
	if err != nil {
		module.WriteCoreError(w, err)
		return
	}
	module.WriteJSON(w, http.StatusOK, resp)
}
