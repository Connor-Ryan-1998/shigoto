package mail

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	texttemplate "text/template"
)

// Org is the business an email is sent on behalf of, shown in the header
// and footer. The zero value renders a neutral "Sent by Shigoto." footer.
type Org struct {
	Name, Address, Phone, Email string
}

// Button is the single call to action in an email.
type Button struct {
	Label, URL string
}

// Content is the structured body of an email. Render places it in the
// shared layout, escaping every field in the HTML part.
type Content struct {
	Preheader  string // hidden inbox preview line
	Heading    string
	Greeting   string // optional, e.g. "Hello,"
	Paragraphs []string
	Button     *Button  // optional
	After      []string // small notes under the button
	Org        Org
}

//go:embed templates/*
var templateFS embed.FS

var (
	htmlLayout = htmltemplate.Must(htmltemplate.ParseFS(templateFS, "templates/layout.html"))
	textLayout = texttemplate.Must(texttemplate.ParseFS(templateFS, "templates/layout.txt"))
)

// Render returns the plain-text and HTML parts of c in the shared layout.
func Render(c Content) (text, html string, err error) {
	var tb, hb bytes.Buffer
	if err := textLayout.Execute(&tb, c); err != nil {
		return "", "", fmt.Errorf("mail: rendering text: %w", err)
	}
	if err := htmlLayout.Execute(&hb, c); err != nil {
		return "", "", fmt.Errorf("mail: rendering html: %w", err)
	}
	return tb.String(), hb.String(), nil
}

// Message renders c and returns it as a Message to to with subject.
func (c Content) Message(to, subject string) (Message, error) {
	text, html, err := Render(c)
	if err != nil {
		return Message{}, err
	}
	return Message{To: to, Subject: subject, Text: text, HTML: html}, nil
}
