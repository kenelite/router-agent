package rag

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"
)

// DocumentProcessor handles document upload and processing
type DocumentProcessor struct {
	embedder     *EmbeddingRouter
	vectorStore  *VectorStore
	chunker      *DocumentChunker
	preprocessor *TextPreprocessor
}

// NewDocumentProcessor creates a new document processor
func NewDocumentProcessor(embedder *EmbeddingRouter) *DocumentProcessor {
	return &DocumentProcessor{
		embedder:     embedder,
		vectorStore:  NewVectorStore(),
		chunker:      NewDocumentChunker(1000, 200), // 1000 chars with 200 overlap
		preprocessor: NewTextPreprocessor(),
	}
}

// ProcessFile processes an uploaded file and adds it to the vector store
func (dp *DocumentProcessor) ProcessFile(ctx context.Context, file multipart.File, header *multipart.FileHeader) error {
	// Determine file type
	ext := strings.ToLower(filepath.Ext(header.Filename))

	var content string
	var err error

	switch ext {
	case ".txt", ".md":
		content, err = dp.extractText(file)
	case ".pdf":
		// For now, skip PDF - would need additional library
		return fmt.Errorf("PDF processing not implemented yet")
	default:
		return fmt.Errorf("unsupported file type: %s", ext)
	}

	if err != nil {
		return err
	}

	// Preprocess content
	content = dp.preprocessor.Preprocess(content)

	// Extract metadata
	metadata := dp.preprocessor.ExtractMetadata(content)
	metadata["filename"] = header.Filename
	metadata["file_size"] = header.Size

	// Chunk the document
	chunks := dp.chunker.ChunkDocument(content, metadata)

	// Generate embeddings for each chunk
	for i := range chunks {
		embedding, err := dp.embedder.Embed(ctx, chunks[i].Content)
		if err != nil {
			return fmt.Errorf("failed to generate embedding for chunk %d: %v", i, err)
		}
		chunks[i].Embedding = embedding

		// Add to vector store
		dp.vectorStore.AddDocument(chunks[i])
	}

	return nil
}

// ProcessText processes raw text content
func (dp *DocumentProcessor) ProcessText(ctx context.Context, text string, metadata map[string]interface{}) error {
	// Preprocess content
	content := dp.preprocessor.Preprocess(text)

	// Extract additional metadata
	extractedMeta := dp.preprocessor.ExtractMetadata(content)
	for k, v := range metadata {
		extractedMeta[k] = v
	}

	// Chunk the document
	chunks := dp.chunker.ChunkDocument(content, extractedMeta)

	// Generate embeddings for each chunk
	for i := range chunks {
		embedding, err := dp.embedder.Embed(ctx, chunks[i].Content)
		if err != nil {
			return fmt.Errorf("failed to generate embedding for chunk %d: %v", i, err)
		}
		chunks[i].Embedding = embedding

		// Add to vector store
		dp.vectorStore.AddDocument(chunks[i])
	}

	return nil
}

// Search searches for relevant documents
func (dp *DocumentProcessor) Search(ctx context.Context, query string, topK int) ([]Document, error) {
	// Generate embedding for query
	queryEmbedding, err := dp.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to generate query embedding: %v", err)
	}

	// Search vector store
	results := dp.vectorStore.Search(queryEmbedding, topK)

	return results, nil
}

// GetDocumentCount returns the number of documents in the store
func (dp *DocumentProcessor) GetDocumentCount() int {
	return len(dp.vectorStore.documents)
}

// GetAllDocuments returns all documents (for export/debugging)
func (dp *DocumentProcessor) GetAllDocuments() []Document {
	return dp.vectorStore.documents
}

// extractText extracts text content from a file
func (dp *DocumentProcessor) extractText(file io.Reader) (string, error) {
	content, err := io.ReadAll(file)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// KnowledgeBase provides high-level RAG operations
type KnowledgeBase struct {
	processor *DocumentProcessor
}

// NewKnowledgeBase creates a new knowledge base
func NewKnowledgeBase(embedder *EmbeddingRouter) *KnowledgeBase {
	return &KnowledgeBase{
		processor: NewDocumentProcessor(embedder),
	}
}

// AddDocument adds a document to the knowledge base
func (kb *KnowledgeBase) AddDocument(ctx context.Context, content string, metadata map[string]interface{}) error {
	return kb.processor.ProcessText(ctx, content, metadata)
}

// AddFile adds a file to the knowledge base
func (kb *KnowledgeBase) AddFile(ctx context.Context, file multipart.File, header *multipart.FileHeader) error {
	return kb.processor.ProcessFile(ctx, file, header)
}

// Query searches the knowledge base and returns relevant documents
func (kb *KnowledgeBase) Query(ctx context.Context, query string, topK int) ([]Document, error) {
	return kb.processor.Search(ctx, query, topK)
}

// GetStats returns knowledge base statistics
func (kb *KnowledgeBase) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"document_count": kb.processor.GetDocumentCount(),
		"total_chunks":   len(kb.processor.GetAllDocuments()),
	}
}

// LoadPreembeddedDocuments loads already-embedded documents into the vector store
func (kb *KnowledgeBase) LoadPreembeddedDocuments(docs []Document) {
	if len(docs) == 0 {
		return
	}
	for _, d := range docs {
		kb.processor.vectorStore.AddDocument(d)
	}
}

// GetAllDocuments exposes all documents held in the in-memory vector store
func (kb *KnowledgeBase) GetAllDocuments() []Document {
	return kb.processor.GetAllDocuments()
}

// BuildContextFromDocuments creates context string from search results
func BuildContextFromDocuments(docs []Document, maxLength int) string {
	if len(docs) == 0 {
		return ""
	}

	var contextParts []string
	currentLength := 0

	for _, doc := range docs {
		docText := fmt.Sprintf("Source: %s\nContent: %s\n",
			getDocumentSource(doc), doc.Content)

		if currentLength+len(docText) > maxLength {
			break
		}

		contextParts = append(contextParts, docText)
		currentLength += len(docText)
	}

	return strings.Join(contextParts, "\n---\n")
}

// getDocumentSource extracts source information from document metadata
func getDocumentSource(doc Document) string {
	if filename, ok := doc.Metadata["filename"].(string); ok {
		return filename
	}
	if title, ok := doc.Metadata["title"].(string); ok {
		return title
	}
	return "Unknown"
}
