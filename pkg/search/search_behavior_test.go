package search

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/neul-labs/stratafs/pkg/config"
	"github.com/neul-labs/stratafs/pkg/database"
	"github.com/neul-labs/stratafs/pkg/embeddings"
)

func TestSearchModes(t *testing.T) {
	engine, db, embedder := setupSearchTestEngine(t)
	defer cleanup(engine, db, embedder)

	// Create test data
	setupSearchTestData(t, db, embedder)

	testCases := []struct {
		name     string
		mode     SearchMode
		query    string
		expected bool // whether we expect results
	}{
		{"Full-text search", SearchModeFullText, "golang", true},
		{"Vector search", SearchModeVector, "programming", true},
		{"Hybrid search", SearchModeHybrid, "golang programming", true},
		{"Faceted search", SearchModeFaceted, "", false}, // No filters applied
		{"Weighted search", SearchModeWeighted, "golang", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := &SearchRequest{
				Query: tc.query,
				Mode:  tc.mode,
				Limit: 10,
			}

			if tc.mode == SearchModeWeighted {
				req.Weights = &SearchWeights{
					FullText: 0.7,
					Vector:   0.3,
				}
			}

			response, err := engine.Search(req)
			if err != nil {
				t.Fatalf("Search failed for mode %s: %v", tc.mode, err)
			}

			if response == nil {
				t.Fatalf("Response should not be nil for mode %s", tc.mode)
			}

			hasResults := len(response.Results) > 0
			if hasResults != tc.expected {
				t.Errorf("Mode %s: expected results=%v, got results=%v (count: %d)",
					tc.mode, tc.expected, hasResults, len(response.Results))
			}
		})
	}
}

func TestSearchWeights(t *testing.T) {
	engine, db, embedder := setupSearchTestEngine(t)
	defer cleanup(engine, db, embedder)

	setupSearchTestData(t, db, embedder)

	// Test default weights
	defaultWeights := DefaultWeights()
	if defaultWeights.FullText != 0.4 {
		t.Errorf("Expected default FullText weight 0.4, got %f", defaultWeights.FullText)
	}
	if defaultWeights.Vector != 0.3 {
		t.Errorf("Expected default Vector weight 0.3, got %f", defaultWeights.Vector)
	}

	// Test weighted search with custom weights
	req := &SearchRequest{
		Query: "programming",
		Mode:  SearchModeWeighted,
		Limit: 5,
		Weights: &SearchWeights{
			FullText: 0.8, // Heavy emphasis on full-text
			Vector:   0.2,
		},
	}

	response, err := engine.Search(req)
	if err != nil {
		t.Fatalf("Weighted search failed: %v", err)
	}

	if response == nil {
		t.Fatal("Response should not be nil")
	}

	// Test with vector-heavy weights
	req.Weights.FullText = 0.2
	req.Weights.Vector = 0.8

	response2, err := engine.Search(req)
	if err != nil {
		t.Fatalf("Vector-heavy search failed: %v", err)
	}

	if response2 == nil {
		t.Fatal("Vector-heavy response should not be nil")
	}
}

var filterCutoff = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

// stubQueryEmbedder returns a fixed vector so hybrid, vector and weighted search can run
// without downloading a model. Each test chunk is added to the vector index with the same vector.
type stubQueryEmbedder struct{}

func (stubQueryEmbedder) GetDimension() int               { return 3 }
func (stubQueryEmbedder) GetModelName() string            { return "stub" }
func (stubQueryEmbedder) Embed(string) ([]float32, error) { return []float32{1, 0, 0}, nil }

// filterCase is one filter applied to the two-file index from setupFilterTestEngine.
type filterCase struct {
	name    string
	filters SearchFilters
	want    []string // expected file paths, sorted; nil means no results
}

var filterCases = []filterCase{
	{"extension", SearchFilters{FileExtensions: []string{".md"}}, []string{"/docs/guide.md"}},
	{"no matching extension", SearchFilters{FileExtensions: []string{".xyz"}}, nil},
	{"directory", SearchFilters{Directories: []string{"/docs"}}, []string{"/docs/guide.md", "/docs/notes.txt"}},
	{"other directory", SearchFilters{Directories: []string{"/elsewhere"}}, nil},
	{"min size", SearchFilters{MinSize: int64Ptr(200)}, []string{"/docs/notes.txt"}},
	{"max size", SearchFilters{MaxSize: int64Ptr(100)}, []string{"/docs/guide.md"}},
	{"modified after", SearchFilters{ModifiedAfter: &filterCutoff}, []string{"/docs/guide.md"}},
	{"modified before", SearchFilters{ModifiedBefore: &filterCutoff}, []string{"/docs/notes.txt"}},
}

