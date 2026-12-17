package llm

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"
)

// LineTarget identifies a line to delete in DefaultResponse.
type LineTarget struct {
	Cue  int `json:"cue"`
	Line int `json:"line"`
}

// LineEdit identifies a line to replace and its new text in DefaultResponse.
type LineEdit struct {
	Cue  int    `json:"cue"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// DefaultResponse is the minimal structured output contract expected from the LLM.
// Splitting delete and edit into separate typed slices avoids per-item op tags and
// empty text fields while keeping every object strict-schema compatible.
type DefaultResponse struct {
	Delete []LineTarget `json:"delete"`
	Edit   []LineEdit   `json:"edit"`
}

// EditOnlyResponse is the default structured output contract when line deletion is disabled.
type EditOnlyResponse struct {
	Edit []LineEdit `json:"edit"`
}

type schemaConfig struct {
	name        string
	description string
	strict      bool
}

// SchemaOption configures JSON Schema generation from a Go struct.
type SchemaOption func(*schemaConfig)

// WithSchemaName sets the schema name sent to providers that support named schemas.
func WithSchemaName(name string) SchemaOption {
	return func(c *schemaConfig) {
		if name != "" {
			c.name = name
		}
	}
}

// WithSchemaDescription sets an optional human-readable schema description.
func WithSchemaDescription(desc string) SchemaOption {
	return func(c *schemaConfig) {
		c.description = desc
	}
}

// WithSchemaStrict controls whether strict schema adherence is requested from providers.
func WithSchemaStrict(strict bool) SchemaOption {
	return func(c *schemaConfig) {
		c.strict = strict
	}
}

// SchemaFor reflects a Go struct (or pointer to struct) into a ResponseFormat
// using github.com/invopop/jsonschema with inlined definitions for broad provider compatibility.
func SchemaFor(v any, opts ...SchemaOption) (*ResponseFormat, error) {
	if v == nil {
		return nil, ErrInvalidSchemaTarget
	}

	rt := reflect.TypeOf(v)
	for rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}
	if rt.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: got %s", ErrInvalidSchemaTarget, rt.Kind())
	}

	cfg := schemaConfig{
		name:   rt.Name(),
		strict: true,
	}
	if cfg.name == "" {
		cfg.name = "output"
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	reflector := &jsonschema.Reflector{
		Anonymous:      true,
		DoNotReference: true,
		ExpandedStruct: true,
	}
	schema := reflector.ReflectFromType(rt)

	raw, err := json.Marshal(schema)
	if err != nil {
		return nil, fmt.Errorf("marshal reflected schema: %w", err)
	}

	var schemaMap map[string]any
	if err := json.Unmarshal(raw, &schemaMap); err != nil {
		return nil, fmt.Errorf("decode reflected schema: %w", err)
	}
	delete(schemaMap, "$schema")

	return &ResponseFormat{
		Name:        cfg.name,
		Description: cfg.description,
		Schema:      schemaMap,
		Strict:      cfg.strict,
	}, nil
}

// SchemaOf reflects struct type T into a ResponseFormat.
func SchemaOf[T any](opts ...SchemaOption) (*ResponseFormat, error) {
	var zero T
	return SchemaFor(zero, opts...)
}

// DefaultResponseFormat returns the ResponseFormat generated from DefaultResponse.
func DefaultResponseFormat() *ResponseFormat {
	rf, err := SchemaOf[DefaultResponse](
		WithSchemaName("subtitle_changes"),
	)
	if err != nil {
		panic(fmt.Sprintf("subloom/llm: failed to reflect DefaultResponse: %v", err))
	}
	return rf
}

// EditOnlyResponseFormat returns the ResponseFormat generated from EditOnlyResponse.
func EditOnlyResponseFormat() *ResponseFormat {
	rf, err := SchemaOf[EditOnlyResponse](
		WithSchemaName("subtitle_edits"),
	)
	if err != nil {
		panic(fmt.Sprintf("subloom/llm: failed to reflect EditOnlyResponse: %v", err))
	}
	return rf
}

// DefaultUserPrompt encodes chunk as clean JSON for the user message.
func DefaultUserPrompt(chunk Chunk) (string, error) {
	data, err := json.Marshal(chunk)
	if err != nil {
		return "", fmt.Errorf("marshal chunk %d: %w", chunk.Index, err)
	}
	return string(data), nil
}

// DefaultBuildRequest constructs the default CompletionRequest for a Chunk.
func DefaultBuildRequest(model string, chunk Chunk, pctx PromptContext) (*CompletionRequest, error) {
	userPrompt, err := DefaultUserPrompt(chunk)
	if err != nil {
		return nil, err
	}

	rf := pctx.ResponseFormat
	if rf == nil {
		if pctx.DisallowDelete {
			rf = EditOnlyResponseFormat()
		} else {
			rf = DefaultResponseFormat()
		}
	}

	return &CompletionRequest{
		Model:          model,
		SystemPrompt:   BuildSystemPrompt(pctx),
		Messages:       []Message{{Role: RoleUser, Content: userPrompt}},
		ResponseFormat: rf,
	}, nil
}

// UnmarshalResponse strips optional markdown code fences from resp.Content
// and unmarshals the JSON payload into T.
func UnmarshalResponse[T any](resp *CompletionResponse) (T, error) {
	var zero T
	cleaned, err := cleanJSONResponse(resp)
	if err != nil {
		return zero, err
	}

	var out T
	if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
		return zero, fmt.Errorf("%w: %w", ErrInvalidResponse, err)
	}
	return out, nil
}

// DefaultParseResponse parses DefaultResponse ({"delete":[...],"edit":[...]})
// from resp.Content, also accepting {"operations":[...]} or a bare array fallback.
func DefaultParseResponse(resp *CompletionResponse) ([]LineOperation, error) {
	cleaned, err := cleanJSONResponse(resp)
	if err != nil {
		return nil, err
	}

	if strings.HasPrefix(cleaned, "[") {
		var ops []LineOperation
		if err := json.Unmarshal([]byte(cleaned), &ops); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidResponse, err)
		}
		return ops, nil
	}

	if err := validateDefaultResponseKeys(cleaned); err != nil {
		return nil, err
	}

	var probe struct {
		Delete     []LineTarget    `json:"delete"`
		Edit       []LineEdit      `json:"edit"`
		Operations []LineOperation `json:"operations"`
	}
	if err := json.Unmarshal([]byte(cleaned), &probe); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidResponse, err)
	}
	if len(probe.Operations) > 0 && len(probe.Delete) == 0 && len(probe.Edit) == 0 {
		return probe.Operations, nil
	}

	return buildLineOperations(probe.Delete, probe.Edit), nil
}

func cleanJSONResponse(resp *CompletionResponse) (string, error) {
	if resp == nil {
		return "", fmt.Errorf("%w: nil response", ErrInvalidResponse)
	}
	cleaned := stripJSONCodeFence(resp.Content)
	if cleaned == "" {
		return "", fmt.Errorf("%w: empty response content", ErrInvalidResponse)
	}
	if cleaned == "null" {
		return "", fmt.Errorf("%w: null response content", ErrInvalidResponse)
	}
	return cleaned, nil
}

func validateDefaultResponseKeys(cleaned string) error {
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned), &rawFields); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidResponse, err)
	}
	if rawFields == nil {
		return fmt.Errorf("%w: expected json object", ErrInvalidResponse)
	}
	for k := range rawFields {
		switch k {
		case "delete", "edit", "operations":
		default:
			return fmt.Errorf("%w: unexpected field %q", ErrInvalidResponse, k)
		}
	}
	return nil
}

func buildLineOperations(deletes []LineTarget, edits []LineEdit) []LineOperation {
	ops := make([]LineOperation, 0, len(deletes)+len(edits))
	for _, d := range deletes {
		ops = append(ops, LineOperation{
			CueID:      d.Cue,
			LineNumber: d.Line,
			Op:         OpDeleteLine,
		})
	}
	for _, e := range edits {
		ops = append(ops, LineOperation{
			CueID:      e.Cue,
			LineNumber: e.Line,
			Op:         OpEditLine,
			Text:       e.Text,
		})
	}
	return ops
}

func stripJSONCodeFence(s string) string {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}

	if idx := strings.IndexByte(trimmed, '\n'); idx >= 0 {
		trimmed = trimmed[idx+1:]
	} else {
		return ""
	}
	if end := strings.LastIndex(trimmed, "```"); end >= 0 {
		trimmed = trimmed[:end]
	}
	return strings.TrimSpace(trimmed)
}
