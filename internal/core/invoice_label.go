package core

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// dailyReferencePattern is the only definition of the daily invoice ID
// shape, INV-YYYYMMDD-NN (NN widens past 99).
var dailyReferencePattern = regexp.MustCompile(`^INV-[0-9]{8}-[0-9]{2,}$`)

// DailyReference is the readable ID of the n-th invoice an org issued on
// day: "INV-" + YYYYMMDD + "-" + n zero-padded to two digits.
func DailyReference(day time.Time, n int) string {
	return fmt.Sprintf("INV-%s-%02d", day.Format("20060102"), n)
}

// IsDailyReference reports whether ref has the daily ID shape. Invoices
// issued before daily IDs keep a random reference and fail this.
func IsDailyReference(ref string) bool {
	return dailyReferencePattern.MatchString(ref)
}

// InvoiceLabel is what an invoice is called wherever it is shown: its
// daily ID, "#<number>" for an invoice issued before daily IDs, or "" for
// a draft (no number yet).
func InvoiceLabel(number *int, ref string) string {
	switch {
	case number == nil:
		return ""
	case IsDailyReference(ref):
		return ref
	default:
		return "#" + strconv.Itoa(*number)
	}
}
