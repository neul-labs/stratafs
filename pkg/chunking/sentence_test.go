package chunking

import (
	"strings"
	"testing"
)

func TestSentenceChunkerKeepsPunctuation(t *testing.T) {
	const text = "Is it on? Yes. Good!"

	chunks, err := (&SentenceChunker{}).Chunk(text, ChunkOptions{ChunkSize: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 || chunks[0].Content != text {
		t.Fatalf("got %#v, want one chunk containing %q", chunks, text)
	}
}

func TestSentenceChunkerKeepsPunctuationAtChunkBoundaries(t *testing.T) {
	chunks, err := (&SentenceChunker{}).Chunk("Wait... Yes?! Done.", ChunkOptions{ChunkSize: 10})
	if err != nil {
		t.Fatal(err)
	}

	wantEndings := []string{"Wait...", "Yes?!", "Done."}
	if len(chunks) != len(wantEndings) {
		t.Fatalf("got %d chunks, want %d: %#v", len(chunks), len(wantEndings), chunks)
	}
	for i, ending := range wantEndings {
		if !strings.HasSuffix(chunks[i].Content, ending) {
			t.Errorf("chunk %d = %q, want ending %q", i, chunks[i].Content, ending)
		}
	}
}
