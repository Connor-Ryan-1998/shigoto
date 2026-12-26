package property

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
)

const ownerStayColumns = `id, property_id, start_date, end_date, use_bp, notes`

func scanOwnerStay(row pgx.Row) (OwnerStay, error) {
	var s OwnerStay
	err := row.Scan(&s.ID, &s.PropertyID, &s.StartDate, &s.EndDate, &s.UseBP, &s.Notes)
	return s, err
}

// lockProperty holds propertyID's row until tx ends, so saves that must
// not overlap queue behind each other. It returns core.ErrNotFound unless
// the property is orgID's.
func lockProperty(ctx context.Context, tx pgx.Tx, orgID, propertyID int64) error {
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM properties WHERE org_id = $1 AND id = $2 FOR UPDATE`, orgID, propertyID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ErrNotFound
	}
	return err
}

// validateOwnerStay checks in, including that it doesn't overlap another
// stay on its property (itself aside). The caller holds the property lock.
func validateOwnerStay(ctx context.Context, tx pgx.Tx, orgID int64, in OwnerStay) error {
	if in.StartDate.IsZero() {
		return fmt.Errorf("%w: start_date is required", core.ErrInvalidInput)
	}
	if in.EndDate != nil && in.EndDate.Before(in.StartDate) {
		return fmt.Errorf("%w: end_date must not be before start_date", core.ErrInvalidInput)
	}
	if in.UseBP < 1 || in.UseBP > fullBP {
		return fmt.Errorf("%w: use_bp must be from 1 to %d", core.ErrInvalidInput, fullBP)
	}
	other, err := scanOwnerStay(tx.QueryRow(ctx, `
		SELECT `+ownerStayColumns+` FROM owner_stays
		WHERE org_id = $1 AND property_id = $2 AND id <> $3
		  AND start_date <= coalesce($5::date, 'infinity') AND coalesce(end_date, 'infinity') >= $4::date
		ORDER BY start_date LIMIT 1`, orgID, in.PropertyID, in.ID, in.StartDate, in.EndDate))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	end := "ongoing"
	if other.EndDate != nil {
		end = other.EndDate.Format(dateLayout)
	}
	return fmt.Errorf("%w: these dates overlap another owner stay (%s to %s)", core.ErrInvalidInput, other.StartDate.Format(dateLayout), end)
}

// CreateOwnerStay adds in to its property, scoped to orgID.
func CreateOwnerStay(ctx context.Context, tx pgx.Tx, orgID int64, in OwnerStay) (OwnerStay, error) {
	in.ID = 0
	if err := lockProperty(ctx, tx, orgID, in.PropertyID); err != nil {
		return OwnerStay{}, err
	}
	if err := validateOwnerStay(ctx, tx, orgID, in); err != nil {
		return OwnerStay{}, err
	}
	return scanOwnerStay(tx.QueryRow(ctx, `
		INSERT INTO owner_stays (org_id, property_id, start_date, end_date, use_bp, notes)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+ownerStayColumns,
		orgID, in.PropertyID, in.StartDate, in.EndDate, in.UseBP, in.Notes))
}

// UpdateOwnerStay replaces stay in.ID on in.PropertyID, scoped to orgID.
func UpdateOwnerStay(ctx context.Context, tx pgx.Tx, orgID int64, in OwnerStay) (OwnerStay, error) {
	if err := lockProperty(ctx, tx, orgID, in.PropertyID); err != nil {
		return OwnerStay{}, err
	}
	// Checked first, so an unknown stay is not reported as an overlap.
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM owner_stays WHERE org_id = $1 AND property_id = $2 AND id = $3)`,
		orgID, in.PropertyID, in.ID).Scan(&exists); err != nil {
		return OwnerStay{}, err
	}
	if !exists {
		return OwnerStay{}, core.ErrNotFound
	}
	if err := validateOwnerStay(ctx, tx, orgID, in); err != nil {
		return OwnerStay{}, err
	}
	s, err := scanOwnerStay(tx.QueryRow(ctx, `
		UPDATE owner_stays SET start_date = $4, end_date = $5, use_bp = $6, notes = $7
		WHERE org_id = $1 AND property_id = $2 AND id = $3 RETURNING `+ownerStayColumns,
		orgID, in.PropertyID, in.ID, in.StartDate, in.EndDate, in.UseBP, in.Notes))
	if errors.Is(err, pgx.ErrNoRows) {
		return OwnerStay{}, core.ErrNotFound
	}
	return s, err
}

// DeleteOwnerStay removes stay id from propertyID, scoped to orgID.
func DeleteOwnerStay(ctx context.Context, q core.Querier, orgID, propertyID, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM owner_stays WHERE org_id = $1 AND property_id = $2 AND id = $3`, orgID, propertyID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return core.ErrNotFound
	}
	return nil
}

// ListOwnerStays lists propertyID's stays, newest start first. It returns
// core.ErrNotFound if the property is not orgID's.
func ListOwnerStays(ctx context.Context, q core.Querier, orgID, propertyID int64) ([]OwnerStay, error) {
	if err := requireProperty(ctx, q, orgID, propertyID); err != nil {
		return nil, err
	}
	return queryOwnerStays(ctx, q, `
		SELECT `+ownerStayColumns+` FROM owner_stays
		WHERE org_id = $1 AND property_id = $2 ORDER BY start_date DESC, id DESC`, orgID, propertyID)
}

func queryOwnerStays(ctx context.Context, q core.Querier, sql string, args ...any) ([]OwnerStay, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OwnerStay{}
	for rows.Next() {
		s, err := scanOwnerStay(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// loadYearUse works out how each of props, all orgID's, was used over
// [from, to], keyed by property ID. A lease runs until it is terminated,
// as in LeaseActive.
func loadYearUse(ctx context.Context, q core.Querier, orgID int64, props []Property, from, to, today time.Time) (map[int64]YearUse, error) {
	ids := make([]int64, len(props))
	for i, p := range props {
		ids[i] = p.ID
	}
	rows, err := q.Query(ctx, `
		SELECT property_id, start_date, termination_date FROM leases
		WHERE org_id = $1 AND property_id = ANY($2) AND start_date <= $4 AND coalesce(termination_date, 'infinity') >= $3::date`,
		orgID, ids, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	leases := map[int64][]dateSpan{}
	for rows.Next() {
		var id int64
		var span dateSpan
		if err := rows.Scan(&id, &span.From, &span.To); err != nil {
			return nil, err
		}
		leases[id] = append(leases[id], span)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	list, err := queryOwnerStays(ctx, q, `
		SELECT `+ownerStayColumns+` FROM owner_stays
		WHERE org_id = $1 AND property_id = ANY($2) AND start_date <= $4 AND coalesce(end_date, 'infinity') >= $3::date`,
		orgID, ids, from, to)
	if err != nil {
		return nil, err
	}
	stays := map[int64][]OwnerStay{}
	for _, s := range list {
		stays[s.PropertyID] = append(stays[s.PropertyID], s)
	}

	out := make(map[int64]YearUse, len(props))
	for _, p := range props {
		out[p.ID] = yearUse(from, to, today, p.SettlementDate, leases[p.ID], stays[p.ID])
	}
	return out, nil
}
