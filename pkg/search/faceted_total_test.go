package search

import (
	"testing"

	"github.com/neul-labs/stratafs/pkg/database"
)

func TestFacetedSearchCountsMatchesAcrossSources(t *testing.T) {
	first := setupTestDB(t)
	defer first.Close()
	second := setupTestDB(t)
	defer second.Close()

	databases := map[string]*database.DB{"/first": first, "/second": second}
	for source, paths := range map[string][]string{
		"/first":  {"/first/a.txt", "/first/b.txt", "/first/c.txt", "/first/ignored.md"},
		"/second": {"/second/d.txt", "/second/e.txt", "/second/ignored.md"},
	} {
		for _, path := range paths {
			if _, err := databases[source].UpsertFile(path, "checksum", 100); err != nil {
				t.Fatalf("insert %s: %v", path, err)
			}
		}
	}

	// Faceted search only uses file metadata, not embeddings or vector indexes.
	engine := &Engine{databases: databases}
	for _, tc := range []struct {
		name, source, extension string
		limit, offset           int
		wantTotal               int64
		wantResults             int
		wantMore                bool
	}{
		{"all matches", "", ".txt", 5, 0, 5, 5, false},
		{"first page", "", ".txt", 3, 0, 5, 3, true},
		{"last page", "", ".txt", 3, 3, 5, 2, false},
		{"beyond final page", "", ".txt", 3, 6, 5, 0, false},
		{"single source", "/first", ".txt", 5, 0, 3, 3, false},
		{"no matches", "", ".pdf", 5, 0, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response, err := engine.SearchSource(tc.source, &SearchRequest{
				Mode:      SearchModeFaceted,
				Filters:   &SearchFilters{FileExtensions: []string{tc.extension}},
				Limit:     tc.limit,
				Offset:    tc.offset,
				SortBy:    "name",
				SortOrder: "asc",
			})
			if err != nil {
				t.Fatal(err)
			}
			if response.Total != tc.wantTotal || len(response.Results) != tc.wantResults || response.HasMore != tc.wantMore {
				t.Errorf("got Total=%d results=%d HasMore=%t; want Total=%d results=%d HasMore=%t", response.Total, len(response.Results), response.HasMore, tc.wantTotal, tc.wantResults, tc.wantMore)
			}
			if (response.NextPage != nil) != tc.wantMore {
				t.Errorf("NextPage=%v, want next page present=%t", response.NextPage, tc.wantMore)
			}
			if response.Facets == nil || response.Facets.TotalFiles != tc.wantTotal {
				t.Errorf("facets=%+v, want TotalFiles=%d", response.Facets, tc.wantTotal)
			}
		})
	}
}
