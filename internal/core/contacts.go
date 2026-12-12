package core

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Contact is a tenant, client, supplier or strata member an org deals
// with. A strata member reviews one strata scheme of the org through the
// portal; StrataSchemeID names it and is nil for every other kind.
type Contact struct {
	ID                  int64
	OrgID               int64
	Kind                string
	Name                string
	Email               string
	Phone               string
	CompanyName         string
	ABN                 string
	ProviderCustomerRef string
	StrataSchemeID      *int64
}

// KindStrataMember is the contact kind of a strata member.
const KindStrataMember = "strata_member"

var (
	errSchemeRequired  = fmt.Errorf("%w: strata_scheme_id is required for a strata member", ErrInvalidInput)
	errSchemeNotMember = fmt.Errorf("%w: strata_scheme_id is only for strata members", ErrInvalidInput)
	errSchemeForeign   = fmt.Errorf("%w: strata_scheme_id is not a scheme in this organisation", ErrInvalidInput)
)

const contactColumns = `id, org_id, kind, name, coalesce(email,''), coalesce(phone,''),
	coalesce(company_name,''), coalesce(abn,''), coalesce(provider_customer_ref,''), strata_scheme_id`

func scanContact(row pgx.Row) (Contact, error) {
	var c Contact
	err := row.Scan(&c.ID, &c.OrgID, &c.Kind, &c.Name, &c.Email, &c.Phone,
		&c.CompanyName, &c.ABN, &c.ProviderCustomerRef, &c.StrataSchemeID)
	return c, err
}

// checkContactScheme enforces that a strata member names a scheme and no
// other kind does.
func checkContactScheme(kind string, schemeID *int64) error {
	switch {
	case kind == KindStrataMember && schemeID == nil:
		return errSchemeRequired
	case kind != KindStrataMember && schemeID != nil:
		return errSchemeNotMember
	}
	return nil
}

// mapSchemeFK turns the composite foreign key's violation (a scheme that
// isn't in the contact's org, or doesn't exist) into errSchemeForeign.
func mapSchemeFK(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName == "contacts_strata_scheme_fk" {
		return errSchemeForeign
	}
	return err
}

// CreateContact inserts a new contact for orgID and returns it.
func CreateContact(ctx context.Context, q Querier, orgID int64, c Contact) (Contact, error) {
	if err := checkContactScheme(c.Kind, c.StrataSchemeID); err != nil {
		return Contact{}, err
	}
	row := q.QueryRow(ctx, `
		INSERT INTO contacts (org_id, kind, name, email, phone, company_name, abn, provider_customer_ref, strata_scheme_id)
		VALUES ($1, $2, $3, NULLIF($4,''), NULLIF($5,''), NULLIF($6,''), NULLIF($7,''), NULLIF($8,''), $9)
		RETURNING `+contactColumns,
		orgID, c.Kind, c.Name, c.Email, c.Phone, c.CompanyName, c.ABN, c.ProviderCustomerRef, c.StrataSchemeID,
	)
	created, err := scanContact(row)
	return created, mapSchemeFK(err)
}

// GetContact looks up a contact by id, scoped to orgID. It returns
// ErrNotFound if no such contact exists in that org.
func GetContact(ctx context.Context, q Querier, orgID, id int64) (Contact, error) {
	row := q.QueryRow(ctx, `SELECT `+contactColumns+` FROM contacts WHERE org_id = $1 AND id = $2`, orgID, id)
	c, err := scanContact(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	return c, err
}

// UpdateContact replaces profile details without changing kind or provider
// identity. A strata member's scheme is replaced too (moving which scheme
// they can review); for any other kind c.StrataSchemeID must be nil.
func UpdateContact(ctx context.Context, q Querier, orgID, id int64, c Contact) (Contact, error) {
	var kind string
	err := q.QueryRow(ctx, `SELECT kind FROM contacts WHERE org_id = $1 AND id = $2 FOR UPDATE`, orgID, id).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	if err != nil {
		return Contact{}, err
	}
	if err := checkContactScheme(kind, c.StrataSchemeID); err != nil {
		return Contact{}, err
	}
	updated, err := scanContact(q.QueryRow(ctx, `
		UPDATE contacts SET name=$3, email=NULLIF($4,''), phone=NULLIF($5,''),
			company_name=NULLIF($6,''), abn=NULLIF($7,''), strata_scheme_id=$8
		WHERE org_id=$1 AND id=$2
		RETURNING `+contactColumns, orgID, id, c.Name, c.Email, c.Phone, c.CompanyName, c.ABN, c.StrataSchemeID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	return updated, mapSchemeFK(err)
}

// ListContacts lists an org's contacts, optionally filtered by kind. An
// empty kind returns every contact.
func ListContacts(ctx context.Context, q Querier, orgID int64, kind string) ([]Contact, error) {
	var rows pgx.Rows
	var err error
	if kind == "" {
		rows, err = q.Query(ctx, `SELECT `+contactColumns+` FROM contacts WHERE org_id = $1 ORDER BY id`, orgID)
	} else {
		rows, err = q.Query(ctx, `SELECT `+contactColumns+` FROM contacts WHERE org_id = $1 AND kind = $2 ORDER BY id`, orgID, kind)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	contacts := []Contact{}
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		contacts = append(contacts, c)
	}
	return contacts, rows.Err()
}
