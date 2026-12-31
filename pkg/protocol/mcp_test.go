package protocol

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/neul-labs/stratafs/pkg/database"
	"github.com/neul-labs/stratafs/pkg/search"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestMCPServerListensOnConfiguredPort(t *testing.T) {
	port := freePort(t)

	mcp := NewModelContextProtocol(map[string]*database.DB{}, nil, port)
	if err := mcp.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer mcp.Stop()

	if !strings.HasSuffix(mcp.Addr(), fmt.Sprintf(":%d", port)) {
		t.Fatalf("Addr() = %q, want port %d", mcp.Addr(), port)
	}

	client := &http.Client{Timeout: time.Second}
	var resp *http.Response
	var err error
	for i := 0; i < 50; i++ {
		resp, err = client.Get(fmt.Sprintf("http://127.0.0.1:%d/mcp/resources", port))
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("GET /mcp/resources: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /mcp/resources status = %d, want 200", resp.StatusCode)
	}
}

func TestMCPSearchRejectsOversizedBodyAndUnsupportedMethods(t *testing.T) {
	m := &ModelContextProtocol{searchEngine: &search.Engine{}}

	t.Run("oversized POST body returns 413", func(t *testing.T) {
		body := `{"query":"` + strings.Repeat("a", 2<<20)
		req := httptest.NewRequest(http.MethodPost, "/mcp/search", strings.NewReader(body))
		rec := httptest.NewRecorder()

		m.handleUnifiedSearch(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("POST /mcp/search with 2 MiB body: status = %d, want 413", rec.Code)
		}
	})

	t.Run("PUT /mcp/search returns 405 with Allow", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/mcp/search?q=test", nil)
		rec := httptest.NewRecorder()

		(&ModelContextProtocol{}).handleUnifiedSearch(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("PUT /mcp/search: status = %d, want 405", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != "GET, POST" {
			t.Fatalf("PUT /mcp/search: Allow = %q, want %q", got, "GET, POST")
		}
	})

	t.Run("DELETE /mcp/search without search engine returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/mcp/search?q=test", nil)
		rec := httptest.NewRecorder()

		(&ModelContextProtocol{}).handleUnifiedSearch(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("DELETE /mcp/search (no engine): status = %d, want 405", rec.Code)
		}
	})
}
