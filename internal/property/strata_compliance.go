package property

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
)

// ComplianceStatus is where a compliance report stands against today and
// the scheme's next AGM.
type ComplianceStatus string

const (
	ComplianceExpired   ComplianceStatus = "expired"
	ComplianceBeforeAGM ComplianceStatus = "before_agm"
	ComplianceCurrent   ComplianceStatus = "current"
)

// NextAGM is the scheme's next AGM date and where it came from: "set" by
// the user, or "estimated" a year after the last AGM in the minutes.
type NextAGM struct {
	Date   time.Time
	Source string
}

// ComplianceReport is the current (latest-dated) report of one compliance
// type and its status.
type ComplianceReport struct {
	DocType                  StrataDocType
	DocumentID               int64
	Title                    string
	DocumentDate, ValidUntil time.Time
	Status                   ComplianceStatus
}

// ResolveNextAGM picks the next AGM: the set date when it is not before
// today, else a year after lastAGMMeeting when that is not before today,
// else none. lapsed is the set date when it has passed, so the user can
// be told to set the next one.
func ResolveNextAGM(set, lastAGMMeeting *time.Time, today time.Time) (next *NextAGM, lapsed *time.Time) {
	if set != nil {
		if !set.Before(today) {
			return &NextAGM{Date: *set, Source: "set"}, nil
		}
		lapsed = set
	}
	if lastAGMMeeting != nil {
		if est := lastAGMMeeting.AddDate(1, 0, 0); !est.Before(today) {
			return &NextAGM{Date: est, Source: "estimated"}, lapsed
		}
	}
	return nil, lapsed
}

// ComplianceStatusOf rates a report valid until validUntil: expired once
// that date has passed, before_agm when it lapses on or before the next
// AGM, otherwise current.
func ComplianceStatusOf(validUntil time.Time, next *NextAGM, today time.Time) ComplianceStatus {
	switch {
	case validUntil.Before(today):
		return ComplianceExpired
	case next != nil && !validUntil.After(next.Date):
		return ComplianceBeforeAGM
	}
	return ComplianceCurrent
}

var complianceRank = map[ComplianceStatus]int{ComplianceExpired: 0, ComplianceBeforeAGM: 1, ComplianceCurrent: 2}

// SortCompliance orders reports worst first (expired, before AGM,
// current), then by the date they are valid until.
func SortCompliance(reports []ComplianceReport) {
	slices.SortStableFunc(reports, func(a, b ComplianceReport) int {
		if d := complianceRank[a.Status] - complianceRank[b.Status]; d != 0 {
			return d
		}
		return a.ValidUntil.Compare(b.ValidUntil)
	})
}

// StrataCompliance is a scheme's compliance summary as of Today.
type StrataCompliance struct {
	Today     time.Time
	NextAGM   *NextAGM
	LapsedAGM *time.Time
	Reports   []ComplianceReport
}

// GetStrataCompliance returns the latest-dated report of each compliance
// type uploaded to scheme schemeID, rated against today and the next AGM,
// worst first. It returns core.ErrNotFound when the scheme is not orgID's.
func GetStrataCompliance(ctx context.Context, q core.Querier, orgID, schemeID int64, today time.Time) (StrataCompliance, error) {
	var set, lastAGM *time.Time
	err := q.QueryRow(ctx, `
		SELECT s.next_agm_date,
			(SELECT max(m.meeting_date) FROM strata_motions m
			 WHERE m.org_id = s.org_id AND m.scheme_id = s.id AND m.meeting_kind = 'agm')
		FROM strata_schemes s WHERE s.org_id = $1 AND s.id = $2`, orgID, schemeID).Scan(&set, &lastAGM)
	if errors.Is(err, pgx.ErrNoRows) {
		return StrataCompliance{}, core.ErrNotFound
	}
	if err != nil {
		return StrataCompliance{}, err
	}
	out := StrataCompliance{Today: today, Reports: []ComplianceReport{}}
	out.NextAGM, out.LapsedAGM = ResolveNextAGM(set, lastAGM, today)

	types := make([]string, len(ComplianceDocTypes))
	for i, t := range ComplianceDocTypes {
		types[i] = string(t)
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (doc_type) doc_type, id, title, document_date, valid_until
		FROM strata_documents
		WHERE org_id = $1 AND scheme_id = $2 AND doc_type = ANY($3) AND valid_until IS NOT NULL
		ORDER BY doc_type, document_date DESC, created_at DESC, id DESC`, orgID, schemeID, types)
	if err != nil {
		return StrataCompliance{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var r ComplianceReport
		if err := rows.Scan(&r.DocType, &r.DocumentID, &r.Title, &r.DocumentDate, &r.ValidUntil); err != nil {
			return StrataCompliance{}, err
		}
		r.Status = ComplianceStatusOf(r.ValidUntil, out.NextAGM, today)
		out.Reports = append(out.Reports, r)
	}
	if err := rows.Err(); err != nil {
		return StrataCompliance{}, err
	}
	SortCompliance(out.Reports)
	return out, nil
}

// SetNextAGMDate sets (or, with nil, clears) scheme schemeID's next AGM
// date, which must not be before today. It returns core.ErrNotFound when
// the scheme is not orgID's.
func SetNextAGMDate(ctx context.Context, q core.Querier, orgID, schemeID int64, date *time.Time, today time.Time) error {
	if date != nil && date.Before(today) {
		return fmt.Errorf("%w: next_agm_date must not be in the past", core.ErrInvalidInput)
	}
	tag, err := q.Exec(ctx, `UPDATE strata_schemes SET next_agm_date = $3 WHERE org_id = $1 AND id = $2`, orgID, schemeID, date)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return core.ErrNotFound
	}
	return nil
}
