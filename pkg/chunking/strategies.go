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
				if chunkSize > len(buffer) {
					chunkSize = len(buffer)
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

				// Move buffer with overlap
				overlapSize := options.OverlapSize
				if overlapSize > chunkSize {
					overlapSize = chunkSize
				}

				moveSize := chunkSize - overlapSize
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

	separator := options.Separator
	if separator == "" {
		separator = "\n"
	}
	chunkSize := options.ChunkSize
	if chunkSize <= 0 {
		chunkSize = c.DefaultOptions().ChunkSize
	}

	go func() {
		defer close(chunkCh)
		defer close(errCh)

		scanner := bufio.NewScanner(reader)
		var lastPartial bool
		scanner.Split(c.createSeparatorSplitter(separator, chunkSize, &lastPartial))
		// The splitter never returns a token longer than chunkSize, but it
		// needs to look one separator past that to decide where to cut.
		maxToken := chunkSize + len(separator) + utf8.UTFMax
		initial := 64 * 1024
		if initial > maxToken {
			initial = maxToken
		}
		scanner.Buffer(make([]byte, 0, initial), maxToken)

		// overlap holds the most recent pieces exactly as they appear in the
		// input (separator included when the piece ended in one), so it can
		// be replayed at the start of the next chunk.
		var currentChunk strings.Builder
		var overlap []string
		overlapLen := 0
		fresh := 0 // bytes in currentChunk that are not replayed overlap
		globalOffset := 0
		chunkIndex := 0

		emit := func() bool {
			chunk := Chunk{
				Content: strings.TrimSuffix(currentChunk.String(), separator),
				Offset:  globalOffset,
				Length:  currentChunk.Len(),
				Index:   chunkIndex,
			}
			select {
			case chunkCh <- chunk:
			case <-errCh:
				return false
			}
			// Keep at most OverlapSize bytes of overlap, and always less
			// than the chunk itself, so every chunk starts past the last.
			limit := options.OverlapSize
			if limit >= chunk.Length {
				limit = chunk.Length - 1
			}
			for len(overlap) > 1 && overlapLen > limit {
				overlapLen -= len(overlap[0])
				overlap = overlap[1:]
			}
			if len(overlap) == 1 && overlapLen > limit {
				overlap[0] = tailAtRuneBoundary(overlap[0], limit)
				overlapLen = len(overlap[0])
			}
			globalOffset += chunk.Length - overlapLen
			chunkIndex++
			return true
		}

		for scanner.Scan() {
			// raw is the piece exactly as it appears in the input. A partial
			// piece is a cut through a segment longer than chunkSize.
			partial := lastPartial
			raw := scanner.Text()
			if !partial {
				raw += separator
			}

			// Emit the current chunk if this piece would push it past the
			// size limit, unless it only holds overlap from the last chunk.
			if fresh > 0 && currentChunk.Len()+len(raw) > chunkSize {
				if !emit() {
					return
				}
				currentChunk.Reset()
				for _, o := range overlap {
					currentChunk.WriteString(o)
				}
				fresh = 0
			}

			currentChunk.WriteString(raw)
			fresh += len(raw)

			// Maintain overlap buffer
			overlap = append(overlap, raw)
			overlapLen += len(raw)
			if len(overlap) > 10 { // Limit overlap buffer
				overlapLen -= len(overlap[0])
				overlap = overlap[1:]
			}
		}

		// Emit final chunk
		if fresh > 0 {
			chunk := Chunk{
				Content: strings.TrimSuffix(currentChunk.String(), separator),
				Offset:  globalOffset,
				Length:  currentChunk.Len(),
				Index:   chunkIndex,
			}
			chunkCh <- chunk
		}

		if err := scanner.Err(); err != nil {
			errCh <- err
		}
	}()

	return chunkCh, errCh
}

// tailAtRuneBoundary returns at most n trailing bytes of s without splitting
// a UTF-8 sequence.
func tailAtRuneBoundary(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if n >= len(s) {
		return s
	}
	start := len(s) - n
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[start:]
}

