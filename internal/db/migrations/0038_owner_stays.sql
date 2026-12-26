-- Periods the owner lived in a property, with the share of the home they
-- used (basis points). They may overlap leases, but not each other; the
-- app enforces that while holding the property's row lock. The rental tax
-- reports use them to work out the claimable share of costs.
CREATE TABLE owner_stays (
    id              bigserial PRIMARY KEY,
    org_id          bigint NOT NULL REFERENCES orgs,
    property_id     bigint NOT NULL REFERENCES properties,
    start_date      date NOT NULL,
    end_date        date,
    use_bp          int NOT NULL CHECK (use_bp BETWEEN 1 AND 10000),
    notes           text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE INDEX owner_stays_property ON owner_stays (property_id, start_date);