// setupFilterTestEngine indexes two files under /docs. Every chunk is in the vector index,
// so each search mode can return it.
func setupFilterTestEngine(t *testing.T) (*Engine, *database.DB) {
	t.Helper()
	db := setupTestDB(t)
	engine, err := NewEngine(map[string]*database.DB{"/docs": db}, stubQueryEmbedder{})
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	vi, err := NewVectorIndex(db.GetConn(), 3)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	insertFilterDoc(t, db, vi, "/docs/guide.md", 100, filterCutoff.Add(time.Hour), "golang")
	insertFilterDoc(t, db, vi, "/docs/notes.txt", 200, filterCutoff.Add(-time.Hour), "golang")
	return engine, db
}

// insertFilterDoc stores one file with one chunk and adds the stub vector for that chunk.
func insertFilterDoc(t *testing.T, db *database.DB, vi *VectorIndex, path string, size int64, modified time.Time, content string) {
	t.Helper()
	file, err := db.UpsertFile(path, "checksum", size)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetConn().Exec("UPDATE files SET updated_at = ? WHERE id = ?", modified, file.ID); err != nil {
		t.Fatal(err)
	}
	chunk, err := db.UpsertChunk(file.ID, content, nil, 0, len(content))
	if err != nil {
		t.Fatal(err)
	}
	if err := vi.AddVector(chunk.ID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
}

// resultPaths returns the file paths of results, sorted.
func resultPaths(results []SearchResult) []string {
	paths := make([]string, 0, len(results))
	for _, r := range results {
		paths = append(paths, r.FilePath)
	}
	sort.Strings(paths)
	return paths
}

func equalPaths(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// runFilterCases runs every filterCase in each mode and checks the file paths returned.
func runFilterCases(t *testing.T, engine *Engine, modes []SearchMode) {
	t.Helper()
	for _, mode := range modes {
		for _, tc := range filterCases {
			t.Run(string(mode)+" "+tc.name, func(t *testing.T) {
				resp, err := engine.Search(&SearchRequest{
					Query:   "golang",
					Mode:    mode,
					Filters: &tc.filters,
					Limit:   10,
				})
				if err != nil {
					t.Fatal(err)
				}
				if got := resultPaths(resp.Results); !equalPaths(got, tc.want) {
					expect := "no results"
					if len(tc.want) > 0 {
						expect = "only " + strings.Join(tc.want, ", ")
					}
					t.Errorf("want %s, got %d results: %+v", expect, len(resp.Results), resp.Results)
				}
			})
		}
	}
}

func TestSearchFilters(t *testing.T) {
	engine, db := setupFilterTestEngine(t)
	defer db.Close()
	runFilterCases(t, engine, []SearchMode{
		SearchModeFullText, SearchModeFaceted, SearchModeVector, SearchModeHybrid, SearchModeWeighted,
	})
}

func TestHybridAndWeightedSearchFilters(t *testing.T) {
	engine, db := setupFilterTestEngine(t)
	defer db.Close()
	runFilterCases(t, engine, []SearchMode{SearchModeHybrid, SearchModeWeighted})
}

// TestSearchFiltersOverFetch checks that a match ranked below the first candidate cut-off
// is still returned when the filter asks for it.
func TestSearchFiltersOverFetch(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	engine, err := NewEngine(map[string]*database.DB{"/docs": db}, stubQueryEmbedder{})
	if err != nil {
		t.Fatal(err)
	}
	vi, err := NewVectorIndex(db.GetConn(), 3)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		insertFilterDoc(t, db, vi, fmt.Sprintf("/docs/code/file%02d.go", i), 100, filterCutoff, "golang golang golang")
	}
	insertFilterDoc(t, db, vi, "/docs/guide.md", 100, filterCutoff, "golang")

	for _, mode := range []SearchMode{SearchModeHybrid, SearchModeVector} {
		t.Run(string(mode), func(t *testing.T) {
			resp, err := engine.Search(&SearchRequest{
				Query:   "golang",
				Mode:    mode,
				Filters: &SearchFilters{FileExtensions: []string{".md"}},
				Limit:   3,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := resultPaths(resp.Results); !equalPaths(got, []string{"/docs/guide.md"}) {
				t.Errorf("want only /docs/guide.md, got %d results: %+v", len(resp.Results), resp.Results)
			}
		})
	}
}

// TestNextFilteredFetchClampsToCap checks that the candidate limit never grows past
// maxFilteredFetch on a retry step, while a starting limit already above the cap is kept.
func TestNextFilteredFetchClampsToCap(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fetch int
		want  int
	}{
		{"doubles below cap", 256, 512},
		{"clamps a step that would overshoot", 1280, maxFilteredFetch},
		{"clamps when doubling exceeds cap", 1024, maxFilteredFetch},
		{"stays at cap", maxFilteredFetch, maxFilteredFetch},
		{"keeps a large starting limit unchanged", 4000, 4000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextFilteredFetch(tc.fetch); got != tc.want {
				t.Errorf("nextFilteredFetch(%d) = %d, want %d", tc.fetch, got, tc.want)
			}
		})
	}
}

func TestSearchFiltersExtensionForms(t *testing.T) {
	testCases := []struct {
		path       string
		extensions []string
		expected   bool
	}{
		{"/test/dir/main.go", []string{".go"}, true},
		{"/test/dir/main.go", []string{"go"}, true},
		{"/test/dir/main.go", []string{"GO"}, true},
		{"/test/dir/main.go", []string{"md", " go"}, true},
		{"/test/dir/Report.PDF", []string{".pdf"}, true},
		{"/test/dir/main.go", []string{"md"}, false},
		{"/test/dir/main.go", []string{"o"}, false},
		{"/test/dir/Makefile", []string{"go"}, false},
	}

	engine := &Engine{}
	for _, tc := range testCases {
		t.Run(fmt.Sprintf("%s %q", filepath.Base(tc.path), tc.extensions), func(t *testing.T) {
			file := &database.File{Path: tc.path}
			filters := &SearchFilters{FileExtensions: tc.extensions}
			if got := engine.matchesFilters(file, filepath.Dir(tc.path), filters); got != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, got)
			}
		})
	}
}

