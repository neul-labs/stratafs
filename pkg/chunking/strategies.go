package chunking

import (
	"bufio"
	"bytes"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// SimpleChunker implements basic fixed-size chunking with overlap
type SimpleChunker struct{}

func (c *SimpleChunker) Name() string {
	return "simple"
}

func (c *SimpleChunker) Description() string {
	return "Fixed-size chunking with configurable overlap"
}

func (c *SimpleChunker) DefaultOptions() ChunkOptions {
	return ChunkOptions{
		ChunkSize:   1000,
		OverlapSize: 100,
		Strategy:    "simple",
	}
}

// ChunkStream streams chunks from reader with fixed size and overlap
func (c *SimpleChunker) ChunkStream(reader io.Reader, options ChunkOptions) (<-chan Chunk, <-chan error) {
	chunkCh := make(chan Chunk, 10)
	errCh := make(chan error, 1)

	if options.ChunkSize <= 0 {
		options.ChunkSize = c.DefaultOptions().ChunkSize
	}

	go func() {
		defer close(chunkCh)
		defer close(errCh)

		buffer := make([]byte, 0, options.ChunkSize*2)
		readBuffer := make([]byte, 8192) // 8KB read buffer
		globalOffset := 0
		chunkIndex := 0

		for {
			n, err := reader.Read(readBuffer)
			if n > 0 {
				buffer = append(buffer, readBuffer[:n]...)
			}

			// Process complete chunks
			for len(buffer) >= options.ChunkSize {
				chunkSize := options.ChunkSize
				for chunkSize > 0 && !runeBoundaryAt(buffer, chunkSize) {
					chunkSize--
				}
				if chunkSize == 0 {
					if !utf8.FullRune(buffer) {
						break
					}
					_, chunkSize = utf8.DecodeRune(buffer)
				}

				chunk := Chunk{
					Content: string(buffer[:chunkSize]),
					Offset:  globalOffset,
					Length:  chunkSize,
					Index:   chunkIndex,
				}

				select {
				case chunkCh <- chunk:
				case <-errCh:
					return
				}

				// Move buffer with overlap, starting the next chunk on a rune boundary
				overlap := clampOverlap(options.OverlapSize, chunkSize)
				moveSize := chunkSize - overlap
				for moveSize > 0 && !runeBoundaryAt(buffer, moveSize) {
					moveSize--
				}
				if moveSize == 0 {
					moveSize = chunkSize - overlap
					for moveSize < chunkSize && !runeBoundaryAt(buffer, moveSize) {
						moveSize++
					}
				}
				copy(buffer, buffer[moveSize:])
				buffer = buffer[:len(buffer)-moveSize]
				globalOffset += moveSize
				chunkIndex++
			}

			if err == io.EOF {
				// Process remaining buffer
				if len(buffer) > 0 {
					chunk := Chunk{
						Content: string(buffer),
						Offset:  globalOffset,
						Length:  len(buffer),
						Index:   chunkIndex,
					}
					chunkCh <- chunk
				}
				break
			} else if err != nil {
				errCh <- err
				return
			}
		}
	}()

	return chunkCh, errCh
}

// runeBoundaryAt reports whether i is a rune boundary in b, given that b starts
// on one. An index at len(b) requires b to end on a complete rune.
func runeBoundaryAt(b []byte, i int) bool {
	if i <= 0 {
		return true
	}
	if i < len(b) {
		return utf8.RuneStart(b[i])
	}
	return utf8.Valid(b)
}

// clampOverlap returns an overlap that is always smaller than chunkSize, so that
// each chunk starts after the previous one.
func clampOverlap(overlapSize, chunkSize int) int {
	if overlapSize >= chunkSize {
		return chunkSize / 2
	}
	if overlapSize < 0 {
		return 0
	}
	return overlapSize
}

// Chunk implements non-streaming version for small text
func (c *SimpleChunker) Chunk(text string, options ChunkOptions) ([]Chunk, error) {
	reader := strings.NewReader(text)
	chunkCh, errCh := c.ChunkStream(reader, options)

	var chunks []Chunk
	for chunk := range chunkCh {
		chunks = append(chunks, chunk)
	}

	// Check for errors
	select {
	case err := <-errCh:
		if err != nil {
			return nil, err
		}
	default:
	}

	return chunks, nil
}

// SeparatorChunker implements chunking by separator (lines, paragraphs, etc.)
type SeparatorChunker struct{}

func (c *SeparatorChunker) Name() string {
	return "separator"
}

func (c *SeparatorChunker) Description() string {
	return "Chunking by separator with size limits and overlap"
}

func (c *SeparatorChunker) DefaultOptions() ChunkOptions {
	return ChunkOptions{
		ChunkSize:   1000,
		OverlapSize: 100,
		Strategy:    "separator",
		Separator:   "\n",
	}
}

func (c *SeparatorChunker) ChunkStream(reader io.Reader, options ChunkOptions) (<-chan Chunk, <-chan error) {
	chunkCh := make(chan Chunk, 10)
	errCh := make(chan error, 1)

	go func() {
		defer close(chunkCh)
		defer close(errCh)

		separator := options.Separator
		if separator == "" {
			separator = "\n"
		}
		scanner := bufio.NewScanner(reader)
		scanner.Split(c.createSeparatorSplitter(separator))

		var current strings.Builder
		offset, index := 0, 0
		emit := func() {
			content := strings.TrimSuffix(current.String(), separator)
			if separator == "\n" {
				content = strings.TrimSuffix(content, "\r")
			}
			chunkCh <- Chunk{Content: content, Offset: offset, Length: len(content), Index: index}
			index++
		}
		for scanner.Scan() {
			line := scanner.Text()
			if current.Len() > 0 && current.Len()+len(line) > options.ChunkSize {
				emit()
				// Keep only whole trailing lines that fit alongside the next line.
				// Drop at least one line so the next offset always advances.
				rest := current.String()
				for len(rest) > 0 {
					_, rest, _ = strings.Cut(rest, separator)
					if len(rest) <= options.OverlapSize && len(rest)+len(line) <= options.ChunkSize {
						break
					}
				}
				offset += current.Len() - len(rest)
				current.Reset()
				current.WriteString(rest)
			}
			current.WriteString(line)
			current.WriteString(separator)
		}
		if current.Len() > 0 {
			emit()
		}

		if err := scanner.Err(); err != nil {
			errCh <- err
		}
	}()

	return chunkCh, errCh
}

func (c *SeparatorChunker) createSeparatorSplitter(separator string) bufio.SplitFunc {
	sepBytes := []byte(separator)
	return func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		if atEOF && len(data) == 0 {
			return 0, nil, nil
		}

		if i := bytes.Index(data, sepBytes); i >= 0 {
			return i + len(sepBytes), data[0:i], nil
		}

		// If at EOF, return remaining data
		if atEOF {
			return len(data), data, nil
		}

		// Request more data
		return 0, nil, nil
	}
}

