package chunking

import (
	"bufio"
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

		scanner := bufio.NewScanner(reader)

		// Set custom split function based on separator
		if options.Separator == "\n" {
			scanner.Split(bufio.ScanLines)
		} else {
			scanner.Split(c.createSeparatorSplitter(options.Separator))
		}

		var currentChunk strings.Builder
		var overlapLines []string
		globalOffset := 0
		chunkIndex := 0

		for scanner.Scan() {
			line := scanner.Text()
			lineWithSep := line + options.Separator

			// Check if adding this line would exceed chunk size
			if currentChunk.Len() > 0 && currentChunk.Len()+len(lineWithSep) > options.ChunkSize {
				// Emit current chunk
				chunk := Chunk{
					Content: strings.TrimSuffix(currentChunk.String(), options.Separator),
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
				for _, overlapLine := range overlapLines {
					currentChunk.WriteString(overlapLine)
					currentChunk.WriteString(options.Separator)
				}

				globalOffset += chunk.Length - len(strings.Join(overlapLines, options.Separator))
				chunkIndex++
			}

			// Add line to current chunk
			currentChunk.WriteString(lineWithSep)

			// Maintain overlap buffer
			overlapLines = append(overlapLines, line)
			if len(overlapLines) > 10 { // Limit overlap buffer
				overlapLines = overlapLines[1:]
			}
		}

		// Emit final chunk
		if currentChunk.Len() > 0 {
			chunk := Chunk{
				Content: strings.TrimSuffix(currentChunk.String(), options.Separator),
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

func (c *SeparatorChunker) createSeparatorSplitter(separator string) bufio.SplitFunc {
	return func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		if atEOF && len(data) == 0 {
			return 0, nil, nil
		}

		// Find separator
		sepBytes := []byte(separator)
		if i := strings.Index(string(data), separator); i >= 0 {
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
