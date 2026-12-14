package api

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/neul-labs/stratafs/pkg/config"
	"github.com/neul-labs/stratafs/pkg/database"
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
