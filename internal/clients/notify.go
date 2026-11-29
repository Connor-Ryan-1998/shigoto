package clients

import (
	"context"
	"fmt"
	"strings"

	"shigoto/internal/mail"
)

// NotifySent emails the client's portal login that document docID needs
// their signature. A nil mailer (email disabled) sends nothing.
func NotifySent(ctx context.Context, m *mail.Mailer, baseURL, orgSlug string, org mail.Org, to, title string, docID int64) error {
	if m == nil {
		return nil
	}
	link := fmt.Sprintf("%s/portal/%s/documents/%d", strings.TrimRight(baseURL, "/"), orgSlug, docID)
	msg, err := mail.Content{
		Preheader: org.Name + " has sent you " + title + " to review and sign.",
		Heading:   "A document is ready for you to sign",
		Greeting:  "Hello,",
		Paragraphs: []string{
			org.Name + " has sent you " + title + " to review and sign.",
			"Open the document and read it, then type your full name to sign. The signed copy stays in your portal.",
		},
		Button: &mail.Button{Label: "Review and sign", URL: link},
		After:  []string{"Questions about this document? Contact " + org.Name + " using the details below."},
		Org:    org,
	}.Message(to, org.Name+": "+title+" is ready to sign")
	if err != nil {
		return err
	}
	return m.Send(ctx, msg)
}

// NotifySigned emails staff (to) that clientName signed title. A nil
// mailer (email disabled) or no recipients sends nothing.
func NotifySigned(ctx context.Context, m *mail.Mailer, to []string, baseURL, orgSlug string, org mail.Org, clientName, title string, contactID int64) error {
	if m == nil {
		return nil
	}
	link := fmt.Sprintf("%s/%s/contacts/%d", strings.TrimRight(baseURL, "/"), orgSlug, contactID)
	c := mail.Content{
		Preheader: clientName + " signed " + title + ".",
		Heading:   title + " has been signed",
		Paragraphs: []string{
			clientName + " signed " + title + ".",
			"The signed document and its signing certificate are on the client's page.",
		},
		Button: &mail.Button{Label: "View client", URL: link},
		Org:    org,
	}
	var first error
	for _, addr := range to {
		msg, err := c.Message(addr, clientName+" signed "+title)
		if err == nil {
			err = m.Send(ctx, msg)
		}
		if err != nil && first == nil {
			first = err
		}
	}
	return first
}
