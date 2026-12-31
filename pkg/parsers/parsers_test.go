package parsers

import (
	"strings"
	"testing"
)

func TestHTMLParserExtractsVisibleText(t *testing.T) {
	parser := &HTMLParser{}
	for _, test := range []struct {
		name string
		html string
		want string
	}{
		{
			name: "named and numeric entities",
			html: "<p>Tom &amp; Jerry&nbsp;&#8217;s</p><!-- hidden -->",
			want: "Tom & Jerry ’s",
		},
		{
			name: "quoted greater-than signs stay inside attributes",
			html: `<p title="a > b" data-note='x > y &amp; z'>Tom &amp; Jerry</p>`,
			want: "Tom & Jerry",
		},
		{
			name: "escaped markup remains visible",
			html: "<p>&lt;strong&gt; &amp;lt;</p>",
			want: "<strong> &lt;",
		},
		{
			name: "multiline comments and hidden elements",
			html: "<p>before<!-- note >\n hidden -->after</p><NOSCRIPT class=\"fallback\">fallback</NOSCRIPT><script>hidden()</script><STYLE>hidden{}</STYLE><p>next</p>",
			want: "beforeafter next",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := parser.Parse(strings.NewReader(test.html))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got != test.want {
				t.Errorf("Parse = %q, want %q", got, test.want)
			}
		})
	}
}
