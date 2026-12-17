package llm_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/null3yte/subloom/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient_Validation(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	_, err := llm.NewClient(llm.SDKConfig{SDK: llm.SDKOpenAI, APIKey: "k"})
	must.ErrorIs(err, llm.ErrMissingModel)

	_, err = llm.NewClient(llm.SDKConfig{SDK: llm.SDKOpenAI, Model: "gpt-4o"})
	must.ErrorIs(err, llm.ErrMissingAPIKey)

	// Custom BaseURL for OpenAI-compatible local servers (e.g., Ollama) allows empty APIKey.
	localClient, err := llm.NewClient(llm.SDKConfig{
		SDK:     llm.SDKOpenAI,
		BaseURL: "http://localhost:11434/v1",
		Model:   "llama3.2",
	})
	must.NoError(err)
	is.NotNil(localClient)

	_, err = llm.NewClient(llm.SDKConfig{SDK: llm.SDKGemini, Model: "gemini-2.5-flash"})
	must.ErrorIs(err, llm.ErrMissingAPIKey)

	_, err = llm.NewClient(llm.SDKConfig{SDK: llm.SDK("unknown"), Model: "m", APIKey: "k"})
	must.ErrorIs(err, llm.ErrUnsupportedSDK)

	var nilFn llm.ClientFunc
	_, err = nilFn.Complete(t.Context(), &llm.CompletionRequest{})
	must.ErrorIs(err, llm.ErrNilClient)
}

