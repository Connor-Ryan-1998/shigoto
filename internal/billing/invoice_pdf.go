package billing

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"

	"shigoto/internal/core"
)

// pdfPolicy stores invoice PDFs.
var pdfPolicy = core.UploadPolicy{MaxBytes: 20 << 20, Allowed: map[string]bool{"application/pdf": true}}

// errNoStore means the service has no file store, so a PDF can't be stored.
var errNoStore = errors.New("billing: no file store configured")

// RenderPDF builds inv's PDF from the current org profile, logo, contact
// and pay options. inv must carry its lines.
func (s *Service) RenderPDF(ctx context.Context, q core.Querier, inv core.Invoice) ([]byte, error) {
	settings, err := core.GetSettings(ctx, q, inv.OrgID)
	if err != nil {
		return nil, err
	}
	customer, err := core.GetContact(ctx, q, inv.OrgID, inv.ContactID)
	if err != nil {
		return nil, err
	}
	opts, err := s.PayOptions(ctx, q, inv.OrgID)
	if err != nil {
		return nil, err
	}
	in := PDFInput{Invoice: inv, Org: settings, Customer: customer, PayOptions: InvoicePayOptions(inv, opts)}
	if settings.LogoFileID != nil && s.Store != nil {
		if in.Logo, err = s.readFile(ctx, q, inv.OrgID, *settings.LogoFileID); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := WriteInvoicePDF(&buf, in); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Service) readFile(ctx context.Context, q core.Querier, orgID, fileID int64) ([]byte, error) {
	f, err := core.GetFile(ctx, q, orgID, fileID)
	if err != nil {
		return nil, err
	}
	blob, err := core.OpenFile(ctx, s.Store, f)
	if err != nil {
		return nil, err
	}
	defer blob.Close()
	return io.ReadAll(blob)
}

// PDFName is the download name of inv's PDF: "<daily ID>.pdf", or
// "Invoice-<number>.pdf" for an invoice issued before daily IDs.
func PDFName(inv core.Invoice) string {
	label := InvoiceLabel(inv)
	switch {
	case label == "":
		return "Invoice (draft).pdf"
	case strings.HasPrefix(label, "#"):
		return "Invoice-" + label[1:] + ".pdf"
	default:
		return label + ".pdf"
	}
}

// storePDF renders invoiceID's PDF, stores it and records it on the
// invoice inside tx. The blob is committed before tx commits, as for quote
// PDFs: a storage failure rolls the caller's transaction back, and a failed
// commit afterwards only leaves an unreferenced blob.
func (s *Service) storePDF(ctx context.Context, tx pgx.Tx, orgID, invoiceID int64) (core.Invoice, error) {
	if s.Store == nil {
		return core.Invoice{}, errNoStore
	}
	inv, err := core.GetInvoice(ctx, tx, orgID, invoiceID)
	if err != nil {
		return core.Invoice{}, err
	}
	pdf, err := s.RenderPDF(ctx, tx, inv)
	if err != nil {
		return core.Invoice{}, err
	}
	staged, err := core.StageFile(ctx, s.Store, orgID, PDFName(inv), bytes.NewReader(pdf), pdfPolicy)
	if err != nil {
		return core.Invoice{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = staged.Abort()
		}
	}()
	f, err := staged.Save(ctx, tx)
	if err != nil {
		return core.Invoice{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoices SET pdf_file_id = $3 WHERE org_id = $1 AND id = $2`, orgID, invoiceID, f.ID); err != nil {
		return core.Invoice{}, err
	}
	if err := staged.Commit(ctx); err != nil {
		return core.Invoice{}, err
	}
	committed = true
	inv.PDFFileID = &f.ID
	return inv, nil
}

// PDF returns invoiceID's PDF, its download name and the stored file it
// came from: the copy stored at issue; for a draft, one rendered now and
// never stored (nil file); for an invoice issued before PDFs were stored,
// one rendered and stored now, under a row lock so concurrent first opens
// store a single file.
func (s *Service) PDF(ctx context.Context, orgID, invoiceID int64) ([]byte, string, *int64, error) {
	inv, err := core.GetInvoice(ctx, s.Pool, orgID, invoiceID)
	if err != nil {
		return nil, "", nil, err
	}
	if inv.Status == "draft" {
		pdf, err := s.RenderPDF(ctx, s.Pool, inv)
		return pdf, PDFName(inv), nil, err
	}
	if s.Store == nil {
		return nil, "", nil, errNoStore
	}
	if inv.PDFFileID == nil {
		err := RunInTx(ctx, s.Pool, func(tx pgx.Tx) error {
			var fileID *int64
			if err := tx.QueryRow(ctx, `SELECT pdf_file_id FROM invoices WHERE org_id = $1 AND id = $2 FOR UPDATE`,
				orgID, invoiceID).Scan(&fileID); err != nil {
				return err
			}
			if fileID != nil {
				inv.PDFFileID = fileID
				return nil
			}
			stored, err := s.storePDF(ctx, tx, orgID, invoiceID)
			inv.PDFFileID = stored.PDFFileID
			return err
		})
		if err != nil {
			return nil, "", nil, err
		}
	}
	pdf, err := s.readFile(ctx, s.Pool, orgID, *inv.PDFFileID)
	return pdf, PDFName(inv), inv.PDFFileID, err
}
