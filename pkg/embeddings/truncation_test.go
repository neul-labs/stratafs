package embeddings

import (
	"strings"
	"testing"

	"github.com/sugarme/tokenizer"
	"github.com/sugarme/tokenizer/model/wordlevel"
	"github.com/sugarme/tokenizer/pretokenizer"
	"github.com/sugarme/tokenizer/processor"
)

// TestTokenizerTruncatesLongSingleSequence guards against the nil pointer
// panic in sugarme/tokenizer's LongestFirst truncation (issue #30). fastembed-go
// configures the tokenizer exactly like this (MaxLength 512, LongestFirst, BERT
// post-processing) and encodes every chunk as a single-sequence input through
// EncodeBatch. Older tokenizer versions dereferenced the nil pair encoding as
// soon as a chunk exceeded the window, and because EncodeBatch encodes in its
// own goroutines the panic took down the whole process.
func TestTokenizerTruncatesLongSingleSequence(t *testing.T) {
	const maxLength = 512

	vocab := map[string]int{"[UNK]": 0, "[CLS]": 1, "[SEP]": 2, "word": 3}
	model, err := wordlevel.New(vocab, "[UNK]")
	if err != nil {
		t.Fatalf("building word-level model: %v", err)
	}

	tk := tokenizer.NewTokenizer(model)
	tk.WithPreTokenizer(pretokenizer.NewWhitespace())
	tk.WithPostProcessor(processor.NewBertProcessing(
		processor.PostToken{Value: "[SEP]", Id: 2},
		processor.PostToken{Value: "[CLS]", Id: 1},
	))
	tk.WithTruncation(&tokenizer.TruncationParams{
		MaxLength: maxLength,
		Strategy:  tokenizer.LongestFirst,
		Stride:    0,
	})

	short := "word word word"
	long := strings.TrimSpace(strings.Repeat("word ", 4*maxLength))

	inputs := []tokenizer.EncodeInput{
		tokenizer.NewSingleEncodeInput(tokenizer.NewInputSequence(short)),
		tokenizer.NewSingleEncodeInput(tokenizer.NewInputSequence(long)),
	}

	encodings, err := tk.EncodeBatch(inputs, true)
	if err != nil {
		t.Fatalf("EncodeBatch: %v", err)
	}
	if len(encodings) != len(inputs) {
		t.Fatalf("got %d encodings, want %d", len(encodings), len(inputs))
	}

	if got := len(encodings[0].GetIds()); got != 5 {
		t.Errorf("short input: got %d ids, want 5 ([CLS] + 3 words + [SEP])", got)
	}

	ids := encodings[1].GetIds()
	if len(ids) != maxLength {
		t.Fatalf("long input: got %d ids, want it truncated to %d", len(ids), maxLength)
	}
	if ids[0] != 1 || ids[len(ids)-1] != 2 {
		t.Errorf("long input: want [CLS] ... [SEP] after truncation, got first=%d last=%d", ids[0], ids[len(ids)-1])
	}
}
