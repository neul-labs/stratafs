package queue

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/neul-labs/stratafs/pkg/config"
	"github.com/neul-labs/stratafs/pkg/database"
)

type stubEmbedder struct{}

func (stubEmbedder) Embed(text string) ([]float32, error) {
	return []float32{float32(len(text))}, nil
}

func TestProcessParseJobCreatesChunks(t *testing.T) {
	tempDir := t.TempDir()
	cfg := &config.Config{AgentDir: ".stratafs"}

	dbPath := filepath.Join(tempDir, "stratafs.db")
	db, err := database.NewDB(dbPath)
	if err != nil {
		t.Fatalf("failed to create database: %v", err)
	}
	defer db.Close()

	databases := map[string]*database.DB{
		tempDir: db,
	}

	processor := NewStrataFSProcessor(cfg, databases, stubEmbedder{}, nil, nil)

	filePath := filepath.Join(tempDir, "sample.txt")
	content := "hello stratafs!"
	if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write file: %v", err)
	}

	stat, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("failed to stat file: %v", err)
	}

	sum := md5.Sum([]byte(content))
	fileInfo := FileInfo{
		Path:         filePath,
		Size:         stat.Size(),
		ModifiedTime: stat.ModTime(),
		Checksum:     hex.EncodeToString(sum[:]),
	}
	payloadBytes, _ := json.Marshal(fileInfo)

	job := &Job{
		Type:        JobTypeParse,
		FilePath:    filePath,
		DirectoryID: tempDir,
		Payload:     string(payloadBytes),
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := processor.processParseJob(context.Background(), job); err != nil {
		t.Fatalf("processParseJob returned error: %v", err)
	}

	fileRecord, err := db.GetFileByPath(filePath)
	if err != nil {
		t.Fatalf("failed to get file: %v", err)
	}
	if fileRecord == nil {
		t.Fatal("file record not created")
	}

	chunks, err := db.GetChunksByFileID(fileRecord.ID)
	if err != nil {
		t.Fatalf("failed to get chunks: %v", err)
	}
	if len(chunks) == 0 {
		t.Fatal("expected at least one chunk to be created")
	}

	if chunks[0].Content != content {
		t.Fatalf("expected chunk content %q, got %q", content, chunks[0].Content)
	}
}

type failingEmbedder struct {
	calls int
	err   error
}

func (e *failingEmbedder) Embed(text string) ([]float32, error) {
	e.calls++
	if e.calls == 2 {
		return nil, e.err
	}
	return []float32{1}, nil
}

func TestEmbeddingFailureReleasesChunkProducer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.txt")
	// Enough sentences for over 20 chunks, well beyond the channel buffer.
	content := strings.Repeat("This sentence is part of a local document. ", 1000)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	embedder := &failingEmbedder{err: errors.New("embedding failed")}
	processor := NewStrataFSProcessor(&config.Config{}, nil, embedder, nil, nil)
	baseline := runtime.NumGoroutine()
	err := processor.processContentStreaming(dir, path, FileInfo{})
	if !errors.Is(err, embedder.err) || embedder.calls != 2 {
		t.Fatalf("expected the second embedding to fail, got %d calls and error %v", embedder.calls, err)
	}

	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > baseline && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := runtime.NumGoroutine(); got > baseline {
		t.Fatalf("chunk producer still running after embedding failure: %d goroutines, started with %d", got, baseline)
	}
}