func TestFullTextSearchFilters(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	// Full-text search only needs the database, not an embedding model.
	engine := &Engine{databases: map[string]*database.DB{"/docs": db}}
	cutoff := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, doc := range []struct {
		path     string
		size     int64
		modified time.Time
	}{
		{"/docs/guide.md", 100, cutoff.Add(time.Hour)},
		{"/docs/notes.txt", 200, cutoff.Add(-time.Hour)},
	} {
		file, err := db.UpsertFile(doc.path, "checksum", doc.size)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.GetConn().Exec("UPDATE files SET updated_at = ? WHERE id = ?", doc.modified, file.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.UpsertChunk(file.ID, "golang", nil, 0, len("golang")); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name    string
		filters SearchFilters
		want    string
	}{
		{"extension", SearchFilters{FileExtensions: []string{".md"}}, "/docs/guide.md"},
		{"min size", SearchFilters{MinSize: int64Ptr(200)}, "/docs/notes.txt"},
		{"max size", SearchFilters{MaxSize: int64Ptr(100)}, "/docs/guide.md"},
		{"modified after", SearchFilters{ModifiedAfter: &cutoff}, "/docs/guide.md"},
		{"modified before", SearchFilters{ModifiedBefore: &cutoff}, "/docs/notes.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := engine.Search(&SearchRequest{
				Query:   "golang",
				Mode:    SearchModeFullText,
				Filters: &tc.filters,
			})
			if err != nil {
				t.Fatal(err)
			}
			if resp.Total != 1 || len(resp.Results) != 1 || resp.Results[0].FilePath != tc.want {
				t.Errorf("want only %s, got total %d, results %+v", tc.want, resp.Total, resp.Results)
			}
		})
	}
}

