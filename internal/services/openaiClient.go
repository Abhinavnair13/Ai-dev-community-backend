package services

import (
	"context"
	"fmt"

	"go.uber.org/zap"
)

// OpenAIClient implements AIClient using the OpenAI Embeddings API.
// Model: text-embedding-3-small (1536 dimensions).
//
// To activate:
//  1. Set ai.provider = "openai" and ai.openai_api_key in config.toml.
//  2. Uncomment the wire-up in main.go / worker/main.go (or config/context.go).
//  3. Implement the Embed method below using the OpenAI REST API or the
//     official openai-go SDK — no other changes are needed anywhere in the
//     codebase because all call sites depend on the AIClient interface.
type OpenAIClient struct {
	logger *zap.SugaredLogger
	apiKey string
	model  string
}

// NewOpenAIClient creates a new OpenAIClient.
func NewOpenAIClient(apiKey, model string, logger *zap.SugaredLogger) *OpenAIClient {
	return &OpenAIClient{logger: logger, apiKey: apiKey, model: model}
}

// Embed generates an embedding using the OpenAI Embeddings API.
// TODO: implement using https://api.openai.com/v1/embeddings when swapping providers.
func (o *OpenAIClient) Embed(_ context.Context, _ string) ([]float32, error) {
	o.logger.Debugf("Executing Embed")
	return nil, fmt.Errorf("openai: not yet implemented — set ai.provider = \"gemini\" in config.toml or implement this method")
}
