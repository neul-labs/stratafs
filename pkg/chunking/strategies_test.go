package chunking

import (
	"strconv"
	"strings"
	"testing"
	"time"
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
