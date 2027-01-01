package chunking

import (
	"io"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSimpleChunkerOverlapSize(t *testing.T) {
	tests := []struct {
		name        string
		chunkSize   int
		overlapSize int
		wantOffsets []int
	}{
		{name: "no overlap", chunkSize: 10, overlapSize: 0, wantOffsets: []int{0, 10, 20}},
		{name: "overlap smaller than chunk", chunkSize: 10, overlapSize: 4, wantOffsets: []int{0, 6, 12, 18, 24}},
		{name: "overlap equal to chunk", chunkSize: 10, overlapSize: 10, wantOffsets: []int{0, 5, 10, 15, 20, 25}},
		{name: "overlap larger than chunk", chunkSize: 10, overlapSize: 20, wantOffsets: []int{0, 5, 10, 15, 20, 25}},
		{name: "odd chunk size", chunkSize: 15, overlapSize: 15, wantOffsets: []int{0, 8, 16}},
		{name: "negative overlap", chunkSize: 10, overlapSize: -5, wantOffsets: []int{0, 10, 20}},
	}

	text := strings.Repeat("0123456789", 3)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Read the stream rather than call Chunk, so that a chunker that never
			// moves forward fails here instead of filling the memory.
			chunkCh, _ := (&SimpleChunker{}).ChunkStream(strings.NewReader(text), ChunkOptions{
				ChunkSize:   tt.chunkSize,
				OverlapSize: tt.overlapSize,
			})
			timeout := time.After(5 * time.Second)

			var offsets []int
			for open := true; open; {
				select {
				case chunk, ok := <-chunkCh:
					if open = ok; !ok {
						break
					}
					if want := text[chunk.Offset : chunk.Offset+chunk.Length]; chunk.Content != want {
						t.Fatalf("chunk at %d: expected %q, got %q", chunk.Offset, want, chunk.Content)
					}
					if offsets = append(offsets, chunk.Offset); len(offsets) > len(text) {
						t.Fatalf("chunker does not move forward, offsets: %v", offsets)
					}
				case <-timeout:
					t.Fatal("chunker did not finish")
				}
			}
			if len(offsets) != len(tt.wantOffsets) {
				t.Fatalf("expected offsets %v, got %v", tt.wantOffsets, offsets)
			}
			for i, want := range tt.wantOffsets {
				if offsets[i] != want {
					t.Fatalf("expected offsets %v, got %v", tt.wantOffsets, offsets)
				}
			}
		})
	}
}

func TestSimpleChunkerDefaultsChunkSize(t *testing.T) {
	for _, chunkSize := range []int{0, -1} {
		t.Run(strconv.Itoa(chunkSize), func(t *testing.T) {
			chunkCh, _ := (&SimpleChunker{}).ChunkStream(strings.NewReader("abc"), ChunkOptions{ChunkSize: chunkSize})
			timeout := time.After(5 * time.Second)

			var chunks []Chunk
			for open := true; open; {
				select {
				case chunk, ok := <-chunkCh:
					if open = ok; !ok {
						break
					}
					if chunks = append(chunks, chunk); len(chunks) > 1 {
						t.Fatalf("expected one chunk, got %v", chunks)
					}
				case <-timeout:
					t.Fatal("chunker did not finish")
				}
			}
			if len(chunks) != 1 || chunks[0].Content != "abc" || chunks[0].Offset != 0 {
				t.Fatalf("expected one chunk \"abc\" at 0, got %v", chunks)
			}
		})
	}
}

type maxReadSizeReader struct {
	r    io.Reader
	size int
}

func (r maxReadSizeReader) Read(p []byte) (int, error) {
	if len(p) > r.size {
		p = p[:r.size]
	}
	return r.r.Read(p)
}

func TestSimpleChunkerUTF8Boundaries(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		chunkSize   int
		overlapSize int
		readSize    int
	}{
		{name: "two-byte runes", text: strings.Repeat("é", 1000), chunkSize: 7, overlapSize: 2},
		{name: "three-byte runes", text: strings.Repeat("日本", 1000), chunkSize: 7, overlapSize: 2},
		{name: "mixed rune widths", text: strings.Repeat("aé日🙂", 500), chunkSize: 13, overlapSize: 5},
		{name: "input equal to chunk size", text: "日本", chunkSize: 6, overlapSize: 2},
		{name: "emoji overlap lands inside first rune", text: "🙂🙂", chunkSize: 7, overlapSize: 2},
		{name: "emoji overlap repeated", text: strings.Repeat("🙂", 64), chunkSize: 7, overlapSize: 2},
		{name: "short read ending inside second emoji", text: "🙂🙂", chunkSize: 7, overlapSize: 2, readSize: 7},
		{name: "byte at a time reads", text: "🙂aé日🙂" + strings.Repeat("🙂é日", 20), chunkSize: 7, overlapSize: 2, readSize: 1},
		{name: "chunk size smaller than one rune", text: strings.Repeat("🙂", 16), chunkSize: 2, overlapSize: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var reader io.Reader = strings.NewReader(tt.text)
			if tt.readSize > 0 {
				reader = maxReadSizeReader{r: reader, size: tt.readSize}
			}
			chunkCh, _ := (&SimpleChunker{}).ChunkStream(reader, ChunkOptions{
				ChunkSize:   tt.chunkSize,
				OverlapSize: tt.overlapSize,
			})
			timeout := time.After(5 * time.Second)

			var chunks []Chunk
			for open := true; open; {
				select {
				case chunk, ok := <-chunkCh:
					if open = ok; !ok {
						break
					}
					chunks = append(chunks, chunk)
				case <-timeout:
					t.Fatal("chunker did not finish")
				}
			}

			if len(chunks) == 0 {
				t.Fatal("expected chunks, got none")
			}
			var rebuilt strings.Builder
			for i, chunk := range chunks {
				if !utf8.ValidString(chunk.Content) {
					t.Fatalf("chunk %d at offset %d is not valid UTF-8: %q", i, chunk.Offset, chunk.Content)
				}
				if chunk.Offset < 0 || chunk.Length != len(chunk.Content) || chunk.Offset+chunk.Length > len(tt.text) || tt.text[chunk.Offset:chunk.Offset+chunk.Length] != chunk.Content {
					t.Fatalf("chunk %d does not match input at offset %d length %d", i, chunk.Offset, chunk.Length)
				}
				nonOverlap := chunk.Length
				if i+1 < len(chunks) {
					nonOverlap = chunks[i+1].Offset - chunk.Offset
					if nonOverlap <= 0 {
						t.Fatalf("chunk %d does not advance: next offset %d, current offset %d", i, chunks[i+1].Offset, chunk.Offset)
					}
					if nonOverlap > chunk.Length {
						t.Fatalf("chunk %d leaves a gap before next chunk: offset %d, next offset %d", i, chunk.Offset+chunk.Length, chunks[i+1].Offset)
					}
					if chunks[i+1].Offset >= chunk.Offset+chunk.Length && utf8.RuneCountInString(chunk.Content) > 1 {
						t.Fatalf("chunk %d has no overlap with next chunk", i)
					}
				}
				rebuilt.WriteString(chunk.Content[:nonOverlap])
			}
			if rebuilt.String() != tt.text {
				t.Fatalf("non-overlapping parts do not reproduce input: got %d bytes, want %d", rebuilt.Len(), len(tt.text))
			}
			if last := chunks[len(chunks)-1]; last.Offset+last.Length != len(tt.text) {
				t.Fatalf("last chunk ends at byte %d, want %d", last.Offset+last.Length, len(tt.text))
			}
		})
	}
}
