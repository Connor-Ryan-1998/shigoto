-- Numbers each org's invoices per issue date for the readable daily ID
-- INV-YYYYMMDD-NN, which becomes the invoice's payment reference at issue.
-- Taken in the issuing transaction, so a rollback releases the count.
-- Invoices issued before this table existed keep their random reference.
CREATE TABLE invoice_day_counters (
    org_id      bigint NOT NULL REFERENCES orgs,
    day         date NOT NULL,
    last_number int NOT NULL,
    PRIMARY KEY (org_id, day)
);
