-- Emails staff send to clients from a record (an invoice today; quotes and
-- statements later). One row per successful send: who sent what to whom,
-- and which stored file was attached.
CREATE TABLE email_log (
    id           bigserial PRIMARY KEY,
    org_id       bigint NOT NULL REFERENCES orgs,
    subject_type text NOT NULL,
    subject_id   bigint NOT NULL,
    recipient    text NOT NULL,
    subject      text NOT NULL,
    sent_by      bigint NOT NULL REFERENCES users,
    sent_at      timestamptz NOT NULL DEFAULT now(),
    file_id      bigint REFERENCES files
);

CREATE INDEX email_log_subject ON email_log (org_id, subject_type, subject_id, sent_at DESC);
