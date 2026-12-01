// Package docpdf renders customer documents (quotes, invoices) as A4 PDFs
// in one shared layout: org block and logo, heading, customer and dates,
// line tables, totals and a closing notes section. Callers build a Model;
// tests assert on Model.Text because gopdf's embedded fonts don't leave
// extractable text in the PDF.
package docpdf

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // logo formats for image.DecodeConfig
	_ "image/png"
	"io"
	"strconv"
	"strings"

	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/text/unicode/norm"

	"shigoto/internal/core"
)

// A4 portrait in points.
const (
	pageW   = 595.28
	pageH   = 841.89
	margin  = 40.0
	rowH    = 16.0
	bottomY = pageH - 60
	logoW   = 160.0
	logoH   = 60.0
)

// All tables share x positions: Description, quantity, unit, GST, amount.
var tableX = []struct {
	x, w  float64
	right bool
}{
	{margin, 255, false},
	{margin + 255, 50, true},
	{margin + 305, 80, true},
	{margin + 385, 50, true},
	{margin + 435, 80, true},
}

// Section is one line table. An empty Title draws no section heading.
type Section struct {
	Title  string
	Header []string
	Rows   [][]string
}

// Model is a document's content as text, laid out by Write.
type Model struct {
	OrgLines []string
	Heading  string
	Title    string
	// CustomerHead labels the customer block; empty means "Prepared for".
	CustomerHead string
	Customer     []string
	Meta         []string
	Sections     []Section
	Totals       [][2]string
	TermsHead    string
	Terms        []string
}

// Text is the model's content, one item per line, for tests.
func (m Model) Text() string {
	var b strings.Builder
	write := func(s ...string) {
		for _, x := range s {
			b.WriteString(x)
			b.WriteByte('\n')
		}
	}
	write(m.OrgLines...)
	write(m.Heading, m.Title)
	write(m.customerHead())
	write(m.Customer...)
	write(m.Meta...)
	for _, s := range m.Sections {
		write(s.Title, strings.Join(s.Header, " | "))
		for _, r := range s.Rows {
			write(strings.Join(r, " | "))
		}
	}
	for _, t := range m.Totals {
		write(t[0] + " " + t[1])
	}
	if m.TermsHead != "" {
		write(m.TermsHead)
		write(m.Terms...)
	}
	return b.String()
}

func (m Model) customerHead() string {
	if m.CustomerHead == "" {
		return "Prepared for"
	}
	return m.CustomerHead
}