func TestSDKs_HTTP(t *testing.T) {
	t.Parallel()

	t.Run("openai-compatible", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var gotAuth, gotPath string
		var gotBody map[string]any

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.Unmarshal(raw, &gotBody)

			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{
				"choices": [{"message": {"content": "{\"operations\":[]}"}}],
				"usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
			}`)
		}))
		defer srv.Close()

		client, err := llm.NewClient(llm.SDKConfig{
			SDK:     llm.SDKOpenAI,
			BaseURL: srv.URL + "/v1",
			APIKey:  "test-openai-key",
			Model:   "gpt-4o-mini",
		})
		must.NoError(err)

		resp, err := client.Complete(t.Context(), &llm.CompletionRequest{
			Model:          "gpt-4o-mini",
			SystemPrompt:   "sys",
			Messages:       []llm.Message{{Role: llm.RoleUser, Content: "hello"}},
			ResponseFormat: llm.DefaultResponseFormat(),
		})
		must.NoError(err)
		is.Equal("/v1/chat/completions", gotPath)
		is.Equal("Bearer test-openai-key", gotAuth)
		is.JSONEq(`{"operations":[]}`, resp.Content)
		must.NotNil(resp.Usage)
		is.Equal(15, resp.Usage.TotalTokens)
		is.NotNil(gotBody["response_format"])
	})

	t.Run("gemini", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var gotKey, gotPath string
		var gotBody map[string]any

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotKey = r.Header.Get("x-goog-api-key")
			gotPath = r.URL.Path
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &gotBody)

			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{
				"candidates": [{"content": {"parts": [{"text": "{\"operations\":[]}"}]}}],
				"usageMetadata": {"promptTokenCount": 8, "candidatesTokenCount": 3, "totalTokenCount": 11}
			}`)
		}))
		defer srv.Close()

		client, err := llm.NewClient(llm.SDKConfig{
			SDK:     llm.SDKGemini,
			BaseURL: srv.URL,
			APIKey:  "test-gemini-key",
			Model:   "gemini-2.5-flash",
		})
		must.NoError(err)

		resp, err := client.Complete(t.Context(), &llm.CompletionRequest{
			SystemPrompt: "sys",
			Messages: []llm.Message{
				{Role: llm.RoleSystem, Content: "extra sys"},
				{Role: llm.RoleUser, Content: "hello"},
				{Role: llm.RoleAssistant, Content: "bad"},
				{Role: llm.RoleUser, Content: "fix"},
			},
			ResponseFormat: llm.DefaultResponseFormat(),
		})
		must.NoError(err)
		is.Equal("/v1beta/models/gemini-2.5-flash:generateContent", gotPath)
		is.Equal("test-gemini-key", gotKey)
		is.JSONEq(`{"operations":[]}`, resp.Content)
		must.NotNil(resp.Usage)
		is.Equal(11, resp.Usage.TotalTokens)
		is.NotNil(gotBody["generationConfig"])
		is.NotNil(gotBody["systemInstruction"])
		contents, _ := gotBody["contents"].([]any)
		is.Len(contents, 3)
	})

	t.Run("api errors classify retryability", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "Bearer rate-limit" {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, `{"error":{"message":"slow down"}}`)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"bad key"}}`)
		}))
		defer srv.Close()

		c429, err := llm.NewClient(llm.SDKConfig{
			SDK:     llm.SDKOpenAI,
			BaseURL: srv.URL,
			APIKey:  "rate-limit",
			Model:   "m",
		})
		must.NoError(err)

		_, err = c429.Complete(t.Context(), &llm.CompletionRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}})
		must.ErrorIs(err, llm.ErrAPIRequest)
		var apiErr *llm.APIError
		must.ErrorAs(err, &apiErr)
		is.Equal(http.StatusTooManyRequests, apiErr.StatusCode)
		is.True(apiErr.Retryable)
		is.Contains(apiErr.Message, "slow down")

		c401, err := llm.NewClient(llm.SDKConfig{
			SDK:     llm.SDKOpenAI,
			BaseURL: srv.URL,
			APIKey:  "invalid",
			Model:   "m",
		})
		must.NoError(err)

		_, err = c401.Complete(context.Background(), &llm.CompletionRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}})
		must.ErrorIs(err, llm.ErrAPIRequest)
		must.ErrorAs(err, &apiErr)
		is.Equal(http.StatusUnauthorized, apiErr.StatusCode)
		is.False(apiErr.Retryable)

		canceledCtx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err = c401.Complete(canceledCtx, &llm.CompletionRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}})
		must.ErrorIs(err, llm.ErrAPIRequest)
		must.ErrorIs(err, context.Canceled)
		must.ErrorAs(err, &apiErr)
		is.False(apiErr.Retryable)
	})

	t.Run("tuning, custom headers, empty responses, and gemini errors", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		temp := 0.3
		oaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			is.Equal("cfg-val", r.Header.Get("X-Cfg"))
			is.Equal("req-val", r.Header.Get("X-Req"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"choices": []}`)
		}))
		defer oaiSrv.Close()

		oaiClient, err := llm.NewClient(llm.SDKConfig{
			SDK:         llm.SDKOpenAI,
			BaseURL:     oaiSrv.URL + "/v1",
			APIKey:      "k",
			Model:       "gpt-4o",
			Temperature: &temp,
			MaxTokens:   100,
			Headers:     map[string]string{"X-Cfg": "cfg-val"},
		})
		must.NoError(err)

		_, err = oaiClient.Complete(t.Context(), &llm.CompletionRequest{
			Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
			Headers:  map[string]string{"X-Req": "req-val"},
		})
		must.ErrorIs(err, llm.ErrInvalidResponse)

		gemMode := "empty"
		gemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			is.Equal("cfg-val", r.Header.Get("X-Cfg"))
			is.Equal("req-val", r.Header.Get("X-Req"))
			w.Header().Set("Content-Type", "application/json")
			if gemMode == "error" {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, `{"error":{"code":429,"message":"quota exceeded","status":"RESOURCE_EXHAUSTED"}}`)
				return
			}
			_, _ = io.WriteString(w, `{"candidates": [{"content": {"parts": []}}]}`)
		}))
		defer gemSrv.Close()

		gemClient, err := llm.NewClient(llm.SDKConfig{
			SDK:         llm.SDKGemini,
			BaseURL:     gemSrv.URL,
			APIKey:      "k",
			Model:       "gemini-2.5-flash",
			Temperature: &temp,
			MaxTokens:   100,
			Headers:     map[string]string{"X-Cfg": "cfg-val"},
		})
		must.NoError(err)

		_, err = gemClient.Complete(t.Context(), &llm.CompletionRequest{
			Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
			Headers:  map[string]string{"X-Req": "req-val"},
		})
		must.ErrorIs(err, llm.ErrInvalidResponse)

		gemMode = "error"
		_, err = gemClient.Complete(t.Context(), &llm.CompletionRequest{
			Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
			Headers:  map[string]string{"X-Req": "req-val"},
		})
		must.ErrorIs(err, llm.ErrAPIRequest)
		var apiErr *llm.APIError
		must.ErrorAs(err, &apiErr)
		is.Equal(llm.SDKGemini, apiErr.SDK)
		is.Equal(http.StatusTooManyRequests, apiErr.StatusCode)
		is.True(apiErr.Retryable)
	})
}
