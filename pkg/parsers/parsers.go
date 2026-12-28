package parsers

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Parser interface defines the contract for file parsers
type Parser interface {
	// Parse reads and parses the content of a file
	Parse(content io.Reader) (string, error)
	// Supports checks if this parser can handle the given file extension
	Supports(extension string) bool
}

// FileParser wraps a parser with file path information for PDF parsing
type FileParser struct{}

// TextParser is a simple parser for plain text files
type TextParser struct{}

// Parse reads and returns the content of a text file
func (tp *TextParser) Parse(content io.Reader) (string, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return "", fmt.Errorf("failed to read content: %w", err)
	}

	// Validate that content is actually text (not binary)
	if !isTextContent(data) {
		return "", fmt.Errorf("file contains binary content")
	}

	return string(data), nil
}

// Supports checks if this parser can handle the given file extension
func (tp *TextParser) Supports(extension string) bool {
	supported := []string{".txt", ".md", ".markdown", ".rst", ".adoc", ".asciidoc", ".log", ".csv", ".tsv"}
	for _, ext := range supported {
		if ext == extension {
			return true
		}
	}
	return false
}

// HTMLParser handles HTML document parsing
type HTMLParser struct{}

// Parse extracts text content from HTML files
func (hp *HTMLParser) Parse(content io.Reader) (string, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return "", fmt.Errorf("failed to read HTML content: %w", err)
	}

	htmlStr := string(data)

	// Remove script and style content
	scriptRegex := regexp.MustCompile(`(?s)<script[^>]*>.*?</script>`)
	htmlStr = scriptRegex.ReplaceAllString(htmlStr, "")
	styleRegex := regexp.MustCompile(`(?s)<style[^>]*>.*?</style>`)
	htmlStr = styleRegex.ReplaceAllString(htmlStr, "")

	// Remove HTML tags
	tagRegex := regexp.MustCompile(`<[^>]*>`)
	htmlStr = tagRegex.ReplaceAllString(htmlStr, " ")

	// Clean up whitespace
	htmlStr = regexp.MustCompile(`\s+`).ReplaceAllString(htmlStr, " ")
	htmlStr = strings.TrimSpace(htmlStr)

	return htmlStr, nil
}

// Supports checks if this parser can handle HTML files
func (hp *HTMLParser) Supports(extension string) bool {
	return extension == ".html" || extension == ".htm"
}

// isTextContent checks if content appears to be text (not binary).
//
// It samples at most the first 8 KiB. Valid UTF-8, including non-ASCII
// text such as Japanese, Greek, or accented Latin, is accepted when
// control runes make up no more than 10% of the sample. Content that
// is not valid UTF-8 falls back to a Latin-1 byte check with the same
// 10% limit on control bytes, so legacy single-byte text is still
// accepted. Any NUL byte in the sample marks the content as binary.
func isTextContent(data []byte) bool {
	if len(data) == 0 {
		return true
	}

	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}

	for _, b := range sample {
		if b == 0 {
			return false
		}
	}

	utf8Sample := sample
	if !utf8.Valid(utf8Sample) && len(data) > len(sample) {
		// The sample may end in the middle of a multi-byte rune.
		for i := 1; i <= 3 && i < len(sample); i++ {
			if utf8.Valid(sample[:len(sample)-i]) {
				utf8Sample = sample[:len(sample)-i]
				break
			}
		}
	}

	if utf8.Valid(utf8Sample) {
		runes := 0
		control := 0
		for _, r := range string(utf8Sample) {
			runes++
			if isControlRune(r) {
				control++
			}
		}
		return control*10 <= runes
	}

	// Latin-1 fallback: bytes from 0xA0 up are printable characters,
	// while C0/C1 controls and DEL count against the limit.
	control := 0
	for _, b := range sample {
		if (b < 0x20 && b != '\n' && b != '\r' && b != '\t') || b == 0x7f || (b >= 0x80 && b <= 0x9f) {
			control++
		}
	}
	return control*10 <= len(sample)
}

func isControlRune(r rune) bool {
	return (r < 0x20 && r != '\n' && r != '\r' && r != '\t') || r == 0x7f || (r >= 0x80 && r <= 0x9f)
}

// GetParser returns the appropriate parser for a given file (deprecated - use registry)
func GetParser(filename string) Parser {
	// Use the new registry system
	return GlobalRegistry.GetParser(filename)
}

// Note: Legacy DOC format (.doc) is not supported due to complexity of the binary format.
// Modern DOCX format is supported via ZIP-based XML parsing.
// For DOC support, external tools like 'wv' or 'antiword' would be required.
