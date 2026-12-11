-- Strata sinking fund: a scheme's capital asset register, completed works,
-- and the forecast assumptions and adopted levies the treasurer sets. FYs
-- are identified by the calendar year they start in. Rates are basis points.
CREATE TABLE strata_assets (
    id               bigserial PRIMARY KEY,
    org_id           bigint NOT NULL REFERENCES orgs,
    scheme_id        bigint NOT NULL REFERENCES strata_schemes,
    location         text NOT NULL CHECK (location <> '' AND length(location) <= 200),
    work_type        text NOT NULL CHECK (work_type <> '' AND length(work_type) <= 200),
    description      text NOT NULL CHECK (description <> '' AND length(description) <= 200),
    life_years       int NOT NULL CHECK (life_years BETWEEN 1 AND 100),
    next_due_fy      int NOT NULL CHECK (next_due_fy BETWEEN 1900 AND 2200),
    replacement_cost bigint NOT NULL CHECK (replacement_cost >= 0),
    cost_updated_on  date NOT NULL DEFAULT current_date,
    notes            text NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX strata_assets_scheme ON strata_assets (org_id, scheme_id);

CREATE TABLE strata_asset_works (
    id          bigserial PRIMARY KEY,
    org_id      bigint NOT NULL REFERENCES orgs,
    asset_id    bigint NOT NULL REFERENCES strata_assets ON DELETE CASCADE,
    completed_on date NOT NULL,
    actual_cost bigint NOT NULL CHECK (actual_cost >= 0),
    note        text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX strata_asset_works_asset ON strata_asset_works (asset_id);

CREATE TABLE strata_forecasts (
    scheme_id       bigint PRIMARY KEY REFERENCES strata_schemes,
    org_id          bigint NOT NULL REFERENCES orgs,
    fy_start_month  int NOT NULL DEFAULT 7 CHECK (fy_start_month BETWEEN 1 AND 12),
    opening_balance bigint NOT NULL,
    opening_as_at   date NOT NULL,
    inflation_bp    int NOT NULL CHECK (inflation_bp BETWEEN 0 AND 2000),
    interest_bp     int NOT NULL CHECK (interest_bp BETWEEN 0 AND 2000),
    tax_bp          int NOT NULL CHECK (tax_bp BETWEEN 0 AND 10000),
    horizon_years   int NOT NULL DEFAULT 15 CHECK (horizon_years BETWEEN 10 AND 30),
    floor_cents     bigint NOT NULL DEFAULT 0 CHECK (floor_cents >= 0),
    levy_method     text NOT NULL CHECK (levy_method IN ('smooth', 'accrual')),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE strata_forecast_levy_overrides (
    scheme_id bigint NOT NULL REFERENCES strata_forecasts ON DELETE CASCADE,
    org_id    bigint NOT NULL REFERENCES orgs,
    fy        int NOT NULL CHECK (fy BETWEEN 1900 AND 2200),
    amount    bigint NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (scheme_id, fy)
);
