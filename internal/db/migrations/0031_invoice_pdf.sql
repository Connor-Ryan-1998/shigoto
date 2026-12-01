-- The invoice PDF stored when the invoice is issued, so the client's copy
-- never changes. NULL for drafts and for invoices issued before this
-- column existed (their PDF is stored the first time it is opened).
ALTER TABLE invoices ADD COLUMN pdf_file_id bigint REFERENCES files;
