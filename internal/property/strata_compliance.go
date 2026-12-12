package property

import (
	"slices"
	"time"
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
