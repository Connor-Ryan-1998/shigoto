-- Work items: a maintenance ticket becomes one type of work on a property.
-- Only repairs belong to a lease and so to tenants; other types may name
-- the strata scheme whose residents can read them. Tasks are the steps of
-- any item. Notes are staff-only unless shared with residents.
ALTER TABLE maintenance_tickets
    ADD COLUMN work_type text NOT NULL DEFAULT 'repair'
        CHECK (work_type IN ('repair', 'planned', 'insurance', 'compliance', 'other')),
    ADD COLUMN strata_scheme_id bigint;
ALTER TABLE maintenance_tickets ADD CONSTRAINT maintenance_tickets_strata_scheme_fk
    FOREIGN KEY (org_id, strata_scheme_id) REFERENCES strata_schemes (org_id, id);
ALTER TABLE maintenance_tickets ADD CONSTRAINT maintenance_tickets_audience
    CHECK (CASE WHEN work_type = 'repair' THEN strata_scheme_id IS NULL
                ELSE lease_id IS NULL AND raised_by_contact_id IS NULL END);
ALTER TABLE maintenance_tickets DROP CONSTRAINT maintenance_tickets_status_check;
ALTER TABLE maintenance_tickets ADD CONSTRAINT maintenance_tickets_status_check
    CHECK (CASE WHEN work_type = 'repair'
                THEN status IN ('new', 'viewed', 'assigned', 'scheduled', 'completed', 'cancelled')
                ELSE status IN ('open', 'in_progress', 'completed', 'cancelled') END);
CREATE INDEX maintenance_tickets_strata_scheme ON maintenance_tickets (org_id, strata_scheme_id)
    WHERE strata_scheme_id IS NOT NULL;

CREATE TABLE maintenance_tasks (
    id           bigserial PRIMARY KEY,
    org_id       bigint NOT NULL REFERENCES orgs,
    ticket_id    bigint NOT NULL REFERENCES maintenance_tickets,
    title        text NOT NULL CHECK (length(title) BETWEEN 1 AND 120),
    details      text NOT NULL DEFAULT '' CHECK (length(details) <= 4000),
    due_on       date,
    status       text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'done', 'cancelled')),
    completed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (ticket_id, id),
    CHECK ((status = 'done') = (completed_at IS NOT NULL))
);

ALTER TABLE maintenance_events
    ADD COLUMN task_id bigint,
    ADD COLUMN resident_visible boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT maintenance_events_task_fk FOREIGN KEY (ticket_id, task_id) REFERENCES maintenance_tasks (ticket_id, id),
    ADD CONSTRAINT maintenance_events_resident_notes CHECK (NOT resident_visible OR kind = 'note');
