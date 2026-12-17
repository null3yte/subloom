package llm

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSDKDefaults_ResolveTuning(t *testing.T) {
	t.Parallel()

	defaultTemp := 0.2
	overrideTemp := 0.8
	defaults := newSDKDefaults(SDKConfig{
		Model:       "gpt-4o-mini",
		Temperature: &defaultTemp,
		MaxTokens:   500,
		Headers:     map[string]string{"X-Default": "1"},
	})

	t.Run("falls back to defaults", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		model, temp, maxTok := defaults.resolveTuning(&CompletionRequest{})
		is.Equal("gpt-4o-mini", model)
		must.NotNil(temp)
		is.InDelta(0.2, *temp, 1e-9)
		is.Equal(500, maxTok)
	})

	t.Run("request overrides defaults", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		model, temp, maxTok := defaults.resolveTuning(&CompletionRequest{
			Model:       "gpt-4o",
			Temperature: &overrideTemp,
			MaxTokens:   1024,
		})
		is.Equal("gpt-4o", model)
		must.NotNil(temp)
		is.InDelta(0.8, *temp, 1e-9)
		is.Equal(1024, maxTok)
	})
}

func TestNormalizeBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		fallback string
		want     string
	}{
		{name: "empty uses fallback", raw: "", fallback: "https://api.example.com/v1/", want: "https://api.example.com/v1"},
		{name: "whitespace uses fallback", raw: "   ", fallback: "https://api.example.com", want: "https://api.example.com"},
		{name: "trims trailing slashes", raw: "http://localhost:11434/v1///", fallback: "https://api.example.com", want: "http://localhost:11434/v1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			is.Equal(tt.want, normalizeBaseURL(tt.raw, tt.fallback))
		})
	}
}

func TestRetryHelpers(t *testing.T) {
	t.Parallel()

	t.Run("isRetryableStatus", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		is.True(isRetryableStatus(http.StatusRequestTimeout))
		is.True(isRetryableStatus(http.StatusTooManyRequests))
		is.True(isRetryableStatus(http.StatusInternalServerError))
		is.True(isRetryableStatus(http.StatusBadGateway))
		is.False(isRetryableStatus(http.StatusBadRequest))
		is.False(isRetryableStatus(http.StatusUnauthorized))
		is.False(isRetryableStatus(http.StatusNotFound))
	})

	t.Run("isRetryableTransportErr", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		is.False(isRetryableTransportErr(nil))
		is.False(isRetryableTransportErr(context.Canceled))
		is.False(isRetryableTransportErr(context.DeadlineExceeded))
		is.True(isRetryableTransportErr(errors.New("temporary EOF")))
	})

	t.Run("firstNonEmpty", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		is.Equal("second", firstNonEmpty("", "second", "third"))
		is.Empty(firstNonEmpty("", ""))
		is.Empty(firstNonEmpty())
	})
}
