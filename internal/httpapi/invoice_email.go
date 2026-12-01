package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"shigoto/internal/auth"
	"shigoto/internal/billing"
	"shigoto/internal/clients"
	"shigoto/internal/core"
	"shigoto/internal/docpdf"
	"shigoto/internal/mail"
	"shigoto/internal/module"
	"shigoto/internal/outbound"
)

// errNotEmailable refuses to email a draft or void invoice.
var errNotEmailable error = &core.PublicError{Err: core.ErrInvalidState, Msg: "only issued invoices can be emailed"}

// invoiceEmailDefaultsResponse is GET .../invoices/{id}/email's response: what the
// Send email dialog starts with, and the last send.
type invoiceEmailDefaultsResponse struct {
	To          string         `json:"to"`
	Subject     string         `json:"subject"`
	Message     string         `json:"message"`
	Attachment  string         `json:"attachment"`
	LastEmailed *outbound.Sent `json:"last_emailed"`
}

type invoiceEmailRequest struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

// writeStaffInvoiceDetail writes inv's staff detail view, including when it
// was last emailed.
func writeStaffInvoiceDetail(w http.ResponseWriter, r *http.Request, d Deps, inv core.Invoice) {
	resp, err := d.Billing.InvoiceDetailJSON(r.Context(), d.Pool, inv)
	if err == nil {
		resp.LastEmailed, err = outbound.LastSent(r.Context(), d.Pool, inv.OrgID, "invoice", inv.ID)
	}
	if err != nil {
		slog.Error("building invoice response failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// staffInvoice loads the {id} invoice in the caller's org.
func staffInvoice(r *http.Request, d Deps) (core.Invoice, error) {
	id, ok := pathID(r)
	if !ok {
		return core.Invoice{}, core.ErrNotFound
	}
	return core.GetInvoice(r.Context(), d.Pool, auth.From(r.Context()).OrgID, id)
}

func emailable(inv core.Invoice) bool {
	return inv.Status != "draft" && inv.Status != "void"
}

// invoicePDF handles GET .../invoices/{id}/pdf: the PDF stored at issue,
// or a draft rendered now.
func invoicePDF(w http.ResponseWriter, r *http.Request, d Deps) {
	inv, err := staffInvoice(r, d)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	WriteInvoicePDF(w, r, d.Billing, inv)
}

// WriteInvoicePDF writes inv's PDF as a download.
func WriteInvoicePDF(w http.ResponseWriter, r *http.Request, bill *billing.Service, inv core.Invoice) {
	pdf, name, _, err := bill.PDF(r.Context(), inv.OrgID, inv.ID)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	module.WritePDF(w, name, pdf)
}

// invoiceEmailDefaults handles GET .../invoices/{id}/email.
func invoiceEmailDefaults(w http.ResponseWriter, r *http.Request, d Deps) {
	inv, err := staffInvoice(r, d)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	ctx := r.Context()
	settings, err := core.GetSettings(ctx, d.Pool, inv.OrgID)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	contact, err := core.GetContact(ctx, d.Pool, inv.OrgID, inv.ContactID)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	last, err := outbound.LastSent(ctx, d.Pool, inv.OrgID, "invoice", inv.ID)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	label, total := billing.InvoiceLabel(inv), docpdf.Money(inv.Total)
	due := ""
	if inv.DueDate != nil {
		due = ", due " + inv.DueDate.Format("2 January 2006")
	}
	writeJSON(w, http.StatusOK, invoiceEmailDefaultsResponse{
		To:          contact.Email,
		Subject:     fmt.Sprintf("%s: invoice %s for %s", settings.Name, label, total),
		Message:     fmt.Sprintf("Hi %s,\n\nPlease find attached invoice %s for %s%s.\n\nThanks for your business.", contact.Name, label, total, due),
		Attachment:  billing.PDFName(inv),
		LastEmailed: last,
	})
}

// emailInvoice handles POST .../invoices/{id}/email: it sends the stored
// PDF to the given address with the staff-edited subject and message, and
// records the send.
func emailInvoice(w http.ResponseWriter, r *http.Request, d Deps) {
	var body invoiceEmailRequest
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	inv, err := staffInvoice(r, d)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	if !emailable(inv) {
		writeCoreError(w, errNotEmailable)
		return
	}
	if err := outbound.Validate(body.To, body.Subject, body.Message); err != nil {
		writeCoreError(w, err)
		return
	}
	if d.Mailer == nil {
		writeCoreError(w, outbound.ErrNotConfigured)
		return
	}
	ctx := r.Context()
	p := auth.From(ctx)
	pdf, name, fileID, err := d.Billing.PDF(ctx, inv.OrgID, inv.ID)
	if err != nil {
		writeCoreError(w, err)
		return
	}
	req := outbound.Request{
		OrgID: inv.OrgID, SubjectType: "invoice", SubjectID: inv.ID, SentBy: p.UserID,
		To: body.To, Subject: body.Subject, Message: body.Message, FileID: fileID,
		Attachments: []mail.Attachment{{Name: name, MIME: "application/pdf", Data: pdf}},
	}
	if _, hasLogin, err := clients.PortalLoginEmail(ctx, d.Pool, inv.OrgID, inv.ContactID); err != nil {
		writeCoreError(w, err)
		return
	} else if hasLogin {
		req.Button = &mail.Button{Label: "View invoice in portal",
			URL: fmt.Sprintf("%s/portal/%s/invoices/%d", strings.TrimRight(d.Cfg.BaseURL, "/"), r.PathValue("org"), inv.ID)}
	}
	if inv.ProviderURL != "" {
		req.After = []string{"You can also pay by card online: " + inv.ProviderURL}
	}
	if err := outbound.Send(ctx, d.Pool, d.Mailer, req); err != nil {
		if errors.Is(err, outbound.ErrSendFailed) {
			slog.Error("emailing invoice failed", "invoice_id", inv.ID, "error", err)
			writeError(w, http.StatusBadGateway, "email could not be sent")
			return
		}
		writeCoreError(w, err)
		return
	}
	// The email has gone. A failed re-read now must not look like a failed
	// send, so it answers 200 with just the id and the page refreshes.
	resp, err := staffInvoiceDetail(r, d, inv.OrgID, inv.ID)
	if err != nil {
		slog.Error("reloading an emailed invoice failed", "invoice_id", inv.ID, "error", err)
		writeJSON(w, http.StatusOK, map[string]int64{"id": inv.ID})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// staffInvoiceDetail is invoiceID's staff detail view, including when it
// was last emailed.
func staffInvoiceDetail(r *http.Request, d Deps, orgID, invoiceID int64) (billing.InvoiceDetailResponse, error) {
	inv, err := core.GetInvoice(r.Context(), d.Pool, orgID, invoiceID)
	if err != nil {
		return billing.InvoiceDetailResponse{}, err
	}
	resp, err := d.Billing.InvoiceDetailJSON(r.Context(), d.Pool, inv)
	if err != nil {
		return billing.InvoiceDetailResponse{}, err
	}
	resp.LastEmailed, err = outbound.LastSent(r.Context(), d.Pool, orgID, "invoice", inv.ID)
	return resp, err
}
