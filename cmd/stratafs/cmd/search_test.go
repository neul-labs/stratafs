package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neul-labs/stratafs/pkg/search"
)

func testSearchResponse() *search.SearchResponse {
	return &search.SearchResponse{
		Results: []search.SearchResult{
			{FilePath: "/docs/a.md", Score: 0.5, Snippet: "first snippet"},
			{FilePath: "/docs/b.md", Score: 0.25, Content: "full content"},
		},
		Total:     2,
		Query:     "foo",
		Mode:      search.SearchModeHybrid,
		TimeTaken: "1ms",
	}
}

func TestPrintResultsJSON(t *testing.T) {
	var out bytes.Buffer
	if err := printResults(&out, testSearchResponse(), true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var got search.SearchResponse
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not a single JSON document: %v\n%s", err, out.String())
	}
	if got.Total != 2 || len(got.Results) != 2 || got.Results[0].FilePath != "/docs/a.md" {
		t.Errorf("unexpected response: %+v", got)
	}
}

func TestPrintResultsText(t *testing.T) {
	var out bytes.Buffer
	if err := printResults(&out, testSearchResponse(), false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := `Found 2 results in 1ms (query: foo, mode: hybrid)

1. /docs/a.md (score: 0.5000)
   first snippet

2. /docs/b.md (score: 0.2500)
   Content: full content

`
	if out.String() != want {
		t.Errorf("expected:\n%s\ngot:\n%s", want, out.String())
	}
}

func TestSearchCommandWithoutSources(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STRATAFS_GLOBAL_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"sources": []}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&bytes.Buffer{})
	rootCmd.SetArgs([]string{"search", "foo", "--json"})
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})

	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "no databases available") {
		t.Fatalf("expected the missing databases error, got %v", err)
	}
	if strings.Contains(out.String(), "Found") {
		t.Errorf("unexpected results in output: %s", out.String())
	}
}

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
