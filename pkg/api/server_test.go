package api

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/neul-labs/stratafs/pkg/config"
	"github.com/neul-labs/stratafs/pkg/database"
	"github.com/neul-labs/stratafs/pkg/search"
)

// freePort asks the kernel for a port that is free right now.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func getWithRetry(t *testing.T, url string) *http.Response {
	t.Helper()
	client := &http.Client{Timeout: time.Second}
	var lastErr error
	for i := 0; i < 50; i++ {
		resp, err := client.Get(url)
		if err == nil {
			return resp
		}
		lastErr = err
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("GET %s: %v", url, lastErr)
	return nil
}

func TestServerListensOnConfiguredAPIPort(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Server.APIPort = freePort(t)

	srv := NewServer(cfg, map[string]*database.DB{}, nil, nil)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Stop()

	if !strings.HasSuffix(srv.Addr(), fmt.Sprintf(":%d", cfg.Server.APIPort)) {
		t.Fatalf("Addr() = %q, want port %d", srv.Addr(), cfg.Server.APIPort)
	}

	resp := getWithRetry(t, fmt.Sprintf("http://127.0.0.1:%d/health", cfg.Server.APIPort))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", resp.StatusCode)
	}
}

func TestServerStartReportsPortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	cfg := config.DefaultConfig()
	cfg.Server.APIPort = ln.Addr().(*net.TCPAddr).Port

	srv := NewServer(cfg, map[string]*database.DB{}, nil, nil)
	if err := srv.Start(); err == nil {
		srv.Stop()
		t.Fatalf("Start succeeded on a port that is already in use")
	}
}

func TestSearchRejectsOversizedBodyAndUnsupportedMethods(t *testing.T) {
	s := &Server{searchEngine: &search.Engine{}}

	t.Run("oversized POST body returns 413", func(t *testing.T) {
		// An unterminated JSON string of 2 MiB: without a size limit the
		// decoder reads it all and fails with a syntax error (400).
		body := `{"query":"` + strings.Repeat("a", 2<<20)
		req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(body))
		rec := httptest.NewRecorder()

		s.handleUnifiedSearch(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("POST /search with 2 MiB body: status = %d, want 413", rec.Code)
		}
	})

	t.Run("DELETE /search returns 405 with Allow", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/search?q=test", nil)
		rec := httptest.NewRecorder()

		(&Server{}).handleUnifiedSearch(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("DELETE /search: status = %d, want 405", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != "GET, POST" {
			t.Fatalf("DELETE /search: Allow = %q, want %q", got, "GET, POST")
		}
	})

	t.Run("DELETE /documents/ returns 405 with Allow", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/documents/abc", nil)
		rec := httptest.NewRecorder()

		(&Server{searchEngine: &search.Engine{}}).handleDocument(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("DELETE /documents/: status = %d, want 405", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Fatalf("DELETE /documents/: Allow = %q, want %q", got, "GET")
		}
	})
}
