package services

import "context"

// AIClient is the adapter interface for embedding providers.
// To swap from Gemini to OpenAI: implement OpenAIClient (stub in openaiClient.go)
// and wire it in config/context.go — zero business logic changes required.
type AIClient interface {
	// Embed generates a 1536-dimensional embedding vector for the given text.
	Embed(ctx context.Context, text string) ([]float32, error)
}