// Money formats cents as $1,234.56.
func Money(c core.Cents) string {
	v := int64(c)
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	whole := strconv.FormatInt(v/100, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return fmt.Sprintf("%s$%s.%02d", sign, whole, v%100)
}

// Quantity formats thousandths without trailing zeros: 2500 -> 2.5.
func Quantity(milli int64) string {
	s := strconv.FormatFloat(float64(milli)/1000, 'f', 3, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

// GSTLabel is a line's GST column text.
func GSTLabel(c core.GSTCode) string {
	switch c {
	case core.GST:
		return "GST"
	case core.FRE:
		return "Free"
	default:
		return "N-T"
	}
}

// NonEmptyLines splits s on newlines, trimming and dropping blank lines.
func NonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// BaseLetter replaces a glyph the embedded Go fonts lack with its
// unaccented base letter (ặ -> a), so names stay readable; anything with no
// base letter falls back to gopdf's default substitute.
func BaseLetter(r rune) rune {
	if d := []rune(norm.NFD.String(string(r))); len(d) > 0 && d[0] != r {
		return d[0]
	}
	return gopdf.DefaultOnGlyphNotFoundSubstitute(r)
}

// Write renders m as an A4 PDF to w, with logo (PNG or JPEG, nil for none)
// top right and footer on every page.
func Write(w io.Writer, m Model, logo []byte, footer string) error {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	opt := gopdf.TtfOption{OnGlyphNotFoundSubstitute: BaseLetter}
	if err := pdf.AddTTFFontDataWithOption("go", goregular.TTF, opt); err != nil {
		return err
	}
	if err := pdf.AddTTFFontDataWithOption("go-bold", gobold.TTF, opt); err != nil {
		return err
	}
	r := &renderer{pdf: pdf, footer: footer}
	r.render(m, logo)
	if r.err != nil {
		return r.err
	}
	return pdf.Write(w)
}

type renderer struct {
	pdf    *gopdf.GoPdf
	footer string
	page   int
	err    error
}

func (r *renderer) render(m Model, logo []byte) {
	r.newPage()
	top := r.pdf.GetY()

	// Org block on the left, logo on the right.
	if len(logo) > 0 {
		r.logo(logo, pageW-margin-logoW, top)
	}
	for i, l := range m.OrgLines {
		if i == 0 {
			r.font("go-bold", 14)
			r.fit(margin, 300, l, false)
			r.nl(20)
			continue
		}
		r.font("go", 9)
		r.fit(margin, 300, l, false)
		r.nl(12)
	}
	r.pdf.SetY(max(r.pdf.GetY(), top+logoH) + 14)

	r.font("go-bold", 16)
	r.fit(margin, pageW-2*margin, m.Heading, false)
	r.nl(20)
	if m.Title != "" {
		r.font("go", 11)
		for _, l := range r.wrap(m.Title, pageW-2*margin) {
			r.text(margin, l)
			r.nl(14)
		}
	}
	r.nl(8)

	// Customer on the left, dates on the right.
	y := r.pdf.GetY()
	r.font("go-bold", 9)
	r.text(margin, m.customerHead())
	r.nl(13)
	for _, l := range m.Customer {
		r.font("go", 9)
		r.fit(margin, 280, l, false)
		r.nl(12)
	}
	end := r.pdf.GetY()
	r.pdf.SetY(y)
	for _, l := range m.Meta {
		r.font("go", 9)
		r.fit(pageW-margin-200, 200, l, true)
		r.nl(12)
	}
	r.pdf.SetY(max(end, r.pdf.GetY()) + 14)

	for _, s := range m.Sections {
		r.ensure(3 * rowH)
		if s.Title != "" {
			r.font("go-bold", 11)
			r.text(margin, s.Title)
			r.nl(16)
		}
		r.tableHeader(s.Header)
		r.font("go", 9)
		for _, row := range s.Rows {
			// The description wraps (a stored PDF can't be corrected, so
			// nothing is cut off); the other cells sit on its first line.
			// A row that fits a page starts on one; a taller description
			// continues line by line onto the next pages under a repeated
			// header.
			desc := r.wrap(row[0], tableX[0].w)
			height := float64(len(desc)) * rowH
			fitsHere := r.pdf.GetY()+height <= bottomY
			fitsFreshPage := margin+rowH+height <= bottomY
			if !fitsHere && (fitsFreshPage || r.pdf.GetY()+rowH > bottomY) {
				r.newPage()
				r.tableHeader(s.Header)
				r.font("go", 9)
			}
			for i, c := range tableX[1:] {
				r.fit(c.x, c.w, row[i+1], c.right)
			}
			for _, l := range desc {
				if r.pdf.GetY()+rowH > bottomY {
					r.newPage()
					r.tableHeader(s.Header)
					r.font("go", 9)
				}
				r.fit(tableX[0].x, tableX[0].w, l, false)
				r.nl(rowH)
			}
		}
		r.nl(10)
	}

	r.ensure(float64(len(m.Totals)+1) * rowH)
	r.rule()
	r.nl(4)
	for i, t := range m.Totals {
		family := "go"
		if i == len(m.Totals)-1 {
			family = "go-bold"
		}
		r.font(family, 10)
		r.fit(margin+305, 130, t[0], true)
		r.fit(margin+435, 80, t[1], true)
		r.nl(rowH)
	}

	if m.TermsHead != "" {
		r.nl(10)
		r.ensure(2 * rowH)
		r.font("go-bold", 10)
		r.text(margin, m.TermsHead)
		r.nl(14)
		r.font("go", 9)
		for _, para := range m.Terms {
			for _, l := range r.wrap(para, pageW-2*margin) {
				r.ensure(12)
				r.text(margin, l)
				r.nl(12)
			}
		}
	}
}

// logo draws img scaled to fit logoW x logoH, keeping its aspect ratio. An
// unreadable logo is skipped rather than failing the document.
func (r *renderer) logo(img []byte, x, y float64) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return
	}
	scale := min(logoW/float64(cfg.Width), logoH/float64(cfg.Height))
	w, h := float64(cfg.Width)*scale, float64(cfg.Height)*scale
	holder, err := gopdf.ImageHolderByBytes(img)
	if err != nil {
		return
	}
	if err := r.pdf.ImageByHolder(holder, x+logoW-w, y, &gopdf.Rect{W: w, H: h}); err != nil {
		return
	}
}

func (r *renderer) ensure(h float64) {
	if r.pdf.GetY()+h > bottomY {
		r.newPage()
	}
}

func (r *renderer) newPage() {
	r.pdf.AddPage()
	r.page++
	r.font("go", 8)
	r.pdf.SetY(pageH - 30)
	r.text(margin, r.footer)
	r.fit(pageW-margin-100, 100, fmt.Sprintf("Page %d", r.page), true)
	r.pdf.SetY(margin)
}

func (r *renderer) tableHeader(titles []string) {
	r.font("go-bold", 9)
	for i, c := range tableX {
		r.fit(c.x, c.w, titles[i], c.right)
	}
	r.nl(rowH - 4)
	r.rule()
	r.nl(4)
}

func (r *renderer) rule() {
	y := r.pdf.GetY()
	r.pdf.SetLineWidth(0.5)
	r.pdf.SetStrokeColor(160, 160, 160)
	r.pdf.Line(margin, y, pageW-margin, y)
}

func (r *renderer) font(family string, size float64) {
	if r.err == nil {
		r.err = r.pdf.SetFont(family, "", size)
	}
}

func (r *renderer) nl(h float64) { r.pdf.SetY(r.pdf.GetY() + h) }

func (r *renderer) text(x float64, s string) {
	if r.err != nil {
		return
	}
	r.pdf.SetX(x)
	r.err = r.pdf.Cell(nil, s)
}

// fit writes s in a box of width w at x, truncating with "…" so it never
// overflows into the next column.
func (r *renderer) fit(x, w float64, s string, right bool) {
	if r.err != nil {
		return
	}
	s = r.truncate(s, w)
	align := gopdf.Left | gopdf.Top
	if right {
		align = gopdf.Right | gopdf.Top
	}
	r.pdf.SetX(x)
	y := r.pdf.GetY()
	r.err = r.pdf.CellWithOption(&gopdf.Rect{W: w, H: rowH}, s, gopdf.CellOption{Align: align})
	r.pdf.SetY(y)
}

func (r *renderer) truncate(s string, w float64) string {
	width, err := r.pdf.MeasureTextWidth(s)
	if err != nil || width <= w {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + "…"
		if width, err := r.pdf.MeasureTextWidth(candidate); err == nil && width <= w {
			return candidate
		}
	}
	return ""
}

// wrap splits s into lines no wider than w at word boundaries.
func (r *renderer) wrap(s string, w float64) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	line := words[0]
	for _, word := range words[1:] {
		candidate := line + " " + word
		if width, err := r.pdf.MeasureTextWidth(candidate); err == nil && width <= w {
			line = candidate
			continue
		}
		lines = append(lines, line)
		line = word
	}
	return append(lines, r.truncate(line, w))
}
