package mail

import (
	"strings"
	"testing"

	"shigoto/internal/testkit/table"
)

type renderCase struct {
	Name         string        `yaml:"name"`
	Content      renderContent `yaml:"content"`
	HTMLContains []string      `yaml:"html_contains"`
	HTMLAbsent   []string      `yaml:"html_absent"`
	TextContains []string      `yaml:"text_contains"`
	TextAbsent   []string      `yaml:"text_absent"`
}

// renderContent mirrors Content with yaml tags, keeping them out of the
// production type.
type renderContent struct {
	Preheader  string   `yaml:"preheader"`
	Heading    string   `yaml:"heading"`
	Greeting   string   `yaml:"greeting"`
	Paragraphs []string `yaml:"paragraphs"`
	Button     *struct {
		Label string `yaml:"label"`
		URL   string `yaml:"url"`
	} `yaml:"button"`
	After []string `yaml:"after"`
	Org   struct {
		Name    string `yaml:"name"`
		Address string `yaml:"address"`
		Phone   string `yaml:"phone"`
		Email   string `yaml:"email"`
	} `yaml:"org"`
}

func (r renderContent) content() Content {
	c := Content{
		Preheader:  r.Preheader,
		Heading:    r.Heading,
		Greeting:   r.Greeting,
		Paragraphs: r.Paragraphs,
		After:      r.After,
		Org:        Org{Name: r.Org.Name, Address: r.Org.Address, Phone: r.Org.Phone, Email: r.Org.Email},
	}
	if r.Button != nil {
		c.Button = &Button{Label: r.Button.Label, URL: r.Button.URL}
	}
	return c
}

func TestRenderTable(t *testing.T) {
	for _, c := range table.Load[renderCase](t, "testdata/render.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			text, html, err := Render(c.Content.content())
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			check := func(part, body string, want []string, present bool) {
				for _, s := range want {
					if strings.Contains(body, s) != present {
						t.Errorf("%s contains %q = %v, want %v:\n%s", part, s, !present, present, body)
					}
				}
			}
			check("html", html, c.HTMLContains, true)
			check("html", html, c.HTMLAbsent, false)
			check("text", text, c.TextContains, true)
			check("text", text, c.TextAbsent, false)
		})
	}
}

func TestContentMessage(t *testing.T) {
	msg, err := Content{Heading: "Hi", Paragraphs: []string{"Body"}}.Message("to@example.com", "Subject")
	if err != nil {
		t.Fatalf("Message: %v", err)
	}
	if msg.To != "to@example.com" || msg.Subject != "Subject" ||
		!strings.Contains(msg.Text, "Body") || !strings.Contains(msg.HTML, "Body") {
		t.Fatalf("Message = %+v", msg)
	}
}