func TestSearchPagination(t *testing.T) {
	engine, db, embedder := setupSearchTestEngine(t)
	defer cleanup(engine, db, embedder)

	// Create multiple test documents
	for i := 0; i < 20; i++ {
		file, err := db.UpsertFile(
			filepath.Join("/test/dir", "doc"+string(rune(i+65))+".go"),
			"checksum", 1000)
		if err != nil {
			t.Fatalf("Failed to create test file %d: %v", i, err)
		}

		content := "golang programming test document"
		embedding, err := embedder.Embed(content)
		if err != nil {
			t.Fatalf("Failed to generate embedding for doc %d: %v", i, err)
		}

		_, err = db.UpsertChunk(file.ID, content, embedding, 0, len(content))
		if err != nil {
			t.Fatalf("Failed to insert chunk for doc %d: %v", i, err)
		}
	}

	// Test pagination
	req := &SearchRequest{
		Query:  "golang",
		Mode:   SearchModeFullText,
		Limit:  5,
		Offset: 0,
	}

	// First page
	response1, err := engine.Search(req)
	if err != nil {
		t.Fatalf("First page search failed: %v", err)
	}

	if len(response1.Results) > 5 {
		t.Errorf("First page: expected at most 5 results, got %d", len(response1.Results))
	}

	// Second page
	req.Offset = 5
	response2, err := engine.Search(req)
	if err != nil {
		t.Fatalf("Second page search failed: %v", err)
	}

	if len(response2.Results) > 5 {
		t.Errorf("Second page: expected at most 5 results, got %d", len(response2.Results))
	}

	// Verify total count is consistent
	if response1.Total != response2.Total {
		t.Errorf("Total count inconsistent: page1=%d, page2=%d",
			response1.Total, response2.Total)
	}
}

func TestSearchSorting(t *testing.T) {
	engine, db, embedder := setupSearchTestEngine(t)
	defer cleanup(engine, db, embedder)

	setupSearchTestData(t, db, embedder)

	testCases := []struct {
		sortBy    string
		sortOrder string
		valid     bool
	}{
		{"relevance", "desc", true},
		{"modified", "desc", true},
		{"created", "asc", true},
		{"size", "desc", true},
		{"name", "asc", true},
		{"invalid", "desc", false},
		{"relevance", "invalid", false},
	}

	for _, tc := range testCases {
		t.Run(tc.sortBy+"_"+tc.sortOrder, func(t *testing.T) {
			req := &SearchRequest{
				Query:     "golang",
				Mode:      SearchModeFullText,
				Limit:     5,
				SortBy:    tc.sortBy,
				SortOrder: tc.sortOrder,
			}

			response, err := engine.Search(req)

			if tc.valid {
				if err != nil {
					t.Errorf("Valid sort should not fail: %v", err)
				}
				if response == nil {
					t.Error("Response should not be nil for valid sort")
				}
			} else {
				if err == nil {
					t.Error("Invalid sort should return error")
				}
			}
		})
	}
}

func TestSearchResultContent(t *testing.T) {
	engine, db, embedder := setupSearchTestEngine(t)
	defer cleanup(engine, db, embedder)

	setupSearchTestData(t, db, embedder)

	// Test with content inclusion
	req := &SearchRequest{
		Query:          "golang",
		Mode:           SearchModeFullText,
		Limit:          5,
		IncludeContent: true,
	}

	response, err := engine.Search(req)
	if err != nil {
		t.Fatalf("Search with content failed: %v", err)
	}

	if len(response.Results) > 0 {
		result := response.Results[0]
		if result.Content == "" {
			t.Error("Content should be included when IncludeContent is true")
		}
		if result.FilePath == "" {
			t.Error("FilePath should always be present")
		}
		if result.Score <= 0 {
			t.Error("Score should be positive")
		}
	}

	// Test without content inclusion
	req.IncludeContent = false
	response2, err := engine.Search(req)
	if err != nil {
		t.Fatalf("Search without content failed: %v", err)
	}

	if len(response2.Results) > 0 {
		result := response2.Results[0]
		// Content might still be present depending on implementation
		if result.FilePath == "" {
			t.Error("FilePath should always be present")
		}
	}
}

