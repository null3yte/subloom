package llm

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strings"
	"time"
)

type sdkDefaults struct {
	model       string
	temperature *float64
	maxTokens   int
	headers     map[string]string
}

func newSDKDefaults(cfg SDKConfig) sdkDefaults {
	return sdkDefaults{
		model:       cfg.Model,
		temperature: cfg.Temperature,
		maxTokens:   cfg.MaxTokens,
		headers:     maps.Clone(cfg.Headers),
	}
}

func (p sdkDefaults) resolveTuning(req *CompletionRequest) (model string, temp *float64, maxTokens int) {
	model = req.Model
	if model == "" {
		model = p.model
	}
	temp = req.Temperature
	if temp == nil {
		temp = p.temperature
	}
	maxTokens = req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = p.maxTokens
	}
	return model, temp, maxTokens
}

const defaultHTTPTimeout = 120 * time.Second

func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultHTTPTimeout}
}

func normalizeBaseURL(raw, fallback string) string {
	base := strings.TrimSpace(raw)
	if base == "" {
		base = fallback
	}
	return strings.TrimRight(base, "/")
}

func isRetryableStatus(status int) bool {
	return status == http.StatusRequestTimeout ||
		status == http.StatusTooManyRequests ||
		status >= http.StatusInternalServerError
}

func isRetryableTransportErr(err error) bool {
	if err == nil {
		return false
	}
	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
