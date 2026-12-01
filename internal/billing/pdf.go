package billing

import (
	"io"

	"shigoto/internal/core"
	"shigoto/internal/docpdf"
)

// PDFInput is everything an invoice PDF shows. PayOptions are the options
// offered on this invoice (InvoicePayOptions), so How to pay never lists
// a method the client can't use.
type PDFInput struct {
	Invoice    core.Invoice
	Org        core.OrgSettings
	Logo       []byte // PNG or JPEG; nil for none
	Customer   core.Contact
	PayOptions []string
}

// InvoiceLabel is inv's displayed name: its daily ID, "#<number>" for an
// invoice issued before daily IDs, or "" for a draft (core.InvoiceLabel).
func InvoiceLabel(inv core.Invoice) string {
	return core.InvoiceLabel(inv.Number, inv.PaymentReference)
}

// invoiceHeading is the PDF heading. Only a GST-registered business issues
// a tax invoice (ATO), so other orgs get a plain "Invoice".
func invoiceHeading(inv core.Invoice, org core.OrgSettings) string {
	label := InvoiceLabel(inv)
	switch {
	case label == "":
		return "Draft invoice"
	case org.GSTRegistered:
		return "Tax invoice " + label
	default:
		return "Invoice " + label
	}
}

// BuildInvoiceModel lays out in for docpdf. The amount due is the total at
// the time the PDF is made: a stored PDF never shows later payments.
func BuildInvoiceModel(in PDFInput) docpdf.Model {
	inv, o := in.Invoice, in.Org
	m := docpdf.Model{Heading: invoiceHeading(inv, o), CustomerHead: "Bill to"}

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

	c := in.Customer
	abn := ""
	if c.ABN != "" {
		abn = "ABN " + c.ABN
	}
	for _, s := range []string{c.Name, c.CompanyName, abn, c.Email} {
		if s != "" {
			m.Customer = append(m.Customer, s)
		}
	}

	if inv.IssueDate != nil {
		m.Meta = append(m.Meta, "Issued "+inv.IssueDate.Format("2 Jan 2006"))
	}
	if inv.DueDate != nil {
		m.Meta = append(m.Meta, "Due "+inv.DueDate.Format("2 Jan 2006"))
	}
	// A daily ID is already the heading; only an older invoice's random
	// reference needs its own line.
	if inv.Number != nil && inv.PaymentReference != "" && inv.PaymentReference != InvoiceLabel(inv) {
		m.Meta = append(m.Meta, "Reference "+inv.PaymentReference)
	}

	lines := docpdf.Section{Header: []string{"Description", "Qty", "Unit price", "GST", "Amount"}}
	for _, l := range inv.Lines {
		lines.Rows = append(lines.Rows, []string{l.Description, docpdf.Quantity(l.QuantityMilli), docpdf.Money(l.UnitAmount), docpdf.GSTLabel(l.GSTCode), docpdf.Money(l.Amount)})
	}
	m.Sections = []docpdf.Section{lines}

	m.Totals = [][2]string{{"Subtotal", docpdf.Money(inv.Subtotal)}}
	if inv.GSTTotal != 0 {
		m.Totals = append(m.Totals, [2]string{"GST", docpdf.Money(inv.GSTTotal)})
	}
	m.Totals = append(m.Totals, [2]string{"Total", docpdf.Money(inv.Total)}, [2]string{"Amount due", docpdf.Money(inv.Total)})

	var pay []string
	for _, opt := range in.PayOptions {
		switch opt {
		case "bank_transfer":
			if o.BankBSB != "" || o.BankAccount != "" {
				pay = append(pay, "Bank transfer: BSB "+o.BankBSB+" · Account "+o.BankAccount+" · "+o.Name)
			}
		case "payid":
			if o.PayID != "" {
				pay = append(pay, "PayID "+o.PayID)
			}
		}
	}
	if len(pay) > 0 {
		if inv.Number != nil && inv.PaymentReference != "" {
			pay = append(pay, "Use reference "+inv.PaymentReference+" so we can match your payment.")
		}
		m.TermsHead, m.Terms = "How to pay", pay
	}
	return m
}

// WriteInvoicePDF renders in as an A4 PDF to w.
func WriteInvoicePDF(w io.Writer, in PDFInput) error {
	m := BuildInvoiceModel(in)
	return docpdf.Write(w, m, in.Logo, m.Heading)
}
