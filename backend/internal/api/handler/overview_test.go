package handler

import (
	"slices"
	"testing"
)

func TestUniqueStrings(t *testing.T) {
	got := uniqueStrings([]string{"SaaS", " saas ", "", "startups", "SaaS", "  "})
	if want := []string{"SaaS", "startups"}; !slices.Equal(got, want) {
		t.Fatalf("uniqueStrings = %q, want %q", got, want)
	}
	if got := uniqueStrings(nil); got != nil {
		t.Fatalf("uniqueStrings(nil) = %q, want nil", got)
	}
}
