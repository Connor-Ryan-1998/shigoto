-- Strata compliance reports: new document types, the date each compliance
-- report is valid until, and the scheme's next AGM date the compliance
-- card measures against.
ALTER TABLE strata_documents DROP CONSTRAINT strata_documents_doc_type_check;
ALTER TABLE strata_documents ADD CONSTRAINT strata_documents_doc_type_check CHECK (doc_type IN (
    'minutes', 'by_laws', 'cms', 'levy_notice', 'budget', 'financial_statement', 'sinking_fund_forecast', 'other',
    'insurance_valuation', 'pool_safety_certificate', 'fire_safety_statement', 'fire_evacuation_plan',
    'asbestos_register', 'whs_audit', 'lift_inspection'));

ALTER TABLE strata_documents ADD COLUMN valid_until date
    CHECK (valid_until IS NULL OR valid_until >= document_date);

-- Existing sinking fund forecasts take the default five-year validity so
-- they appear on the compliance card straight away.
UPDATE strata_documents SET valid_until = (document_date + interval '5 years')::date
    WHERE doc_type = 'sinking_fund_forecast';

ALTER TABLE strata_schemes ADD COLUMN next_agm_date date;