func TestSearchPerformance(t *testing.T) {
	engine, db, embedder := setupSearchTestEngine(t)
	defer cleanup(engine, db, embedder)

	// Create a larger dataset
	docCount := 100
	for i := 0; i < docCount; i++ {
		file, err := db.UpsertFile(
			filepath.Join("/test/perf", "doc"+string(rune(i%26+65))+".go"),
			"checksum", int64(1000+i))
		if err != nil {
			t.Fatalf("Failed to create perf test file %d: %v", i, err)
		}

		content := "golang programming language tutorial documentation"
		embedding, err := embedder.Embed(content)
		if err != nil {
			t.Fatalf("Failed to generate embedding for perf doc %d: %v", i, err)
		}

		_, err = db.UpsertChunk(file.ID, content, embedding, 0, len(content))
		if err != nil {
			t.Fatalf("Failed to insert chunk for perf doc %d: %v", i, err)
		}
	}

	// Test search performance
	req := &SearchRequest{
		Query: "golang",
		Mode:  SearchModeHybrid,
		Limit: 20,
	}

	start := time.Now()
	response, err := engine.Search(req)
	duration := time.Since(start)

	if err != nil {
		t.Fatalf("Performance test search failed: %v", err)
	}

	if response == nil {
		t.Fatal("Performance test response should not be nil")
	}

	// Search should complete within reasonable time (adjust threshold as needed)
	if duration > 5*time.Second {
		t.Errorf("Search took too long: %v", duration)
	}

	t.Logf("Search completed in %v with %d results", duration, len(response.Results))
}

func TestEdgeCases(t *testing.T) {
	engine, db, embedder := setupSearchTestEngine(t)
	defer cleanup(engine, db, embedder)

	testCases := []struct {
		name string
		req  *SearchRequest
	}{
		{
			"Empty query",
			&SearchRequest{Query: "", Mode: SearchModeFullText, Limit: 10},
		},
		{
			"Very long query",
			&SearchRequest{
				Query: "this is a very long search query that contains many words and should test how the system handles lengthy input strings",
				Mode:  SearchModeFullText,
				Limit: 10,
			},
		},
		{
			"Special characters",
			&SearchRequest{Query: "test@#$%^&*()", Mode: SearchModeFullText, Limit: 10},
		},
		{
			"Zero limit",
			&SearchRequest{Query: "test", Mode: SearchModeFullText, Limit: 0},
		},
		{
			"Large limit",
			&SearchRequest{Query: "test", Mode: SearchModeFullText, Limit: 10000},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			response, err := engine.Search(tc.req)

			// These shouldn't crash the system
			if err != nil {
				t.Logf("Edge case '%s' returned error (may be expected): %v", tc.name, err)
			}

			if response != nil && response.Total < 0 {
				t.Errorf("Edge case '%s': total should not be negative", tc.name)
			}
		})
	}
}

// Helper functions

func setupSearchTestEngine(t *testing.T) (*Engine, *database.DB, *embeddings.Embedder) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "search_test.db")

	db, err := database.NewDB(dbPath)
	if err != nil {
		t.Fatalf("Failed to create test database: %v", err)
	}

	cfg := &config.Config{
		Embedding: config.EmbeddingConfig{
			Model:     config.FastEmbedAllMiniLML6V2,
			CacheDir:  filepath.Join(tempDir, "fastembed_cache"),
			Dimension: 0,
		},
	}

	embedder, err := embeddings.NewEmbedder(cfg)
	handleEmbedderInitError(t, err)

	databases := map[string]*database.DB{
		"/test/dir": db,
	}

	engine, err := NewEngine(databases, embedder)
	if err != nil {
		t.Fatalf("Failed to create test search engine: %v", err)
	}

	return engine, db, embedder
}

func setupSearchTestData(t *testing.T, db *database.DB, embedder *embeddings.Embedder) {
	testFiles := []struct {
		path    string
		content string
	}{
		{"/test/dir/main.go", "golang programming language main function"},
		{"/test/dir/utils.py", "python utility functions and helpers"},
		{"/test/dir/readme.md", "documentation for the project"},
		{"/test/dir/config.json", "configuration file with settings"},
	}

	for _, tf := range testFiles {
		file, err := db.UpsertFile(tf.path, "checksum", int64(len(tf.content)))
		if err != nil {
			t.Fatalf("Failed to create test file %s: %v", tf.path, err)
		}

		embedding, err := embedder.Embed(tf.content)
		if err != nil {
			t.Fatalf("Failed to generate embedding for %s: %v", tf.path, err)
		}

		_, err = db.UpsertChunk(file.ID, tf.content, embedding, 0, len(tf.content))
		if err != nil {
			t.Fatalf("Failed to insert chunk for %s: %v", tf.path, err)
		}
	}
}

func cleanup(engine *Engine, db *database.DB, embedder *embeddings.Embedder) {
	if engine != nil {
		engine.Close()
	}
	if db != nil {
		db.Close()
	}
	if embedder != nil {
		embedder.Close()
	}
}

func int64Ptr(v int64) *int64 {
	return &v
}
