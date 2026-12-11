package property

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
)

// StrataAsset is one capital item in a scheme's sinking fund register.
type StrataAsset struct {
	ID, SchemeID                    int64
	Location, WorkType, Description string
	LifeYears, NextDueFY            int
	ReplacementCost                 core.Cents
	CostUpdatedOn                   time.Time
	Notes                           string
}

// StrataAssetWork is a completed replacement or major repair of an asset.
type StrataAssetWork struct {
	ID, AssetID int64
	CompletedOn time.Time
	ActualCost  core.Cents
	Note        string
}

// StrataForecastSettings are a scheme's saved forecast assumptions and
// adopted levies (by FY start year).
type StrataForecastSettings struct {
	FYStartMonth, InflationBP, InterestBP, TaxBP, HorizonYears int
	OpeningBalance, Floor                                      core.Cents
	OpeningAsAt                                                time.Time
	Method                                                     LevyMethod
	Overrides                                                  map[int]core.Cents
}

// DefaultFYStartMonth is July, used until a scheme saves forecast settings.
const DefaultFYStartMonth = 7

// maxSinkingFundCents bounds every amount ($1bn, the server's usual money
// bound) so forecast sums stay far from int64 overflow.
const maxSinkingFundCents = 100_000_000_000

// requireScheme returns core.ErrNotFound unless scheme schemeID is orgID's.
func requireScheme(ctx context.Context, q core.Querier, orgID, schemeID int64) error {
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM strata_schemes WHERE org_id = $1 AND id = $2)`, orgID, schemeID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return core.ErrNotFound
	}
	return nil
}

func normaliseStrataAsset(a StrataAsset) (StrataAsset, error) {
	for _, f := range []struct {
		name string
		v    *string
	}{{"location", &a.Location}, {"work_type", &a.WorkType}, {"description", &a.Description}} {
		*f.v = strings.TrimSpace(*f.v)
		if *f.v == "" || len([]rune(*f.v)) > 200 {
			return a, invalid("%s must be 1 to 200 characters", f.name)
		}
	}
	a.Notes = strings.TrimSpace(a.Notes)
	switch {
	case a.LifeYears < 1 || a.LifeYears > 100:
		return a, invalid("life_years must be 1 to 100")
	case a.NextDueFY < 1900 || a.NextDueFY > 2200:
		return a, invalid("next_due_fy must be 1900 to 2200")
	case a.ReplacementCost < 0 || a.ReplacementCost > maxSinkingFundCents:
		return a, invalid("replacement_cost must be $0 to $1,000,000,000")
	}
	return a, nil
}

const strataAssetColumns = `id, scheme_id, location, work_type, description, life_years, next_due_fy, replacement_cost, cost_updated_on, notes`

func scanStrataAsset(row pgx.Row) (StrataAsset, error) {
	var a StrataAsset
	err := row.Scan(&a.ID, &a.SchemeID, &a.Location, &a.WorkType, &a.Description, &a.LifeYears, &a.NextDueFY,
		&a.ReplacementCost, &a.CostUpdatedOn, &a.Notes)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, core.ErrNotFound
	}
	return a, err
}

// ListStrataAssets lists scheme schemeID's register in entry order.
func ListStrataAssets(ctx context.Context, q core.Querier, orgID, schemeID int64) ([]StrataAsset, error) {
	if err := requireScheme(ctx, q, orgID, schemeID); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT `+strataAssetColumns+` FROM strata_assets WHERE org_id = $1 AND scheme_id = $2 ORDER BY id`, orgID, schemeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StrataAsset{}
	for rows.Next() {
		a, err := scanStrataAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateStrataAsset adds a to scheme schemeID's register.
func CreateStrataAsset(ctx context.Context, q core.Querier, orgID, schemeID int64, a StrataAsset) (StrataAsset, error) {
	a, err := normaliseStrataAsset(a)
	if err != nil {
		return StrataAsset{}, err
	}
	if err := requireScheme(ctx, q, orgID, schemeID); err != nil {
		return StrataAsset{}, err
	}
	return scanStrataAsset(q.QueryRow(ctx, `
		INSERT INTO strata_assets (org_id, scheme_id, location, work_type, description, life_years, next_due_fy, replacement_cost, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+strataAssetColumns,
		orgID, schemeID, a.Location, a.WorkType, a.Description, a.LifeYears, a.NextDueFY, a.ReplacementCost, a.Notes))
}

// UpdateStrataAsset replaces asset a.ID's fields. cost_updated_on moves to
// today only when the replacement cost changes.
func UpdateStrataAsset(ctx context.Context, q core.Querier, orgID, schemeID int64, a StrataAsset) (StrataAsset, error) {
	a, err := normaliseStrataAsset(a)
	if err != nil {
		return StrataAsset{}, err
	}
	return scanStrataAsset(q.QueryRow(ctx, `
		UPDATE strata_assets SET location = $4, work_type = $5, description = $6, life_years = $7, next_due_fy = $8,
			cost_updated_on = CASE WHEN replacement_cost = $9 THEN cost_updated_on ELSE current_date END,
			replacement_cost = $9, notes = $10
		WHERE org_id = $1 AND scheme_id = $2 AND id = $3
		RETURNING `+strataAssetColumns,
		orgID, schemeID, a.ID, a.Location, a.WorkType, a.Description, a.LifeYears, a.NextDueFY, a.ReplacementCost, a.Notes))
}

// DeleteStrataAsset removes an asset and its works history.
func DeleteStrataAsset(ctx context.Context, q core.Querier, orgID, schemeID, assetID int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM strata_assets WHERE org_id = $1 AND scheme_id = $2 AND id = $3`, orgID, schemeID, assetID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return core.ErrNotFound
	}
	return nil
}

func requireAsset(ctx context.Context, q core.Querier, orgID, schemeID, assetID int64) (StrataAsset, error) {
	return scanStrataAsset(q.QueryRow(ctx, `SELECT `+strataAssetColumns+` FROM strata_assets WHERE org_id = $1 AND scheme_id = $2 AND id = $3`,
		orgID, schemeID, assetID))
}

const strataWorkColumns = `id, asset_id, completed_on, actual_cost, note`

func scanStrataWork(row pgx.Row) (StrataAssetWork, error) {
	var w StrataAssetWork
	err := row.Scan(&w.ID, &w.AssetID, &w.CompletedOn, &w.ActualCost, &w.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return w, core.ErrNotFound
	}
	return w, err
}

// ListStrataAssetWorks lists an asset's completed works, newest first.
func ListStrataAssetWorks(ctx context.Context, q core.Querier, orgID, schemeID, assetID int64) ([]StrataAssetWork, error) {
	if _, err := requireAsset(ctx, q, orgID, schemeID, assetID); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT `+strataWorkColumns+` FROM strata_asset_works WHERE org_id = $1 AND asset_id = $2 ORDER BY completed_on DESC, id DESC`,
		orgID, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StrataAssetWork{}
	for rows.Next() {
		w, err := scanStrataWork(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// RecordStrataAssetWork stores a completed work and, when it is the asset's
// latest completion, rolls the next due FY to the completion's FY plus the
// asset's life, using the scheme's FY start month (July until settings are
// saved).
func RecordStrataAssetWork(ctx context.Context, q core.Querier, orgID, schemeID, assetID int64, w StrataAssetWork) (StrataAssetWork, StrataAsset, error) {
	w.Note = strings.TrimSpace(w.Note)
	switch {
	case w.CompletedOn.IsZero():
		return StrataAssetWork{}, StrataAsset{}, invalid("completed_on is required")
	case w.ActualCost < 0 || w.ActualCost > maxSinkingFundCents:
		return StrataAssetWork{}, StrataAsset{}, invalid("actual_cost must be $0 to $1,000,000,000")
	}
	a, err := requireAsset(ctx, q, orgID, schemeID, assetID)
	if err != nil {
		return StrataAssetWork{}, StrataAsset{}, err
	}
	month := DefaultFYStartMonth
	if err := q.QueryRow(ctx, `SELECT fy_start_month FROM strata_forecasts WHERE org_id = $1 AND scheme_id = $2`, orgID, schemeID).Scan(&month); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return StrataAssetWork{}, StrataAsset{}, err
	}
	created, err := scanStrataWork(q.QueryRow(ctx, `
		INSERT INTO strata_asset_works (org_id, asset_id, completed_on, actual_cost, note) VALUES ($1, $2, $3, $4, $5)
		RETURNING `+strataWorkColumns, orgID, assetID, w.CompletedOn, w.ActualCost, w.Note))
	if err != nil {
		return StrataAssetWork{}, StrataAsset{}, err
	}
	// Only the latest completion sets the schedule, so backfilling older
	// history never moves the next due year backwards.
	rolled, err := scanStrataAsset(q.QueryRow(ctx, `
		UPDATE strata_assets SET next_due_fy = $3 WHERE org_id = $1 AND id = $2
			AND NOT EXISTS (SELECT 1 FROM strata_asset_works WHERE asset_id = $2 AND completed_on > $4)
		RETURNING `+strataAssetColumns,
		orgID, assetID, YearOneFY(w.CompletedOn, month)+a.LifeYears, w.CompletedOn))
	if errors.Is(err, core.ErrNotFound) {
		return created, a, nil
	}
	return created, rolled, err
}

// DeleteStrataAssetWork removes a works record; the asset's next due FY is
// left for the user to correct.
func DeleteStrataAssetWork(ctx context.Context, q core.Querier, orgID, schemeID, assetID, workID int64) error {
	if _, err := requireAsset(ctx, q, orgID, schemeID, assetID); err != nil {
		return err
	}
	tag, err := q.Exec(ctx, `DELETE FROM strata_asset_works WHERE org_id = $1 AND asset_id = $2 AND id = $3`, orgID, assetID, workID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return core.ErrNotFound
	}
	return nil
}

func validateForecastSettings(s StrataForecastSettings) error {
	switch {
	case s.FYStartMonth < 1 || s.FYStartMonth > 12:
		return invalid("fy_start_month must be 1 to 12")
	case s.OpeningAsAt.IsZero():
		return invalid("opening_as_at is required")
	case s.InflationBP < 0 || s.InflationBP > 2000:
		return invalid("inflation must be 0%% to 20%%")
	case s.InterestBP < 0 || s.InterestBP > 2000:
		return invalid("interest must be 0%% to 20%%")
	case s.TaxBP < 0 || s.TaxBP > 10000:
		return invalid("tax must be 0%% to 100%%")
	case s.HorizonYears < 10 || s.HorizonYears > 30:
		return invalid("horizon_years must be 10 to 30")
	case s.OpeningBalance < -maxSinkingFundCents || s.OpeningBalance > maxSinkingFundCents:
		return invalid("opening_balance must be within $1,000,000,000")
	case s.Floor < 0 || s.Floor > maxSinkingFundCents:
		return invalid("floor must be $0 to $1,000,000,000")
	case s.Method != LevySmooth && s.Method != LevyAccrual:
		return invalid(`levy_method must be "smooth" or "accrual"`)
	}
	for fy, amount := range s.Overrides {
		if fy < 1900 || fy > 2200 || amount < 0 || amount > maxSinkingFundCents {
			return invalid("each levy override needs a year 1900 to 2200 and a non-negative amount")
		}
	}
	return nil
}

// GetStrataForecastSettings returns the scheme's saved settings, or nil when
// none are saved.
func GetStrataForecastSettings(ctx context.Context, q core.Querier, orgID, schemeID int64) (*StrataForecastSettings, error) {
	if err := requireScheme(ctx, q, orgID, schemeID); err != nil {
		return nil, err
	}
	var s StrataForecastSettings
	var method string
	err := q.QueryRow(ctx, `
		SELECT fy_start_month, opening_balance, opening_as_at, inflation_bp, interest_bp, tax_bp, horizon_years, floor_cents, levy_method
		FROM strata_forecasts WHERE org_id = $1 AND scheme_id = $2`, orgID, schemeID).
		Scan(&s.FYStartMonth, &s.OpeningBalance, &s.OpeningAsAt, &s.InflationBP, &s.InterestBP, &s.TaxBP, &s.HorizonYears, &s.Floor, &method)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.Method = LevyMethod(method)
	s.Overrides = map[int]core.Cents{}
	rows, err := q.Query(ctx, `SELECT fy, amount FROM strata_forecast_levy_overrides WHERE org_id = $1 AND scheme_id = $2`, orgID, schemeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var fy int
		var amount core.Cents
		if err := rows.Scan(&fy, &amount); err != nil {
			return nil, err
		}
		s.Overrides[fy] = amount
	}
	return &s, rows.Err()
}

// PutStrataForecastSettings saves s for the scheme, replacing all overrides.
func PutStrataForecastSettings(ctx context.Context, q core.Querier, orgID, schemeID int64, s StrataForecastSettings) (StrataForecastSettings, error) {
	if err := validateForecastSettings(s); err != nil {
		return StrataForecastSettings{}, err
	}
	if err := requireScheme(ctx, q, orgID, schemeID); err != nil {
		return StrataForecastSettings{}, err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO strata_forecasts (scheme_id, org_id, fy_start_month, opening_balance, opening_as_at, inflation_bp, interest_bp,
			tax_bp, horizon_years, floor_cents, levy_method)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (scheme_id) DO UPDATE SET fy_start_month = $3, opening_balance = $4, opening_as_at = $5, inflation_bp = $6,
			interest_bp = $7, tax_bp = $8, horizon_years = $9, floor_cents = $10, levy_method = $11, updated_at = now()`,
		schemeID, orgID, s.FYStartMonth, s.OpeningBalance, s.OpeningAsAt, s.InflationBP, s.InterestBP, s.TaxBP,
		s.HorizonYears, s.Floor, string(s.Method)); err != nil {
		return StrataForecastSettings{}, err
	}
	if _, err := q.Exec(ctx, `DELETE FROM strata_forecast_levy_overrides WHERE org_id = $1 AND scheme_id = $2`, orgID, schemeID); err != nil {
		return StrataForecastSettings{}, err
	}
	for fy, amount := range s.Overrides {
		if _, err := q.Exec(ctx, `INSERT INTO strata_forecast_levy_overrides (scheme_id, org_id, fy, amount) VALUES ($1, $2, $3, $4)`,
			schemeID, orgID, fy, amount); err != nil {
			return StrataForecastSettings{}, err
		}
	}
	saved, err := GetStrataForecastSettings(ctx, q, orgID, schemeID)
	if err != nil {
		return StrataForecastSettings{}, err
	}
	return *saved, nil
}

// StrataForecast is a computed forecast with the exact inputs it used.
type StrataForecast struct {
	Settings StrataForecastSettings
	Assets   []StrataAsset
	Result   ForecastResult
}

// ComputeStrataForecast loads the scheme's settings, register and the
// works completed after the opening balance date, and computes the
// forecast; nil when no settings are saved. Run it on one snapshot (a
// repeatable-read transaction) so the inputs agree with each other.
func ComputeStrataForecast(ctx context.Context, q core.Querier, orgID, schemeID int64) (*StrataForecast, error) {
	settings, err := GetStrataForecastSettings(ctx, q, orgID, schemeID)
	if err != nil || settings == nil {
		return nil, err
	}
	assets, err := ListStrataAssets(ctx, q, orgID, schemeID)
	if err != nil {
		return nil, err
	}
	recorded := map[int]core.Cents{}
	rows, err := q.Query(ctx, `
		SELECT w.completed_on, w.actual_cost FROM strata_asset_works w
		JOIN strata_assets a ON a.id = w.asset_id AND a.org_id = w.org_id
		WHERE a.org_id = $1 AND a.scheme_id = $2 AND w.completed_on > $3`, orgID, schemeID, settings.OpeningAsAt)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var on time.Time
		var cost core.Cents
		if err := rows.Scan(&on, &cost); err != nil {
			rows.Close()
			return nil, err
		}
		recorded[YearOneFY(on, settings.FYStartMonth)] += cost
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	in := make([]ForecastAsset, len(assets))
	for i, a := range assets {
		in[i] = ForecastAsset{ID: a.ID, LifeYears: a.LifeYears, NextDueFY: a.NextDueFY, Cost: a.ReplacementCost}
	}
	res := Forecast(ForecastSettings{FYStartMonth: settings.FYStartMonth, OpeningBalance: settings.OpeningBalance,
		OpeningAsAt: settings.OpeningAsAt, InflationBP: settings.InflationBP, InterestBP: settings.InterestBP,
		TaxBP: settings.TaxBP, HorizonYears: settings.HorizonYears, Floor: settings.Floor, Method: settings.Method,
		Overrides: settings.Overrides, RecordedWorks: recorded}, in)
	return &StrataForecast{Settings: *settings, Assets: assets, Result: res}, nil
}
