package config

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// configurationDoc is the operator-facing settings reference published on
// the GitHub Pages site.
const configurationDoc = "../../docs/guide/configuration.md"

// TestConfigurationDocCoversEveryVariable fails when Load reads a
// SHIGOTO_* variable that docs/guide/configuration.md doesn't mention, so a
// new setting can't ship undocumented. Load runs with every optional group
// switched on (S3, SMTP, OIDC, LLM, embeddings), which makes it read every
// key, including ones whose names are built at runtime.
func TestConfigurationDocCoversEveryVariable(t *testing.T) {
	values := map[string]string{
		"SHIGOTO_DATABASE_URL":         "postgres://x",
		"SHIGOTO_BASE_URL":             "https://shigoto.example.com",
		"SHIGOTO_STORAGE":              "s3",
		"SHIGOTO_S3_ENDPOINT":          "https://s3.example.com",
		"SHIGOTO_S3_BUCKET":            "b",
		"SHIGOTO_S3_ACCESS_KEY_ID":     "k",
		"SHIGOTO_S3_SECRET_ACCESS_KEY": "s",
		"SHIGOTO_SMTP_HOST":            "smtp.example.com",
		"SHIGOTO_SMTP_FROM":            "shigoto@example.com",
		"SHIGOTO_OIDC_ISSUER":          "https://idp.example.com",
		"SHIGOTO_OIDC_CLIENT_ID":       "id",
		"SHIGOTO_OIDC_CLIENT_SECRET":   "secret",
		"SHIGOTO_LLM_BASE_URL":         "https://llm.example.com/v1",
		"SHIGOTO_LLM_API_KEY":          "k",
		"SHIGOTO_LLM_MODEL":            "m",
		"SHIGOTO_EMBED_BASE_URL":       "https://llm.example.com/v1",
		"SHIGOTO_EMBED_API_KEY":        "k",
		"SHIGOTO_EMBED_MODEL":          "e",
	}
	read := map[string]bool{}
	getenv := func(key string) string {
		read[key] = true
		return values[key]
	}
	if _, err := Load(getenv); err != nil {
		t.Fatalf("Load with every optional group configured: %v", err)
	}

	raw, err := os.ReadFile(configurationDoc)
	if err != nil {
		t.Fatalf("read %s: %v", configurationDoc, err)
	}
	doc := string(raw)

	names := make([]string, 0, len(read))
	for name := range read {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.Contains(doc, "`"+name+"`") {
			t.Errorf("%s is read by internal/config but missing from docs/guide/configuration.md", name)
		}
	}

	// Stripe keys are looked up per org (StripeFor), not by Load.
	for _, name := range []string{"SHIGOTO_STRIPE_<ORGSLUG>_SECRET_KEY", "SHIGOTO_STRIPE_<ORGSLUG>_WEBHOOK_SECRET"} {
		if !strings.Contains(doc, "`"+name+"`") {
			t.Errorf("%s is missing from docs/guide/configuration.md", name)
		}
	}
}
