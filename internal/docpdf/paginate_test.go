package docpdf_test

import (
	"bytes"
	"strings"
	"testing"

	"shigoto/internal/docpdf"
	"shigoto/internal/property"
)

// TestWriteSplitsDescriptionTallerThanAPage: a stored PDF can't be
// corrected, so a description taller than one page must continue onto the
// following pages rather than run off the bottom of one.
func TestWriteSplitsDescriptionTallerThanAPage(t *testing.T) {
	desc := strings.Repeat("including removal of the existing fittings and making good ", 400)
	m := docpdf.Model{
		OrgLines: []string{"Acme"}, Heading: "Invoice #1",
		Sections: []docpdf.Section{{Header: []string{"Description", "Qty", "Unit price", "GST", "Amount"},
			Rows: [][]string{{desc, "1", "$1.00", "N-T", "$1.00"}}}},
		Totals: [][2]string{{"Total", "$1.00"}},
	}
	var buf bytes.Buffer
	if err := docpdf.Write(&buf, m, nil, "Invoice #1"); err != nil {
		t.Fatal(err)
	}
	// ~24,000 characters at ~55 per 255pt line is ~440 lines; at most ~46
	// lines fit a page, so all of it needs at least 9 pages.
	pages, err := property.PDFPageCount(buf.Bytes())
	if err != nil || pages < 9 {
		t.Fatalf("pages = %d, %v; want at least 9 so no description line is lost", pages, err)
	}
}