func (c *SeparatorChunker) Chunk(text string, options ChunkOptions) ([]Chunk, error) {
	reader := strings.NewReader(text)
	chunkCh, errCh := c.ChunkStream(reader, options)

	var chunks []Chunk
	for chunk := range chunkCh {
		chunks = append(chunks, chunk)
	}

	select {
	case err := <-errCh:
		if err != nil {
			return nil, err
		}
	default:
	}

	return chunks, nil
}

var sentenceBoundary = regexp.MustCompile(`([.!?]+)\s+`)

// SentenceChunker implements sentence-aware chunking.
type SentenceChunker struct{}

func (c *SentenceChunker) Name() string {
	return "sentence"
}

func (c *SentenceChunker) Description() string {
	return "Sentence-aware chunking with natural boundaries"
}

func (c *SentenceChunker) DefaultOptions() ChunkOptions {
	return ChunkOptions{
		ChunkSize:   1000,
		OverlapSize: 100,
		Strategy:    "sentence",
	}
}

func (c *SentenceChunker) ChunkStream(reader io.Reader, options ChunkOptions) (<-chan Chunk, <-chan error) {
	chunkCh := make(chan Chunk, 10)
	errCh := make(chan error, 1)

	go func() {
		defer close(chunkCh)
		defer close(errCh)

		// Read all content first (could be optimized for very large files)
		content, err := io.ReadAll(reader)
		if err != nil {
			errCh <- err
			return
		}

		text := string(content)
		var sentences []string
		start := 0
		for _, boundary := range sentenceBoundary.FindAllStringSubmatchIndex(text, -1) {
			sentences = append(sentences, text[start:boundary[3]])
			start = boundary[1]
		}
		sentences = append(sentences, text[start:])
		for _, chunk := range groupParts(text, sentences, options.ChunkSize, options.OverlapSize) {
			chunkCh <- chunk
		}
	}()

	return chunkCh, errCh
}

