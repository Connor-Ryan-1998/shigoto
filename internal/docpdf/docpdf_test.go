package docpdf

import (
	"testing"

	"shigoto/internal/core"
)

func TestBaseLetter(t *testing.T) {
	if got := BaseLetter('ặ'); got != 'a' {
		t.Fatalf("BaseLetter('ặ') = %q, want 'a'", got)
	}
	if got := BaseLetter('王'); got == '王' {
		t.Fatalf("BaseLetter('王') returned the missing glyph")
	}
}

func TestMoney(t *testing.T) {
	for c, want := range map[int64]string{0: "$0.00", 123456: "$1,234.56", -50: "-$0.50", 100000000: "$1,000,000.00"} {
		if got := Money(core.Cents(c)); got != want {
			t.Errorf("Money(%d) = %q, want %q", c, got, want)
		}
	}
}
