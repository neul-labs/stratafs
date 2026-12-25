package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/neul-labs/stratafs/pkg/config"
	"github.com/neul-labs/stratafs/pkg/database"
	"github.com/neul-labs/stratafs/pkg/embeddings"
	"github.com/neul-labs/stratafs/pkg/search"

	"github.com/spf13/cobra"
)

var searchCmd = &cobra.Command{
	Use:   "search [query]",
	Short: "Search indexed files",
	Long:  `Performs a hybrid search across all indexed files.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if configDir != "" {
			if err := os.Setenv("STRATAFS_GLOBAL_DIR", configDir); err != nil {
				return fmt.Errorf("failed to set config directory: %w", err)
			}
		}

		cfg, err := config.LoadConfig()
		if err != nil {
			return fmt.Errorf("failed to load config: %w", err)
		}

		// Open databases for all enabled sources
		databases := make(map[string]*database.DB)
		for _, source := range cfg.GetEnabledSources() {
			dbPath := cfg.GetDBPathForSource(source)
			db, err := database.NewDB(dbPath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to open database for source %s: %v\n", source.Name, err)
				continue
			}
			defer db.Close()
			databases[source.Path] = db
		}

		if len(databases) == 0 {
			return fmt.Errorf("no databases available for search")
		}

		// Initialize embedder
		embedder, err := embeddings.NewEmbedder(cfg)
		if err != nil {
			return fmt.Errorf("failed to initialize embedder: %w", err)
		}

		// Initialize search engine
		engine, err := search.NewEngine(databases, embedder)
		if err != nil {
			return fmt.Errorf("failed to initialize search engine: %w", err)
		}

		mode := search.SearchModeHybrid
		modeFlag, _ := cmd.Flags().GetString("mode")
		switch modeFlag {
		case "fulltext":
			mode = search.SearchModeFullText
		case "vector":
			mode = search.SearchModeVector
		}

		limit, _ := cmd.Flags().GetInt("limit")
		includeContent, _ := cmd.Flags().GetBool("content")

		req := &search.SearchRequest{
			Query:          args[0],
			Mode:           mode,
			Limit:          limit,
			IncludeContent: includeContent,
			Weights:        search.DefaultWeights(),
		}

		resp, err := engine.Search(req)
		if err != nil {
			return fmt.Errorf("search failed: %w", err)
		}

		asJSON, _ := cmd.Flags().GetBool("json")
		return printResults(cmd.OutOrStdout(), resp, asJSON)
	},
}

// printResults writes the search response to w, either as one JSON document or as
// a list for people to read.
func printResults(w io.Writer, resp *search.SearchResponse, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(resp)
	}

	fmt.Fprintf(w, "Found %d results in %s (query: %s, mode: %s)\n\n", resp.Total, resp.TimeTaken, resp.Query, resp.Mode)
	for i, r := range resp.Results {
		fmt.Fprintf(w, "%d. %s (score: %.4f)\n", i+1, r.FilePath, r.Score)
		if r.Snippet != "" {
			fmt.Fprintf(w, "   %s\n", r.Snippet)
		}
		if r.Content != "" {
			fmt.Fprintf(w, "   Content: %s\n", r.Content)
		}
		fmt.Fprintln(w)
	}
	return nil
}

func init() {
	searchCmd.Flags().StringP("mode", "m", "hybrid", "Search mode: hybrid, fulltext, vector")
	searchCmd.Flags().IntP("limit", "n", 10, "Maximum number of results")
	searchCmd.Flags().BoolP("content", "c", false, "Include full content in results")
	searchCmd.Flags().Bool("json", false, "Output results as JSON")
	rootCmd.AddCommand(searchCmd)
}
