package mail

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	netmail "net/mail"
	"strings"
	"testing"
)

func parseRaw(t *testing.T, raw []byte) *netmail.Message {
	t.Helper()
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("ReadMessage: %v\n%s", err, raw)
	}
	return m
}

func TestBuildMessageWithAttachment(t *testing.T) {
	raw, err := buildMessage("a@shigoto.test", Message{
		To: "b@x.test", Subject: "Café: invoice #3", Text: "hi", HTML: "<p>hi</p>",
		ReplyTo:     "acc@org.test",
		Attachments: []Attachment{{Name: "Invoice-3 Zoë.pdf", MIME: "application/pdf", Data: []byte("%PDF-1.4 x")}},
	})
	if err != nil {
		t.Fatalf("buildMessage: %v", err)
	}
	m := parseRaw(t, raw)
	if got := m.Header.Get("Reply-To"); got != "acc@org.test" {
		t.Errorf("Reply-To = %q, want acc@org.test", got)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if err != nil || subject != "Café: invoice #3" {
		t.Errorf("Subject = %q (%v), want Café: invoice #3", subject, err)
	}
	mt, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/mixed" {
		t.Fatalf("Content-Type = %q (%v), want multipart/mixed", mt, err)
	}
	mr := multipart.NewReader(m.Body, params["boundary"])

	body, err := mr.NextPart()
	if err != nil {
		t.Fatalf("first part: %v", err)
	}
	bt, bparams, _ := mime.ParseMediaType(body.Header.Get("Content-Type"))
	if bt != "multipart/alternative" {
		t.Fatalf("first part type = %q, want multipart/alternative", bt)
	}
	alt := multipart.NewReader(body, bparams["boundary"])
	for _, want := range []string{"text/plain", "text/html"} {
		p, err := alt.NextPart()
		if err != nil {
			t.Fatalf("alternative part %s: %v", want, err)
		}
		if got, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type")); got != want {
			t.Errorf("alternative part = %q, want %q", got, want)
		}
	}

	att, err := mr.NextPart()
	if err != nil {
		t.Fatalf("attachment part: %v", err)
	}
	if got := att.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/pdf") {
		t.Errorf("attachment Content-Type = %q", got)
	}
	if got := att.Header.Get("Content-Transfer-Encoding"); got != "base64" {
		t.Errorf("attachment encoding = %q, want base64", got)
	}
	disp, dparams, err := mime.ParseMediaType(att.Header.Get("Content-Disposition"))
	if err != nil || disp != "attachment" || dparams["filename"] != "Invoice-3 Zoë.pdf" {
		t.Errorf("Content-Disposition = %q %v (%v)", disp, dparams, err)
	}
	enc, _ := io.ReadAll(att)
	data, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\r", "", "\n", "").Replace(string(enc)))
	if err != nil || string(data) != "%PDF-1.4 x" {
		t.Errorf("attachment body = %q (%v)", data, err)
	}
	if _, err := mr.NextPart(); err != io.EOF {
		t.Errorf("extra part after attachment: %v", err)
	}
}

func TestBuildMessageWithoutAttachmentUnchanged(t *testing.T) {
	raw, err := buildMessage("a@shigoto.test", Message{To: "b@x.test", Subject: "s", Text: "t", HTML: "<p>t</p>"})
	if err != nil {
		t.Fatalf("buildMessage: %v", err)
	}
	m := parseRaw(t, raw)
	if mt, _, _ := mime.ParseMediaType(m.Header.Get("Content-Type")); mt != "multipart/alternative" {
		t.Errorf("Content-Type = %q, want multipart/alternative", mt)
	}
	if _, ok := m.Header["Reply-To"]; ok {
		t.Error("Reply-To present with empty ReplyTo")
	}
}

func TestBuildMessageSanitisesReplyToAndFilename(t *testing.T) {
	raw, err := buildMessage("a@shigoto.test", Message{
		To: "b@x.test", Subject: "s", Text: "t", HTML: "t",
		ReplyTo:     "x@y.test\r\nBcc: e@vil.test",
		Attachments: []Attachment{{Name: "a\r\nBcc: e@vil.test.pdf", MIME: "application/pdf", Data: []byte("x")}},
	})
	if err != nil {
		t.Fatalf("buildMessage: %v", err)
	}
	m := parseRaw(t, raw)
	if _, ok := m.Header["Bcc"]; ok {
		t.Fatal("Bcc header injected via Reply-To")
	}
	if strings.Contains(string(raw), "\r\nBcc:") {
		t.Fatalf("Bcc line injected:\n%s", raw)
	}
}