// createSeparatorSplitter splits on separator. A segment longer than
// maxPiece bytes is returned in maxPiece-sized pieces (cut on a UTF-8
// boundary) with *partial set, so a single huge line such as minified JSON
// is chunked instead of failing the scanner with "token too long".
func (c *SeparatorChunker) createSeparatorSplitter(separator string, maxPiece int, partial *bool) bufio.SplitFunc {
	sepBytes := []byte(separator)
	return func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		if atEOF && len(data) == 0 {
			return 0, nil, nil
		}

		i := bytes.Index(data, sepBytes)
		if i >= 0 && i <= maxPiece {
			*partial = false
			return i + len(sepBytes), data[:i], nil
		}

		// No separator within maxPiece bytes: cut a piece once enough data
		// is buffered to be sure, or at EOF if the rest is still too long.
		if len(data) > maxPiece && (atEOF || i >= 0 || len(data) >= maxPiece+len(sepBytes)) {
			n := maxPiece
			for n > 0 && !utf8.RuneStart(data[n]) {
				n--
			}
			if n == 0 {
				n = maxPiece
			}
			*partial = true
			return n, data[:n], nil
		}

		// If at EOF, return remaining data
		if atEOF {
			*partial = false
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
		boundaries := sentenceBoundary.FindAllStringSubmatchIndex(text, -1)
		sentences := make([]string, 0, len(boundaries)+1)
		start := 0
		for _, boundary := range boundaries {
			// Keep the punctuation in the sentence and skip the following whitespace.
			sentences = append(sentences, text[start:boundary[3]])
			start = boundary[1]
		}
		sentences = append(sentences, text[start:])

		var currentChunk strings.Builder
		var overlapSentences []string
		globalOffset := 0
		chunkIndex := 0

		for _, sentence := range sentences {
			sentence = strings.TrimSpace(sentence)
			if sentence == "" {
				continue
			}

			// Check if adding this sentence would exceed chunk size
			if currentChunk.Len() > 0 && currentChunk.Len()+len(sentence)+1 > options.ChunkSize {
				// Emit current chunk
				chunk := Chunk{
					Content: strings.TrimSpace(currentChunk.String()),
					Offset:  globalOffset,
					Length:  currentChunk.Len(),
					Index:   chunkIndex,
				}

				select {
				case chunkCh <- chunk:
				case <-errCh:
					return
				}

				// Start new chunk with overlap
				currentChunk.Reset()
				for _, overlapSentence := range overlapSentences {
					if currentChunk.Len() > 0 {
						currentChunk.WriteString(" ")
					}
					currentChunk.WriteString(overlapSentence)
				}

				if currentChunk.Len() > 0 {
					globalOffset += chunk.Length - currentChunk.Len()
				} else {
					globalOffset += chunk.Length
				}
				chunkIndex++
			}

			// Add sentence to current chunk
			if currentChunk.Len() > 0 {
				currentChunk.WriteString(" ")
			}
			currentChunk.WriteString(sentence)

			// Maintain overlap buffer
			overlapSentences = append(overlapSentences, sentence)
			if len(overlapSentences) > 3 { // Keep last 3 sentences for overlap
				overlapSentences = overlapSentences[1:]
			}
		}

		// Emit final chunk
		if currentChunk.Len() > 0 {
			chunk := Chunk{
				Content: strings.TrimSpace(currentChunk.String()),
				Offset:  globalOffset,
				Length:  currentChunk.Len(),
				Index:   chunkIndex,
			}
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

	words := c.tokenize(text)
	if len(words) == 0 {
		return nil, nil
	}

	var chunks []Chunk
	var currentChunk strings.Builder
	var overlapBuffer []string
	globalOffset := 0
	chunkIndex := 0

	for _, word := range words {
		wordWithSpace := word + " "

		// Check if adding this word would exceed the token limit
		if currentChunk.Len() > 0 && currentChunk.Len()+len(wordWithSpace) > maxChars {
			// Emit current chunk
			chunk := Chunk{
				Content: strings.TrimSpace(currentChunk.String()),
				Offset:  globalOffset,
				Length:  currentChunk.Len(),
				Index:   chunkIndex,
			}
			chunks = append(chunks, chunk)

			// Start new chunk with overlap
			currentChunk.Reset()
			for _, overlapWord := range overlapBuffer {
				currentChunk.WriteString(overlapWord)
				currentChunk.WriteString(" ")
			}

			if currentChunk.Len() > 0 {
				globalOffset += chunk.Length - currentChunk.Len()
			} else {
				globalOffset += chunk.Length
			}
			chunkIndex++
		}

		currentChunk.WriteString(wordWithSpace)

		// Maintain overlap buffer
		overlapBuffer = append(overlapBuffer, word)
		overlapSize := 0
		for _, w := range overlapBuffer {
			overlapSize += len(w) + 1
		}
		for overlapSize > overlapChars && len(overlapBuffer) > 1 {
			overlapSize -= len(overlapBuffer[0]) + 1
			overlapBuffer = overlapBuffer[1:]
		}
	}

	// Emit final chunk
	if currentChunk.Len() > 0 {
		chunk := Chunk{
			Content: strings.TrimSpace(currentChunk.String()),
			Offset:  globalOffset,
			Length:  currentChunk.Len(),
			Index:   chunkIndex,
		}
		chunks = append(chunks, chunk)
	}

	return chunks, nil
}

// tokenize splits text into words/tokens
func (c *TokenChunker) tokenize(text string) []string {
	// Split on whitespace and punctuation boundaries
	var words []string
	var current strings.Builder

	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if current.Len() > 0 {
				words = append(words, current.String())
				current.Reset()
			}
		} else {
			current.WriteRune(r)
		}
	}

	if current.Len() > 0 {
		words = append(words, current.String())
	}

	return words
}
