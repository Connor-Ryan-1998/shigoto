package outbound

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct {
		name, to, subject, message, want string
	}{
		{"valid", "jo@client.test", "Invoice #3", "Hi", ""},
		{"empty message ok", "jo@client.test", "Invoice #3", "", ""},
		{"empty to", "", "s", "", "Enter one email address"},
		{"two addresses", "a@b.test, c@d.test", "s", "", "Enter one email address"},
		{"not an email", "not-an-email", "s", "", "Enter one email address"},
		{"empty subject", "a@b.test", "   ", "", "Enter a subject"},
		{"subject 200 ok", "a@b.test", long(200), "", ""},
		{"subject too long", "a@b.test", long(201), "", "Subject is too long"},
		{"message 5000 ok", "a@b.test", "s", long(5000), ""},
		{"message too long", "a@b.test", "s", long(5001), "Message is too long"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Validate(c.to, c.subject, c.message)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.want {
				t.Fatalf("Validate = %q, want %q", got, c.want)
			}
		})
	}
}
