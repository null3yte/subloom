package llm

import (
	"context"
	"fmt"
	"maps"
	"net/http"
)

// SDK identifies a built-in LLM SDK adapter.
type SDK string

const (
	// SDKOpenAI targets OpenAI and OpenAI-compatible Chat Completions APIs via the official OpenAI SDK.
	SDKOpenAI SDK = "openai"
	// SDKGemini targets the Google Gemini generateContent API via the official Google GenAI SDK.
	SDKGemini SDK = "gemini"
)

// Role identifies the speaker role of a chat message.
type Role string

const (
	// RoleSystem represents system-level instructions.
	RoleSystem Role = "system"
	// RoleUser represents user or correction-feedback messages.
	RoleUser Role = "user"
	// RoleAssistant represents previous model responses.
	RoleAssistant Role = "assistant"
)

// Message represents a single turn in a chat completion request.
type Message struct {
	Role    Role
	Content string
}

// ResponseFormat describes a structured JSON Schema constraint for model output.
type ResponseFormat struct {
	Name        string
	Description string
	Schema      map[string]any
	Strict      bool
}

// CompletionRequest holds provider-agnostic inputs for a chat completion call.
type CompletionRequest struct {
	Model          string
	SystemPrompt   string
	Messages       []Message
	ResponseFormat *ResponseFormat
	Temperature    *float64
	MaxTokens      int
	Headers        map[string]string
}

// Clone returns a copy of req safe to mutate across retry turns.
func (r *CompletionRequest) Clone() *CompletionRequest {
	if r == nil {
		return nil
	}
	out := *r
	if r.Messages != nil {
		out.Messages = append([]Message(nil), r.Messages...)
	}
	if r.Headers != nil {
		out.Headers = maps.Clone(r.Headers)
	}
	return &out
}

// Usage reports token counts returned by a provider, when available.
type Usage struct {
	InputTokens  int
	OutputTokens int
	TotalTokens  int
}

// CompletionResponse holds the model's text output and optional metadata.
type CompletionResponse struct {
	Content string
	Usage   *Usage
	Raw     []byte
}

// Client sends a chat completion request to an LLM backend.
// Implementations must be safe for concurrent use when Runner concurrency > 1.
type Client interface {
	Complete(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error)
}

// ClientFunc adapts a function into a Client.
type ClientFunc func(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error)

// Complete invokes f(ctx, req) or returns ErrNilClient if f is nil.
func (f ClientFunc) Complete(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error) {
	if f == nil {
		return nil, ErrNilClient
	}
	return f(ctx, req)
}

// SDKConfig configures a built-in SDK-backed Client.
type SDKConfig struct {
	SDK         SDK
	BaseURL     string
	APIKey      string
	Model       string
	HTTPClient  *http.Client
	Headers     map[string]string
	Temperature *float64
	MaxTokens   int
}

// NewClient constructs a built-in SDK Client for cfg.SDK.
func NewClient(cfg SDKConfig) (Client, error) {
	if cfg.Model == "" {
		return nil, ErrMissingModel
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = defaultHTTPClient()
	}

	switch cfg.SDK {
	case SDKOpenAI:
		if cfg.APIKey == "" && cfg.BaseURL == "" {
			return nil, ErrMissingAPIKey
		}
		return newOpenAIClient(cfg, httpClient), nil
	case SDKGemini:
		if cfg.APIKey == "" {
			return nil, ErrMissingAPIKey
		}
		return newGeminiClient(cfg, httpClient)
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedSDK, cfg.SDK)
	}
}
