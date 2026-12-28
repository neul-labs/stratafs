package parsers

import (
	"strings"
	"testing"
)

func TestIsTextContent(t *testing.T) {
	pseudoRandom := make([]byte, 1024)
	for i := range pseudoRandom {
		pseudoRandom[i] = byte(i*37 + 11)
	}

	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{name: "empty", data: []byte{}, want: true},
		{name: "ascii", data: []byte("Hello, world!\nPlain ASCII text.\t"), want: true},
		{name: "japanese", data: []byte("これは日本語のテキストです。東京は日本の首都です。"), want: true},
		{name: "greek", data: []byte("Αυτό είναι ένα ελληνικό κείμενο. Η Αθήνα είναι η πρωτεύουσα."), want: true},
		{name: "accented utf-8", data: []byte("café résumé naïve über señor façade"), want: true},
		{name: "mixed scripts", data: []byte("Hello こんにちは γειά σου café"), want: true},
		{name: "latin-1 fallback", data: []byte("caf\xe9 r\xe9sum\xe9 na\xefve \xfcber"), want: true},
		{name: "latin-1 control heavy", data: []byte("caf\xe9\x85\x86\x87\x88"), want: false},
		{name: "png header", data: []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R'}, want: false},
		{name: "pseudo-random bytes", data: pseudoRandom, want: false},
		{name: "control heavy", data: []byte("\x01\x02\x03\x04hello"), want: false},
		{name: "c1 control heavy", data: []byte("\u0085\u0086\u0087hello"), want: false},
		{name: "nul byte", data: []byte("hello\x00world"), want: false},
		{name: "exactly ten percent control", data: []byte("123456789\x01"), want: true},
		{name: "just above ten percent control", data: []byte("12345678\x01"), want: false},
		{name: "binary after sample", data: []byte(strings.Repeat("a", 8192) + "\x00\x00"), want: true},
		{name: "nul at end of sample", data: []byte(strings.Repeat("a", 8191) + "\x00" + strings.Repeat("a", 100)), want: false},
		{name: "multibyte rune crossing sample boundary", data: []byte(strings.Repeat("あ", 3000)), want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTextContent(tt.data); got != tt.want {
				t.Errorf("isTextContent() = %v, want %v", got, tt.want)
			}
		})
	}
}
