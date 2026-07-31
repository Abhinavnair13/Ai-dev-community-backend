package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.uber.org/zap"
)

const (
	geminiEmbedURL = "https://generativelanguage.googleapis.com/v1beta/models/%s:embedContent?key=%s"
)

// GeminiClient implements AIClient using the Gemini REST API.
// Model: gemini-embedding-001 (1536 dimensions).
type GeminiClient struct {
	logger     *zap.SugaredLogger
	apiKey     string
	model      string
	httpClient *http.Client
}

// NewGeminiClient creates a new GeminiClient with the provided API key and model.
func NewGeminiClient(apiKey, model string, logger *zap.SugaredLogger) *GeminiClient {
	return &GeminiClient{logger: logger,
		apiKey: apiKey,
		model:  model,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// geminiRequest matches the Gemini embedContent REST body.
type geminiRequest struct {
	Model   string        `json:"model"`
	Content geminiContent `json:"content"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

// geminiResponse matches the Gemini embedContent REST response.
type geminiResponse struct {
	Embedding struct {
		Values []float32 `json:"values"`
	} `json:"embedding"`
}

// Embed calls the Gemini embedContent endpoint and returns the embedding vector.
func (g *GeminiClient) Embed(ctx context.Context, text string) ([]float32, error) {
	g.logger.Debugf("Executing Embed")
	if g.apiKey == "" || g.apiKey == "YOUR_GEMINI_API_KEY_HERE" {
		// Return a zero vector when no key is configured — the worker will still
		// function but similarity will always be 0 (posts will be rejected).
		// Set ai.gemini_api_key in config.toml to enable real classification.
		return make([]float32, 1536), nil
	}
	g.logger.Debugf("Gemini key ", g.apiKey)

	body := geminiRequest{
		Model: "models/" + g.model,
		Content: geminiContent{
			Parts: []geminiPart{{Text: text}},
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("gemini: marshal request: %w", err)
	}

	url := fmt.Sprintf(geminiEmbedURL, g.model, g.apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("gemini: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini: http do: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("gemini: unexpected status %d: %s", resp.StatusCode, string(b))
	}

	var gemResp geminiResponse
	if err := json.NewDecoder(resp.Body).Decode(&gemResp); err != nil {
		return nil, fmt.Errorf("gemini: decode response: %w", err)
	}

	if len(gemResp.Embedding.Values) == 0 {
		return nil, fmt.Errorf("gemini: empty embedding returned")
	}

	values := gemResp.Embedding.Values
	if len(values) > 1536 {
		values = values[:1536]
	}

	return values, nil
}
