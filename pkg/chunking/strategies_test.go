package chunking

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// collectSeparatorChunks runs the separator chunker with a deadline so a
// regression that loops forever fails the test instead of hanging it.
func collectSeparatorChunks(t *testing.T, text string, opts ChunkOptions) []Chunk {
	t.Helper()

	type result struct {
		chunks []Chunk
		err    error
	}
	done := make(chan result, 1)
	go func() {
		chunks, err := (&SeparatorChunker{}).Chunk(text, opts)
		done <- result{chunks, err}
	}()

	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("Chunk returned error: %v", r.err)
		}
		return r.chunks
	case <-time.After(10 * time.Second):
		t.Fatal("separator chunker did not finish")
		return nil
	}
}

// assertCoverage checks that every chunk is a slice of the input at its
// reported offset and that consecutive chunks leave no gaps.
func assertCoverage(t *testing.T, text string, chunks []Chunk) {
	t.Helper()

	if len(chunks) == 0 {
		t.Fatal("expected at least one chunk")
	}
	end := 0
	for i, c := range chunks {
		if c.Index != i {
			t.Fatalf("chunk %d has index %d", i, c.Index)
		}
		if c.Offset < 0 || c.Offset+len(c.Content) > len(text) {
			t.Fatalf("chunk %d out of range: offset=%d len=%d text=%d", i, c.Offset, len(c.Content), len(text))
		}
		if got := text[c.Offset : c.Offset+len(c.Content)]; got != c.Content {
			t.Fatalf("chunk %d content does not match input at offset %d", i, c.Offset)
		}
		if c.Offset > end {
			t.Fatalf("gap before chunk %d: previous end %d, offset %d", i, end, c.Offset)
		}
		if i > 0 && c.Offset <= chunks[i-1].Offset {
			t.Fatalf("chunk %d offset %d does not advance past %d", i, c.Offset, chunks[i-1].Offset)
		}
		if !utf8.ValidString(c.Content) {
			t.Fatalf("chunk %d is not valid UTF-8", i)
		}
		end = c.Offset + c.Length
	}
	if end < len(strings.TrimRight(text, "\n")) {
		t.Fatalf("chunks end at %d, input is %d bytes", end, len(text))
	}
}

func TestSeparatorChunkerLongLine(t *testing.T) {
	// A single line well past bufio.Scanner's 64 KiB default token limit,
	// like minified JSON or a one-line config file.
	line := `{"k":"` + strings.Repeat("abcdefghij", 20000) + `"}`
	text := "head\n" + line + "\ntail\n"

	opts := (&SeparatorChunker{}).DefaultOptions()
	chunks := collectSeparatorChunks(t, text, opts)
	assertCoverage(t, text, chunks)

	for i, c := range chunks {
		if len(c.Content) > opts.ChunkSize+opts.OverlapSize {
			t.Fatalf("chunk %d is %d bytes, want at most %d", i, len(c.Content), opts.ChunkSize+opts.OverlapSize)
		}
	}
	if !strings.HasPrefix(chunks[0].Content, "head") {
		t.Fatalf("first chunk should start with the first line, got %q", chunks[0].Content)
	}
	if !strings.HasSuffix(chunks[len(chunks)-1].Content, "tail") {
		t.Fatal("last chunk should end with the last line")
	}
}

func TestSeparatorChunkerLongMultibyteLine(t *testing.T) {
	text := strings.Repeat("日本語テキスト", 20000)

	opts := (&SeparatorChunker{}).DefaultOptions()
	chunks := collectSeparatorChunks(t, text, opts)
	assertCoverage(t, text, chunks)
}

func TestSeparatorChunkerShortLines(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 500; i++ {
		b.WriteString("line number ")
		b.WriteString(strings.Repeat("x", i%40))
		b.WriteString("\n")
	}
	text := b.String()

	opts := (&SeparatorChunker{}).DefaultOptions()
	chunks := collectSeparatorChunks(t, text, opts)
	assertCoverage(t, text, chunks)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
}

func TestSeparatorChunkerCustomSeparator(t *testing.T) {
	text := "alpha\n\nbeta\n\n" + strings.Repeat("g", 150000) + "\n\ndelta"

	opts := (&SeparatorChunker{}).DefaultOptions()
	opts.Separator = "\n\n"
	chunks := collectSeparatorChunks(t, text, opts)
	assertCoverage(t, text, chunks)
}

func TestChunkStreamByFileTypeSeparatorDefaults(t *testing.T) {
	// File types routed to the separator strategy get the service defaults,
	// which leave Separator empty. That must still terminate and chunk.
	text := `{"a":1}` + "\n" + strings.Repeat("y", 70000) + "\n"

	done := make(chan []Chunk, 1)
	errs := make(chan error, 1)
	go func() {
		chunkCh, errCh := NewChunkingService().ChunkStreamByFileType(strings.NewReader(text), "json", nil)
		var chunks []Chunk
		for c := range chunkCh {
			chunks = append(chunks, c)
		}
		errs <- <-errCh
		done <- chunks
	}()

	select {
	case err := <-errs:
		if err != nil {
			t.Fatalf("chunking json failed: %v", err)
		}
		assertCoverage(t, text, <-done)
	case <-time.After(10 * time.Second):
		t.Fatal("chunking json with default options did not finish")
	}
}

func TestSeparatorChunkerOverlapBounded(t *testing.T) {
	// Lines close to the chunk size: overlap must stay within OverlapSize so
	// chunks don't grow by replaying earlier lines, and offsets keep moving.
	text := strings.Repeat(strings.Repeat("z", 600)+"\n", 20)

	opts := (&SeparatorChunker{}).DefaultOptions()
	chunks := collectSeparatorChunks(t, text, opts)
	assertCoverage(t, text, chunks)
	for i, c := range chunks {
		if c.Length > opts.ChunkSize+opts.OverlapSize {
			t.Fatalf("chunk %d is %d bytes, want at most %d", i, c.Length, opts.ChunkSize+opts.OverlapSize)
		}
	}
}
