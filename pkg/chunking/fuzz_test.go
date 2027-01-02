package chunking

import "testing"

func FuzzChunkers(f *testing.F) {
	f.Add("Hello world. Bye!\n\nNext para é", 10, 2)
	factory := NewChunkerFactory()
	f.Fuzz(func(t *testing.T, text string, size, overlap int) {
		size = int(uint(size)%200) + 1
		overlap = int(uint(overlap) % uint(size))
		for _, name := range factory.AvailableStrategies() {
			c, err := factory.CreateChunker(name)
			if err != nil {
				t.Fatal(err)
			}
			o := c.DefaultOptions()
			o.ChunkSize, o.OverlapSize, o.MaxTokens = size, overlap, size
			c.Chunk(text, o) // errors are fine, panics and hangs aren't
		}
	})
}
