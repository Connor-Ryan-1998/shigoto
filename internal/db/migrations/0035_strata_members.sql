-- Strata members: portal contacts who review one strata scheme's records.
-- A strata_member contact always names a scheme of its own org; no other
-- kind ever does.
ALTER TABLE contacts DROP CONSTRAINT contacts_kind_check;
ALTER TABLE contacts ADD CONSTRAINT contacts_kind_check
    CHECK (kind IN ('tenant', 'client', 'supplier', 'strata_member'));
ALTER TABLE memberships DROP CONSTRAINT memberships_role_check;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_check
    CHECK (role IN ('owner', 'staff', 'bookkeeper', 'tenant', 'client', 'strata_member'));

ALTER TABLE strata_schemes ADD CONSTRAINT strata_schemes_org_id_id UNIQUE (org_id, id);
ALTER TABLE contacts ADD COLUMN strata_scheme_id bigint;
ALTER TABLE contacts ADD CONSTRAINT contacts_strata_scheme_fk
    FOREIGN KEY (org_id, strata_scheme_id) REFERENCES strata_schemes (org_id, id);
ALTER TABLE contacts ADD CONSTRAINT contacts_strata_scheme_kind
    CHECK ((kind = 'strata_member') = (strata_scheme_id IS NOT NULL));
CREATE INDEX contacts_strata_scheme ON contacts (strata_scheme_id) WHERE strata_scheme_id IS NOT NULL;
