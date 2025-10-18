package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"router-agent/internal/core"
)

// EmbeddingProvider interface for different embedding backends
type EmbeddingProvider interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	EmbedBatch(ctx context.Context, texts []string) ([][]float32, error)
}

// OpenAIEmbeddingProvider implements OpenAI embeddings API
type OpenAIEmbeddingProvider struct {
	client  *http.Client
	apiKey  string
	model   string
	baseURL string
}

func NewOpenAIEmbeddingProvider(cfg core.Config) *OpenAIEmbeddingProvider {
	return &OpenAIEmbeddingProvider{
		client:  &http.Client{},
		apiKey:  cfg.LLM.APIKey,
		model:   "text-embedding-ada-002", // Default embedding model
		baseURL: cfg.LLM.Endpoint,
	}
}

func (p *OpenAIEmbeddingProvider) Embed(ctx context.Context, text string) ([]float32, error) {
	reqBody := map[string]interface{}{
		"input": text,
		"model": p.model,
	}

	jsonData, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/v1/embeddings", bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("openai embedding API error: %d", resp.StatusCode)
	}

	var result struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if len(result.Data) == 0 {
		return nil, fmt.Errorf("no embedding returned")
	}

	return result.Data[0].Embedding, nil
}

func (p *OpenAIEmbeddingProvider) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	reqBody := map[string]interface{}{
		"input": texts,
		"model": p.model,
	}

	jsonData, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/v1/embeddings", bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("openai embedding API error: %d", resp.StatusCode)
	}

	var result struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	embeddings := make([][]float32, len(result.Data))
	for i, data := range result.Data {
		embeddings[i] = data.Embedding
	}

	return embeddings, nil
}

// OllamaEmbeddingProvider implements Ollama embeddings (if supported)
type OllamaEmbeddingProvider struct {
	client  *http.Client
	baseURL string
	model   string
}

func NewOllamaEmbeddingProvider(cfg core.Config) *OllamaEmbeddingProvider {
	return &OllamaEmbeddingProvider{
		client:  &http.Client{},
		baseURL: cfg.LLM.Endpoint,
		model:   "nomic-embed-text", // Common Ollama embedding model
	}
}

func (p *OllamaEmbeddingProvider) Embed(ctx context.Context, text string) ([]float32, error) {
	reqBody := map[string]interface{}{
		"model":  p.model,
		"prompt": text,
	}

	jsonData, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/api/embeddings", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ollama embedding API error: %d", resp.StatusCode)
	}

	var result struct {
		Embedding []float32 `json:"embedding"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return result.Embedding, nil
}

func (p *OllamaEmbeddingProvider) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	embeddings := make([][]float32, len(texts))
	for i, text := range texts {
		embedding, err := p.Embed(ctx, text)
		if err != nil {
			return nil, err
		}
		embeddings[i] = embedding
	}
	return embeddings, nil
}

// MockEmbeddingProvider for testing/fallback
type MockEmbeddingProvider struct{}

func NewMockEmbeddingProvider() *MockEmbeddingProvider {
	return &MockEmbeddingProvider{}
}

func (p *MockEmbeddingProvider) Embed(ctx context.Context, text string) ([]float32, error) {
	// Return a simple hash-based embedding for testing
	hash := 0
	for _, c := range text {
		hash = hash*31 + int(c)
	}

	// Create a 384-dimensional embedding (common size)
	embedding := make([]float32, 384)
	for i := range embedding {
		embedding[i] = float32((hash+i)%1000) / 1000.0
	}

	return embedding, nil
}

func (p *MockEmbeddingProvider) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	embeddings := make([][]float32, len(texts))
	for i, text := range texts {
		embedding, err := p.Embed(ctx, text)
		if err != nil {
			return nil, err
		}
		embeddings[i] = embedding
	}
	return embeddings, nil
}

// EmbeddingRouter selects appropriate embedding provider
type EmbeddingRouter struct {
	providers       map[string]EmbeddingProvider
	defaultProvider string
}

func NewEmbeddingRouter(cfg core.Config) *EmbeddingRouter {
	router := &EmbeddingRouter{
		providers:       make(map[string]EmbeddingProvider),
		defaultProvider: "mock", // Default to mock for safety
	}

	// Register available providers
	router.providers["mock"] = NewMockEmbeddingProvider()

	if cfg.LLM.Endpoint != "" {
		if cfg.LLM.Provider == "openai" && cfg.LLM.APIKey != "" {
			router.providers["openai"] = NewOpenAIEmbeddingProvider(cfg)
			router.defaultProvider = "openai"
		} else if cfg.LLM.Provider == "ollama" {
			router.providers["ollama"] = NewOllamaEmbeddingProvider(cfg)
			router.defaultProvider = "ollama"
		}
	}

	return router
}

func (r *EmbeddingRouter) Embed(ctx context.Context, text string) ([]float32, error) {
	provider, exists := r.providers[r.defaultProvider]
	if !exists {
		provider = r.providers["mock"] // fallback
	}
	return provider.Embed(ctx, text)
}

func (r *EmbeddingRouter) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	provider, exists := r.providers[r.defaultProvider]
	if !exists {
		provider = r.providers["mock"] // fallback
	}
	return provider.EmbedBatch(ctx, texts)
}
