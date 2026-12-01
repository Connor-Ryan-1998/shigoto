package core

import (
	"testing"
	"time"

	"shigoto/internal/testkit/table"
)

func TestInvoiceLabel(t *testing.T) {
	type testCase struct {
		Name   string `yaml:"name"`
		Number *int   `yaml:"number"`
		Ref    string `yaml:"ref"`
		Want   string `yaml:"want"`
	}
	for _, c := range table.Load[testCase](t, "testdata/invoice_labels.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			if got := InvoiceLabel(c.Number, c.Ref); got != c.Want {
				t.Errorf("InvoiceLabel(%v, %q) = %q, want %q", c.Number, c.Ref, got, c.Want)
			}
		})
	}
}

func TestDailyReference(t *testing.T) {
	type testCase struct {
		Name string `yaml:"name"`
		Day  string `yaml:"day"`
		N    int    `yaml:"n"`
		Want string `yaml:"want"`
	}
	for _, c := range table.Load[testCase](t, "testdata/daily_references.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			day, err := time.Parse("2006-01-02", c.Day)
			if err != nil {
				t.Fatal(err)
			}
			got := DailyReference(day, c.N)
			if got != c.Want {
				t.Errorf("DailyReference(%s, %d) = %q, want %q", c.Day, c.N, got, c.Want)
			}
			if !IsDailyReference(got) {
				t.Errorf("IsDailyReference(%q) = false, want true", got)
			}
		})
	}
}
