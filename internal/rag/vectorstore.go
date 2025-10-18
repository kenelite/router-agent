package rag

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Document represents a chunked document with metadata
type Document struct {
	ID        string                 `json:"id"`
	Content   string                 `json:"content"`
	Metadata  map[string]interface{} `json:"metadata"`
	Embedding []float32              `json:"embedding"`
}

// VectorStore provides simple in-memory vector search
type VectorStore struct {
	documents []Document
}

// NewVectorStore creates a new vector store
func NewVectorStore() *VectorStore {
	return &VectorStore{
		documents: make([]Document, 0),
	}
}

// AddDocument adds a document with its embedding to the store
func (vs *VectorStore) AddDocument(doc Document) {
	vs.documents = append(vs.documents, doc)
}

// Search finds the most similar documents using cosine similarity
func (vs *VectorStore) Search(queryEmbedding []float32, topK int) []Document {
	if len(vs.documents) == 0 {
		return []Document{}
	}

	type scoredDoc struct {
		doc   Document
		score float32
	}

	scoredDocs := make([]scoredDoc, len(vs.documents))
	for i, doc := range vs.documents {
		score := cosineSimilarity(queryEmbedding, doc.Embedding)
		scoredDocs[i] = scoredDoc{doc: doc, score: score}
	}

	// Sort by similarity score (descending)
	sort.Slice(scoredDocs, func(i, j int) bool {
		return scoredDocs[i].score > scoredDocs[j].score
	})

	// Return top K results
	if topK > len(scoredDocs) {
		topK = len(scoredDocs)
	}

	results := make([]Document, topK)
	for i := 0; i < topK; i++ {
		results[i] = scoredDocs[i].doc
	}

	return results
}

// cosineSimilarity calculates cosine similarity between two vectors
func cosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}

	var dotProduct, normA, normB float32
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (float32(math.Sqrt(float64(normA))) * float32(math.Sqrt(float64(normB))))
}

// DocumentChunker splits text into overlapping chunks
type DocumentChunker struct {
	ChunkSize   int
	OverlapSize int
}

// NewDocumentChunker creates a new document chunker
func NewDocumentChunker(chunkSize, overlapSize int) *DocumentChunker {
	return &DocumentChunker{
		ChunkSize:   chunkSize,
		OverlapSize: overlapSize,
	}
}

// ChunkText splits text into overlapping chunks
func (dc *DocumentChunker) ChunkText(text string) []string {
	if len(text) <= dc.ChunkSize {
		return []string{text}
	}

	var chunks []string
	start := 0

	for start < len(text) {
		end := start + dc.ChunkSize
		if end > len(text) {
			end = len(text)
		}

		chunk := text[start:end]
		chunks = append(chunks, chunk)

		if end >= len(text) {
			break
		}

		// Move start position with overlap
		start = end - dc.OverlapSize
		if start < 0 {
			start = 0
		}
	}

	return chunks
}

// ChunkDocument splits a document into multiple chunks
func (dc *DocumentChunker) ChunkDocument(content string, metadata map[string]interface{}) []Document {
	chunks := dc.ChunkText(content)
	documents := make([]Document, len(chunks))

	for i, chunk := range chunks {
		docMetadata := make(map[string]interface{})
		// Copy original metadata
		for k, v := range metadata {
			docMetadata[k] = v
		}
		// Add chunk-specific metadata
		docMetadata["chunk_index"] = i
		docMetadata["total_chunks"] = len(chunks)

		documents[i] = Document{
			ID:       generateChunkID(metadata, i),
			Content:  chunk,
			Metadata: docMetadata,
		}
	}

	return documents
}

// generateChunkID creates a unique ID for a chunk
func generateChunkID(metadata map[string]interface{}, chunkIndex int) string {
	var parts []string

	if source, ok := metadata["source"].(string); ok {
		parts = append(parts, source)
	}
	if title, ok := metadata["title"].(string); ok {
		parts = append(parts, title)
	}

	if len(parts) == 0 {
		parts = append(parts, "unknown")
	}

	// Add chunk index
	parts = append(parts, fmt.Sprintf("chunk_%d", chunkIndex))

	return strings.Join(parts, "_")
}

// TextPreprocessor cleans and prepares text for chunking
type TextPreprocessor struct{}

// NewTextPreprocessor creates a new text preprocessor
func NewTextPreprocessor() *TextPreprocessor {
	return &TextPreprocessor{}
}

// Preprocess cleans text by removing extra whitespace and normalizing
func (tp *TextPreprocessor) Preprocess(text string) string {
	// Remove extra whitespace
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "\n\n\n", "\n\n")
	text = strings.ReplaceAll(text, "  ", " ")

	return text
}

// ExtractMetadata extracts metadata from document content
func (tp *TextPreprocessor) ExtractMetadata(content string) map[string]interface{} {
	metadata := make(map[string]interface{})

	// Extract title (first line if it looks like a title)
	lines := strings.Split(content, "\n")
	if len(lines) > 0 {
		firstLine := strings.TrimSpace(lines[0])
		if len(firstLine) < 100 && !strings.Contains(firstLine, ".") {
			metadata["title"] = firstLine
		}
	}

	// Extract tags from content
	tags := extractTags(content)
	if len(tags) > 0 {
		metadata["tags"] = tags
	}

	// Word count
	words := strings.Fields(content)
	metadata["word_count"] = len(words)

	return metadata
}

// extractTags finds potential tags in content
func extractTags(content string) []string {
	var tags []string

	// Look for common tag patterns
	tagPatterns := []string{
		"#", "标签:", "tag:", "category:",
	}

	lines := strings.Split(content, "\n")
	for _, line := range lines {
		line = strings.ToLower(strings.TrimSpace(line))
		for _, pattern := range tagPatterns {
			if strings.Contains(line, pattern) {
				// Extract potential tags after the pattern
				parts := strings.Split(line, pattern)
				if len(parts) > 1 {
					tagPart := strings.TrimSpace(parts[1])
					if tagPart != "" {
						tags = append(tags, tagPart)
					}
				}
			}
		}
	}

	return tags
}