func (c *SentenceChunker) Chunk(text string, options ChunkOptions) ([]Chunk, error) {
	reader := strings.NewReader(text)
	chunkCh, errCh := c.ChunkStream(reader, options)

	var chunks []Chunk
	for chunk := range chunkCh {
		chunks = append(chunks, chunk)
	}

	select {
	case err := <-errCh:
		if err != nil {
			return nil, err
		}
	default:
	}

	return chunks, nil
}

// TokenChunker implements token-aware chunking (placeholder for future implementation)
type TokenChunker struct{}

func (c *TokenChunker) Name() string {
	return "token"
}

func (c *TokenChunker) Description() string {
	return "Token-aware chunking respecting token boundaries"
}

func (c *TokenChunker) DefaultOptions() ChunkOptions {
	return ChunkOptions{
		ChunkSize:   1000,
		OverlapSize: 100,
		Strategy:    "token",
		MaxTokens:   256, // Default token limit
	}
}

func (c *TokenChunker) ChunkStream(reader io.Reader, options ChunkOptions) (<-chan Chunk, <-chan error) {
	chunkCh := make(chan Chunk, 10)
	errCh := make(chan error, 1)

	go func() {
		defer close(chunkCh)
		defer close(errCh)

		content, err := io.ReadAll(reader)
		if err != nil {
			errCh <- err
			return
		}

		text := string(content)
		chunks, err := c.chunkByTokens(text, options)
		if err != nil {
			errCh <- err
			return
		}

		for _, chunk := range chunks {
			select {
			case chunkCh <- chunk:
			case <-errCh:
				return
			}
		}
	}()

	return chunkCh, errCh
}

func (c *TokenChunker) Chunk(text string, options ChunkOptions) ([]Chunk, error) {
	return c.chunkByTokens(text, options)
}

// chunkByTokens splits text respecting approximate token boundaries
// Uses word-based estimation: ~0.75 tokens per word for English text
func (c *TokenChunker) chunkByTokens(text string, options ChunkOptions) ([]Chunk, error) {
	maxTokens := options.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 256 // Default token limit
	}

	// Approximate characters per token (avg ~4 chars/token for English)
	charsPerToken := 4
	maxChars := maxTokens * charsPerToken
	overlapChars := (options.OverlapSize * charsPerToken) / 10 // ~10% overlap in token terms

	words := strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	return groupParts(text, words, maxChars, overlapChars), nil
}

// groupParts slices the source instead of joining words or sentences with
// invented spaces. Keep whole parts in the overlap and always advance.
func groupParts(text string, parts []string, limit, overlap int) []Chunk {
	var chunks []Chunk
	var starts []int
	end := 0
	emit := func() {
		start := starts[0]
		chunks = append(chunks, Chunk{
			Content: strings.Clone(text[start:end]),
			Offset:  start,
			Length:  end - start,
			Index:   len(chunks),
		})
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		start := end + strings.Index(text[end:], part)
		nextEnd := start + len(part)
		if len(starts) > 0 && nextEnd-starts[0] > limit {
			emit()
			starts = starts[1:]
			for len(starts) > 0 && (end-starts[0] > overlap || nextEnd-starts[0] > limit) {
				starts = starts[1:]
			}
		}
		starts = append(starts, start)
		end = nextEnd
	}
	if len(starts) > 0 {
		emit()
	}
	return chunks
}
