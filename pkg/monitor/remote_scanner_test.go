package monitor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/neul-labs/stratafs/pkg/config"
)

func TestSanitizeRemotePath(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      string
		shouldErr bool
	}{
		{name: "simple relative", input: "docs/file.txt", want: filepath.Join("docs", "file.txt")},
		{name: "leading slash", input: "/nested/path/file.txt", want: filepath.Join("nested", "path", "file.txt")},
		{name: "collapse parent", input: "a/../b/file.txt", want: filepath.Join("b", "file.txt")},
		{name: "root only", input: "/", shouldErr: true},
		{name: "parent escape", input: "../etc/passwd", shouldErr: true},
		{name: "double parent escape", input: "../../etc/passwd", shouldErr: true},
		{name: "empty", input: "", shouldErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sanitizeRemotePath(tt.input)
			if tt.shouldErr {
				if err == nil {
					t.Fatalf("expected error for input %q", tt.input)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestMatchGlob(t *testing.T) {
	tests := []struct {
		pattern string
		path    string
		want    bool
	}{
		{".git/**", ".git/HEAD", true},
		{".git/**", ".git/refs/heads/main", true},
		{".git/**", "/.git/HEAD", true},
		{".git/**", "sub/.git/config", false},
		{".git/**", ".github/workflows/ci.yml", false},
		{"**/.git/**", "sub/.git/config", true},
		{"**/.git/**", ".git/config", true},
		{"node_modules/**", "node_modules/a/b.js", true},
		{"node_modules/**", "src/node_modules.js", false},
		{"*.log", "x/y.log", true},
		{"*.log", "y.log", true},
		{"*.log", "x/y.log.txt", false},
		{"*", "x/y.txt", true},
		{"**", "x/y.txt", true},
		{"src/**/*.go", "src/main.go", true},
		{"src/**/*.go", "src/a/b/main.go", true},
		{"src/**/*.go", "src/a/b/main.py", false},
		{"src/**/*.go", "lib/src/main.go", false},
		{"src/*.go", "src/main.go", true},
		{"src/*.go", "src/a/main.go", false},
		{"/src/*.go", "src/main.go", true},
		{"[", "x", false},
		{"a/[", "a/x", false},
	}

	for _, tt := range tests {
		t.Run(tt.pattern+" "+tt.path, func(t *testing.T) {
			if got := matchGlob(tt.pattern, tt.path); got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
		})
	}
}

type testFileInfo struct{ size int64 }

func (i testFileInfo) Name() string       { return "" }
func (i testFileInfo) Size() int64        { return i.size }
func (i testFileInfo) Mode() os.FileMode  { return 0o644 }
func (i testFileInfo) ModTime() time.Time { return time.Time{} }
func (i testFileInfo) IsDir() bool        { return false }
func (i testFileInfo) Sys() interface{}   { return nil }

func TestShouldProcessFilePatterns(t *testing.T) {
	defaults := []string{".git/**", "node_modules/**", "*.tmp", "*.log"}

	tests := []struct {
		name    string
		include []string
		exclude []string
		path    string
		want    bool
	}{
		{name: "default excludes .git", include: []string{"*"}, exclude: defaults, path: ".git/HEAD", want: false},
		{name: "default excludes node_modules", include: []string{"*"}, exclude: defaults, path: "node_modules/a/b.js", want: false},
		{name: "default excludes nested log", include: []string{"*"}, exclude: defaults, path: "x/y.log", want: false},
		{name: "default keeps other files", include: []string{"*"}, exclude: defaults, path: "docs/a/readme.md", want: true},
		{name: "include by path", include: []string{"src/**/*.go"}, path: "src/a/main.go", want: true},
		{name: "include by path skips others", include: []string{"src/**/*.go"}, path: "lib/main.go", want: false},
		{name: "no patterns", path: "a/b.txt", want: true},
	}

	rs := &RemoteScanner{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var source config.StorageSource
			source.Filters.IncludePatterns = tt.include
			source.Filters.ExcludePatterns = tt.exclude
			if got := rs.shouldProcessFile(source, tt.path, testFileInfo{size: 1}); got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
		})
	}
}
