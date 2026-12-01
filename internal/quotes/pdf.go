package quotes

import (
	"io"
	"strings"

	"shigoto/internal/core"
	"shigoto/internal/docpdf"
)

// PDFInput is everything a quote PDF shows. Attachments are deliberately
// absent: they are internal records, never sent to the customer.
type PDFInput struct {
	Quote       Quote
	Org         core.OrgSettings
	Logo        []byte // PNG or JPEG; nil for none
	Customer    core.Contact
	ProjectName string
}

func buildPDFModel(in PDFInput) docpdf.Model {
	q, o := in.Quote, in.Org
	m := docpdf.Model{Heading: "Quote " + q.Label(), Title: q.Title}

	m.OrgLines = append(m.OrgLines, o.Name)
	if o.ABN != "" {
		m.OrgLines = append(m.OrgLines, "ABN "+o.ABN)
	}
	m.OrgLines = append(m.OrgLines, docpdf.NonEmptyLines(o.Address)...)
	for _, s := range []string{o.Phone, o.Email} {
		if s != "" {
			m.OrgLines = append(m.OrgLines, s)
		}
	}
	for _, l := range o.Licences {
		m.OrgLines = append(m.OrgLines, l.Type+" "+l.Number)
	}

	for _, s := range []string{in.Customer.Name, in.Customer.CompanyName, in.Customer.Email, in.Customer.Phone} {
		if s != "" {
			m.Customer = append(m.Customer, s)
		}
	}
	m.Meta = []string{"Issued " + q.IssueDate.Format("2 Jan 2006"), "Valid until " + q.ValidUntil.Format("2 Jan 2006")}
	if in.ProjectName != "" {
		m.Meta = append(m.Meta, "Project "+in.ProjectName)
	}

	labour := docpdf.Section{Title: "Labour", Header: []string{"Description", "Hours", "Rate", "GST", "Amount"}}
	materials := docpdf.Section{Title: "Materials", Header: []string{"Description", "Qty", "Unit price", "GST", "Amount"}}
	for _, l := range q.Lines {
		row := []string{l.Description, docpdf.Quantity(l.QuantityMilli), docpdf.Money(l.UnitAmount), docpdf.GSTLabel(l.GSTCode), docpdf.Money(l.Amount)}
		if l.Kind == KindLabour {
			labour.Rows = append(labour.Rows, row)
		} else {
			materials.Rows = append(materials.Rows, row)
		}
	}
	for _, s := range []docpdf.Section{labour, materials} {
		if len(s.Rows) > 0 {
			m.Sections = append(m.Sections, s)
		}
	}

	m.Totals = [][2]string{{"Subtotal", docpdf.Money(q.Subtotal)}}
	if q.GSTTotal != 0 {
		m.Totals = append(m.Totals, [2]string{"GST", docpdf.Money(q.GSTTotal)})
	}
	m.Totals = append(m.Totals, [2]string{"Total", docpdf.Money(q.Total)})
	if terms := strings.TrimSpace(q.Terms); terms != "" {
		m.TermsHead = "Terms"
		m.Terms = strings.Split(terms, "\n")
	}
	return m
}

// WriteQuotePDF renders in as an A4 PDF to w.
func WriteQuotePDF(w io.Writer, in PDFInput) error {
	return docpdf.Write(w, buildPDFModel(in), in.Logo, "Quote "+in.Quote.Label())
}
