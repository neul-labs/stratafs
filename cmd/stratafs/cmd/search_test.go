package cmd

import (
	"testing"

	"github.com/neul-labs/stratafs/pkg/search"
)

func TestParseSearchMode(t *testing.T) {
	valid := map[string]search.SearchMode{
		"hybrid":   search.SearchModeHybrid,
		"fulltext": search.SearchModeFullText,
		"vector":   search.SearchModeVector,
		"faceted":  search.SearchModeFaceted,
		"weighted": search.SearchModeWeighted,
	}
	for value, want := range valid {
		got, err := parseSearchMode(value)
		if err != nil || got != want {
			t.Errorf("parseSearchMode(%q) = %q, %v; want %q", value, got, err, want)
		}
	}

	for _, value := range []string{"nope", "fulltxt", "Hybrid", ""} {
		_, err := parseSearchMode(value)
		want := `invalid mode "` + value + `" (valid: hybrid, fulltext, vector, faceted, weighted)`
		if err == nil || err.Error() != want {
			t.Errorf("parseSearchMode(%q) error = %v; want %q", value, err, want)
		}
	}
}

// The mode is checked before anything is opened, so this needs no index.
func TestSearchCommandRejectsUnknownMode(t *testing.T) {
	if err := searchCmd.Flags().Set("mode", "nope"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = searchCmd.Flags().Set("mode", "hybrid") })

	err := searchCmd.RunE(searchCmd, []string{"x"})
	want := `invalid mode "nope" (valid: hybrid, fulltext, vector, faceted, weighted)`
	if err == nil || err.Error() != want {
		t.Fatalf("search --mode nope error = %v; want %q", err, want)
	}
}
