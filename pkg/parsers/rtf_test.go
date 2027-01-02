package parsers // match the other files in this folder

import "testing"

func TestRTF(t *testing.T) {
	in := `{\rtf1\ansi{\fonttbl{\f0 Times New Roman;}}{\colortbl;\red0\green0\blue0;}\li-360 caf\'e9\par}`
	if got := (&RTFParser{}).extractTextFromRTF(in); got != "café" {
		t.Fatalf("got %q", got)
	}
}

func TestRTFUnicode(t *testing.T) {
	for in, want := range map[string]string{
		`{\rtf1{\info\u-10179?}\u233?}`: "é",
		`{\rtf1\u-10179?\u233?}`:        "é",
		`{\rtf1\u-10179?\u-8704?}`:      "😀",
	} {
		if got := (&RTFParser{}).extractTextFromRTF(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func FuzzRTF(f *testing.F) {
	f.Add(`{\rtf1 caf\'e9\par}`)
	f.Fuzz(func(t *testing.T, s string) {
		(&RTFParser{}).extractTextFromRTF(s)
	})
}
