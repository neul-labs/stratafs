package protocol

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/neul-labs/stratafs/pkg/database"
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
