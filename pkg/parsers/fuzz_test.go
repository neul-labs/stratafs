package parsers

import (
	"archive/zip"
	"bytes"
	"testing"
)

func fuzzParser(f *testing.F, p Parser, seeds ...string) {
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		p.Parse(bytes.NewReader(b)) // errors are fine, panics aren't
	})
}

func FuzzText(f *testing.F) { fuzzParser(f, &TextParser{}, "hello\nworld") }
func FuzzHTML(f *testing.F) { fuzzParser(f, &HTMLParser{}, "<p>hi &amp; bye</p><script>x") }
func FuzzCSV(f *testing.F)  { fuzzParser(f, NewCSVAdvancedParser(','), "a,b\n\"c,d") }
func FuzzTSV(f *testing.F)  { fuzzParser(f, NewTSVParser(), "a\tb\nc") }

func FuzzXLSX(f *testing.F) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"xl/sharedStrings.xml":     "<sst><si><t>a</t></si></sst>",
		"xl/worksheets/sheet1.xml": "<worksheet><v>0</v></worksheet>",
	} {
		e, _ := w.Create(name)
		e.Write([]byte(body))
	}
	w.Close()
	fuzzParser(f, NewSpreadsheetParser("x.xlsx"), buf.String())
}
