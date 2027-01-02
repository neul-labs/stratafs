package chunking

import (
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func TestChunkSourceRanges(t *testing.T) {
	// Offsets and lengths are bytes in the source, including internal whitespace.
	type span struct{ start, end int }
	for _, tc := range []struct {
		strategy, name, text string
		options              ChunkOptions
		want                 []span
	}{
		{"simple", "multiple", "abcdefghij", ChunkOptions{ChunkSize: 4}, []span{{0, 4}, {4, 8}, {8, 10}}},
		{"simple", "overlap", "abcdefgh", ChunkOptions{ChunkSize: 4, OverlapSize: 1}, []span{{0, 4}, {3, 7}, {6, 8}}},
		{"separator", "multiple", "a\nb\nc\nd", ChunkOptions{ChunkSize: 4, Separator: "\n"}, []span{{0, 3}, {4, 7}}},
		{"separator", "overlap", "a\nb\nc", ChunkOptions{ChunkSize: 4, Separator: "\n", OverlapSize: 2}, []span{{0, 3}, {2, 5}}},
		{"separator", "custom", "é::ab::cd", ChunkOptions{ChunkSize: 4, Separator: "::"}, []span{{0, 2}, {4, 6}, {8, 10}}},
		{"separator", "CRLF", "a\r\nb\r\nc", ChunkOptions{ChunkSize: 4, Separator: "\n"}, []span{{0, 1}, {3, 7}}},
		{"sentence", "spaces", "  Hi!\n  Go.  ", ChunkOptions{ChunkSize: 12}, []span{{2, 11}}},
		{"token", "unicode", "  é  東京 ", ChunkOptions{MaxTokens: 2}, []span{{2, 4}, {6, 12}}},
		{"sentence", "multiple", "Hi!  Go. Up?", ChunkOptions{ChunkSize: 5}, []span{{0, 3}, {5, 8}, {9, 12}}},
		{"sentence", "overlap", "Go. Up! On?", ChunkOptions{ChunkSize: 7, OverlapSize: 3}, []span{{0, 7}, {4, 11}}},
		{"token", "multiple", "one\ttwo  tri", ChunkOptions{ChunkSize: 8, MaxTokens: 2}, []span{{0, 7}, {9, 12}}},
		{"token", "overlap", "one two tri", ChunkOptions{ChunkSize: 8, MaxTokens: 2, OverlapSize: 8}, []span{{0, 7}, {4, 11}}},
	} {
		t.Run(tc.strategy+"/"+tc.name, func(t *testing.T) {
			chunker, err := NewChunkerFactory().CreateChunker(tc.strategy)
			if err != nil {
				t.Fatal(err)
			}
			var want []Chunk
			for i, s := range tc.want {
				want = append(want, Chunk{Index: i, Offset: s.start, Length: s.end - s.start, Content: tc.text[s.start:s.end]})
			}
			checkChunks(t, chunker, tc.text, tc.options, want)
		})
	}
}

func TestChunkerFactoryAndShortInputs(t *testing.T) {
	factory := NewChunkerFactory()
	if _, err := factory.CreateChunker("missing"); err == nil {
		t.Fatal("expected an unknown strategy error")
	}
	for _, name := range []string{"simple", "separator", "sentence", "token"} {
		t.Run(name, func(t *testing.T) {
			c, err := factory.CreateChunker(name)
			if err != nil {
				t.Fatal(err)
			}
			if c.Name() != name {
				t.Fatalf("got %s, want %s", c.Name(), name)
			}
			checkChunks(t, c, "", c.DefaultOptions(), nil)
			const text = "café"
			checkChunks(t, c, text, c.DefaultOptions(), []Chunk{{Content: text, Length: len(text)}})
		})
	}
}

func checkChunks(t *testing.T, c Chunker, text string, opts ChunkOptions, want []Chunk) {
	t.Helper()
	got, err := c.Chunk(text, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Chunk = %#v, want %#v", got, want)
	}
	chunks, errs := c.ChunkStream(iotest.OneByteReader(strings.NewReader(text)), opts)
	var streamed []Chunk
	for chunk := range chunks {
		streamed = append(streamed, chunk)
	}
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(streamed, got) {
		t.Errorf("ChunkStream = %#v, Chunk = %#v", streamed, got)
	}
}

func TestStrategyForFileType(t *testing.T) {
	service := NewChunkingService()
	for _, tt := range []struct{ extensions, want string }{
		{"markdown md", "separator"},
		{"code go py js ts java cpp c", "separator"},
		{"pdf docx txt", "sentence"},
		{"csv xlsx json", "separator"},
		{"unknown", "simple"},
	} {
		for _, ext := range strings.Fields(tt.extensions) {
			if got := service.selectStrategyForFileType(ext); got != tt.want {
				t.Errorf("%q: got %s, want %s", ext, got, tt.want)
			}
		}
	}
}
