package recon

import (
	"testing"

	"shigoto/internal/testkit/table"
)

func TestContainsReference(t *testing.T) {
	type testCase struct {
		Name string `yaml:"name"`
		Desc string `yaml:"desc"`
		Ref  string `yaml:"ref"`
		Want bool   `yaml:"want"`
	}
	for _, c := range table.Load[testCase](t, "testdata/references.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			if got := containsReference(c.Desc, c.Ref); got != c.Want {
				t.Errorf("containsReference(%q, %q) = %v, want %v", c.Desc, c.Ref, got, c.Want)
			}
		})
	}
}
