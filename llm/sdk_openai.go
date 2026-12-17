package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/shared"
)

const defaultOpenAIBaseURL = "https://api.openai.com/v1"

type openAIClient struct {
	sdkDefaults
	client openai.Client
}

func newOpenAIClient(cfg SDKConfig, httpClient *http.Client) *openAIClient {
	opts := []option.RequestOption{
		option.WithHTTPClient(httpClient),
		option.WithMaxRetries(0),
		option.WithAPIKey(cfg.APIKey),
	}
	if cfg.BaseURL != "" {
		baseURL := normalizeBaseURL(cfg.BaseURL, defaultOpenAIBaseURL)
		opts = append(opts, option.WithBaseURL(baseURL+"/"))
		if strings.HasPrefix(strings.ToLower(baseURL), "http://") {
			opts = append(opts, option.WithUnsafeAllowHTTP())
		}
	}
	for k, v := range cfg.Headers {
		if k != "" {
			opts = append(opts, option.WithHeader(k, v))
		}
	}

	return &openAIClient{
		sdkDefaults: newSDKDefaults(cfg),
		client:      openai.NewClient(opts...),
	}
}

func (c *openAIClient) Complete(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error) {
	if req == nil {
		return nil, ErrInvalidResponse
	}

	params := c.buildParams(req)
	reqOpts := make([]option.RequestOption, 0, len(req.Headers))
	for k, v := range req.Headers {
		if k != "" {
			reqOpts = append(reqOpts, option.WithHeader(k, v))
		}
	}

	completion, err := c.client.Chat.Completions.New(ctx, params, reqOpts...)
	if err != nil {
		return nil, mapOpenAIError(err)
	}
	if completion == nil || len(completion.Choices) == 0 {
		return nil, fmt.Errorf("%w: openai returned no choices", ErrInvalidResponse)
	}

	out := &CompletionResponse{
		Content: completion.Choices[0].Message.Content,
		Raw:     []byte(completion.RawJSON()),
	}
	if completion.Usage.TotalTokens > 0 || completion.Usage.PromptTokens > 0 || completion.Usage.CompletionTokens > 0 {
		out.Usage = &Usage{
			InputTokens:  int(completion.Usage.PromptTokens),
			OutputTokens: int(completion.Usage.CompletionTokens),
			TotalTokens:  int(completion.Usage.TotalTokens),
		}
	}
	return out, nil
}

func (c *openAIClient) buildParams(req *CompletionRequest) openai.ChatCompletionNewParams {
	model, temp, maxTokens := c.resolveTuning(req)

	msgs := make([]openai.ChatCompletionMessageParamUnion, 0, len(req.Messages)+1)
	if req.SystemPrompt != "" {
		msgs = append(msgs, openai.SystemMessage(req.SystemPrompt))
	}
	for _, m := range req.Messages {
		switch m.Role {
		case RoleSystem:
			msgs = append(msgs, openai.SystemMessage(m.Content))
		case RoleAssistant:
			msgs = append(msgs, openai.AssistantMessage(m.Content))
		case RoleUser:
			msgs = append(msgs, openai.UserMessage(m.Content))
		default:
			msgs = append(msgs, openai.UserMessage(m.Content))
		}
	}

	params := openai.ChatCompletionNewParams{
		Model:    model,
		Messages: msgs,
	}
	if temp != nil {
		params.Temperature = openai.Float(*temp)
	}
	if maxTokens > 0 {
		params.MaxTokens = openai.Int(int64(maxTokens))
	}
	if rf := buildOpenAIResponseFormat(req.ResponseFormat); rf != nil {
		params.ResponseFormat = *rf
	}
	return params
}

func buildOpenAIResponseFormat(rf *ResponseFormat) *openai.ChatCompletionNewParamsResponseFormatUnion {
	if rf == nil || rf.Schema == nil {
		return nil
	}
	name := rf.Name
	if name == "" {
		name = "response"
	}
	schemaParam := shared.ResponseFormatJSONSchemaJSONSchemaParam{
		Name:   name,
		Schema: rf.Schema,
		Strict: openai.Bool(rf.Strict),
	}
	if rf.Description != "" {
		schemaParam.Description = openai.String(rf.Description)
	}
	return &openai.ChatCompletionNewParamsResponseFormatUnion{
		OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
			JSONSchema: schemaParam,
		},
	}
}

func mapOpenAIError(err error) error {
	if oaiErr, ok := errors.AsType[*openai.Error](err); ok {
		return &APIError{
			SDK:        SDKOpenAI,
			StatusCode: oaiErr.StatusCode,
			Message:    firstNonEmpty(oaiErr.Message, oaiErr.Error()),
			Retryable:  isRetryableStatus(oaiErr.StatusCode),
			Cause:      oaiErr,
		}
	}
	return &APIError{
		SDK:       SDKOpenAI,
		Retryable: isRetryableTransportErr(err),
		Cause:     err,
	}
}
