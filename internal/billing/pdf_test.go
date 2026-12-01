package billing

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"shigoto/internal/core"
)

func sampleInvoicePDFInput() PDFInput {
	n := 3
	issued := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	due := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	return PDFInput{
		Invoice: core.Invoice{
			Number: &n, Status: "open", IssueDate: &issued, DueDate: &due,
			Subtotal: 19000, GSTTotal: 1900, Total: 20900, PaymentReference: "INV-ABCD",
			Lines: []core.InvoiceLine{{Description: "Consulting", QuantityMilli: 2000, UnitAmount: 9500, GSTCode: core.GST, GSTAmount: 1900, Amount: 19000}},
		},
		Org: core.OrgSettings{
			Name: "Acme Electrical", ABN: "51 824 753 556", GSTRegistered: true, Address: "1 Main St\nBrisbane QLD 4000",
			Phone: "07 3000 1234", Email: "acc@org.test", BankBSB: "064-000", BankAccount: "12345678", PayID: "acc@org.test",
			Licences: []core.Licence{{Type: "QBCC", Number: "1234567"}},
		},
		Customer:   core.Contact{Name: "Priya Nair", CompanyName: "Nair Holdings", ABN: "12 345 678 901", Email: "priya@example.com"},
		PayOptions: []string{"bank_transfer", "payid"},
	}
}

func assertContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("invoice PDF text missing %q:\n%s", want, text)
		}
	}
}

func assertMissing(t *testing.T, text string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(text, u) {
			t.Errorf("invoice PDF text has %q:\n%s", u, text)
		}
	}
}

func TestInvoicePDFContent(t *testing.T) {
	text := BuildInvoiceModel(sampleInvoicePDFInput()).Text()
	assertContains(t, text,
		"Tax invoice #3", "Acme Electrical", "ABN 51 824 753 556", "1 Main St", "Brisbane QLD 4000", "07 3000 1234", "QBCC 1234567",
		"Bill to", "Priya Nair", "Nair Holdings", "ABN 12 345 678 901", "priya@example.com",
		"Issued 1 Dec 2026", "Due 15 Dec 2026", "Reference INV-ABCD",
		"Consulting | 2 | $95.00 | GST | $190.00",
		"Subtotal $190.00", "GST $19.00", "Total $209.00", "Amount due $209.00",
		"How to pay", "BSB 064-000", "Account 12345678", "PayID acc@org.test", "Use reference INV-ABCD",
	)
}

func TestInvoicePDFNotGSTRegistered(t *testing.T) {
	in := sampleInvoicePDFInput()
	in.Org.GSTRegistered = false
	in.Invoice.GSTTotal, in.Invoice.Total = 0, 19000
	in.Invoice.Lines[0].GSTCode, in.Invoice.Lines[0].GSTAmount = core.NT, 0
	text := BuildInvoiceModel(in).Text()
	assertContains(t, text, "Invoice #3", "Total $190.00")
	assertMissing(t, text, "Tax invoice", "GST $")
}

func TestInvoicePDFDraft(t *testing.T) {
	in := sampleInvoicePDFInput()
	in.Invoice.Number, in.Invoice.Status, in.Invoice.IssueDate, in.Invoice.DueDate = nil, "draft", nil, nil
	text := BuildInvoiceModel(in).Text()
	assertContains(t, text, "Draft invoice")
	assertMissing(t, text, "Issued", "Reference", "Tax invoice #")
	if got := InvoiceLabel(in.Invoice); got != "" {
		t.Errorf("InvoiceLabel(draft) = %q, want empty", got)
	}
}

func TestInvoicePDFPayOptionsFiltered(t *testing.T) {
	in := sampleInvoicePDFInput()
	in.PayOptions = []string{"payid"}
	text := BuildInvoiceModel(in).Text()
	assertContains(t, text, "How to pay", "PayID acc@org.test")
	assertMissing(t, text, "BSB")

	in.PayOptions = nil
	assertMissing(t, BuildInvoiceModel(in).Text(), "How to pay")
}

func TestWriteInvoicePDFUnicode(t *testing.T) {
	in := sampleInvoicePDFInput()
	in.Org.Name = "Café Ōsaka"
	in.Customer.Name = "Zoë Đặng 王小明"
	var buf bytes.Buffer
	if err := WriteInvoicePDF(&buf, in); err != nil || !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatalf("WriteInvoicePDF: %v", err)
	}
	if got := InvoiceLabel(in.Invoice); got != "#3" {
		t.Errorf("InvoiceLabel = %q, want #3", got)
	}
}

func TestInvoicePDFDailyID(t *testing.T) {
	in := sampleInvoicePDFInput()
	in.Invoice.PaymentReference = "INV-20261201-01"
	m := BuildInvoiceModel(in)
	text := m.Text()
	assertContains(t, text, "Tax invoice INV-20261201-01", "Use reference INV-20261201-01")
	assertMissing(t, text, "#3")
	for _, line := range m.Meta {
		if strings.HasPrefix(line, "Reference") {
			t.Errorf("meta has %q; the heading already names the reference", line)
		}
	}
}

func TestPDFName(t *testing.T) {
	in := sampleInvoicePDFInput()
	if got := PDFName(in.Invoice); got != "Invoice-3.pdf" {
		t.Errorf("legacy PDFName = %q, want Invoice-3.pdf", got)
	}
	in.Invoice.PaymentReference = "INV-20261201-01"
	if got := PDFName(in.Invoice); got != "INV-20261201-01.pdf" {
		t.Errorf("daily PDFName = %q, want INV-20261201-01.pdf", got)
	}
	in.Invoice.Number = nil
	if got := PDFName(in.Invoice); got != "Invoice (draft).pdf" {
		t.Errorf("draft PDFName = %q, want Invoice (draft).pdf", got)
	}
}
