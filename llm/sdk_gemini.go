package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"google.golang.org/genai"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"

type geminiClient struct {
	sdkDefaults
	client *genai.Client
}

func newGeminiClient(cfg SDKConfig, httpClient *http.Client) (*geminiClient, error) {
	base := normalizeBaseURL(cfg.BaseURL, defaultGeminiBaseURL)
	base = strings.TrimSuffix(base, "/v1beta")

	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey:     cfg.APIKey,
		Backend:    genai.BackendGeminiAPI,
		HTTPClient: httpClient,
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    base,
			APIVersion: "v1beta",
			Headers:    toHTTPHeader(cfg.Headers),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: init gemini client: %w", ErrAPIRequest, err)
	}

	return &geminiClient{
		sdkDefaults: newSDKDefaults(cfg),
		client:      client,
	}, nil
}

func (c *geminiClient) Complete(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error) {
	if req == nil {
		return nil, ErrInvalidResponse
	}

	model, contents, genCfg := c.buildRequest(req)
	resp, err := c.client.Models.GenerateContent(ctx, model, contents, genCfg)
	if err != nil {
		return nil, mapGeminiError(err)
	}
	if resp == nil || len(resp.Candidates) == 0 {
		return nil, fmt.Errorf("%w: gemini returned no candidates", ErrInvalidResponse)
	}

	text := extractGeminiText(resp)
	if text == "" {
		return nil, fmt.Errorf("%w: gemini returned empty candidate parts", ErrInvalidResponse)
	}

	raw, _ := json.Marshal(resp)
	out := &CompletionResponse{
		Content: text,
		Raw:     raw,
	}
	if resp.UsageMetadata != nil {
		out.Usage = &Usage{
			InputTokens:  int(resp.UsageMetadata.PromptTokenCount),
			OutputTokens: int(resp.UsageMetadata.CandidatesTokenCount),
			TotalTokens:  int(resp.UsageMetadata.TotalTokenCount),
		}
	}
	return out, nil
}

func (c *geminiClient) buildRequest(req *CompletionRequest) (string, []*genai.Content, *genai.GenerateContentConfig) {
	model, temp, maxTokens := c.resolveTuning(req)
	systemParts, contents := buildGeminiContents(req)

	genCfg := &genai.GenerateContentConfig{}
	if len(systemParts) > 0 {
		genCfg.SystemInstruction = &genai.Content{Parts: systemParts}
	}
	if temp != nil {
		genCfg.Temperature = new(float32(*temp))
	}
	if maxTokens > 0 {
		genCfg.MaxOutputTokens = int32(min(maxTokens, math.MaxInt32))
	}
	if req.ResponseFormat != nil && req.ResponseFormat.Schema != nil {
		genCfg.ResponseMIMEType = "application/json"
		genCfg.ResponseJsonSchema = req.ResponseFormat.Schema
	}
	if len(req.Headers) > 0 {
		genCfg.HTTPOptions = &genai.HTTPOptions{
			Headers: toHTTPHeader(req.Headers),
		}
	}

	return model, contents, genCfg
}

func buildGeminiContents(req *CompletionRequest) ([]*genai.Part, []*genai.Content) {
	var systemParts []*genai.Part
	if req.SystemPrompt != "" {
		systemParts = append(systemParts, genai.NewPartFromText(req.SystemPrompt))
	}

	contents := make([]*genai.Content, 0, len(req.Messages))
	for _, m := range req.Messages {
		if m.Role == RoleSystem {
			systemParts = append(systemParts, genai.NewPartFromText(m.Content))
			continue
		}
		role := genai.Role(genai.RoleUser)
		if m.Role == RoleAssistant {
			role = genai.Role(genai.RoleModel)
		}
		contents = append(contents, genai.NewContentFromText(m.Content, role))
	}
	return systemParts, contents
}

func extractGeminiText(resp *genai.GenerateContentResponse) string {
	var textBuf strings.Builder
	for _, cand := range resp.Candidates {
		if cand == nil || cand.Content == nil {
			continue
		}
		for _, part := range cand.Content.Parts {
			if part != nil {
				textBuf.WriteString(part.Text)
			}
		}
		if textBuf.Len() > 0 {
			break
		}
	}
	return textBuf.String()
}

func mapGeminiError(err error) error {
	if gErr, ok := errors.AsType[genai.APIError](err); ok {
		return &APIError{
			SDK:        SDKGemini,
			StatusCode: gErr.Code,
			Message:    firstNonEmpty(gErr.Message, gErr.Status, gErr.Error()),
			Retryable:  isRetryableStatus(gErr.Code),
			Cause:      gErr,
		}
	}
	return &APIError{
		SDK:       SDKGemini,
		Retryable: isRetryableTransportErr(err),
		Cause:     err,
	}
}

func toHTTPHeader(headers map[string]string) http.Header {
	if len(headers) == 0 {
		return nil
	}
	h := make(http.Header, len(headers))
	for k, v := range headers {
		if k != "" {
			h.Set(k, v)
		}
	}
	return h
}
