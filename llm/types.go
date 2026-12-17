package llm

import (
	"context"

	"github.com/null3yte/subloom"
)

// TagMode controls whether inline subtitle tags are simplified to placeholders
// or passed to the LLM in their original format-native syntax.
type TagMode uint8

const (
	// TagModeSimplified replaces native inline tags with numbered placeholders (<t1>...</t1>)
	// before calling the LLM and restores them afterward.
	TagModeSimplified TagMode = iota
	// TagModeOriginal passes format-native inline tags (e.g., <i>, {\an8}) directly to the LLM.
	TagModeOriginal
)

// OperationKind identifies whether a model output block deletes or edits a line.
type OperationKind string

const (
	// OpDeleteLine completely removes the target line from its cue.
	OpDeleteLine OperationKind = "delete"
	// OpEditLine replaces the target line's text content.
	OpEditLine OperationKind = "edit"
)

// ChunkLine represents a single editable (non-drawing) line within a ChunkCue.
type ChunkLine struct {
	LineNumber int    `json:"line"`
	Text       string `json:"text"`
}

// ChunkCue represents a single non-comment cue within a Chunk.
type ChunkCue struct {
	ID     int            `json:"cue"`
	Index  int            `json:"-"`
	Timing subloom.Timing `json:"-"`
	Lines  []ChunkLine    `json:"lines"`
}

// Chunk represents a slice of subtitle cues sent in a single LLM request.
type Chunk struct {
	Index  int            `json:"-"`
	Format subloom.Format `json:"-"`
	Cues   []ChunkCue     `json:"cues"`
}

// LineOperation represents a single delete or edit instruction targeting a cue line.
type LineOperation struct {
	CueID      int           `json:"cue_id" jsonschema:"description=1-based cue_id from the input chunk"`
	LineNumber int           `json:"line_number" jsonschema:"description=1-based line_number within the cue"`
	Op         OperationKind `json:"op" jsonschema:"enum=delete,enum=edit,description=Use delete to remove a line completely or edit to replace its text"`
	Text       string        `json:"text,omitempty" jsonschema:"description=Replacement line text when op is edit; omit or leave empty when op is delete"`
}

// PromptContext describes the active runner configuration passed to prompt and request builders.
type PromptContext struct {
	Prompt                 string
	TagMode                TagMode
	TagPrefix              string
	EnforceSubtractive     bool
	EnforceTagPreservation bool
	DisallowDelete         bool
	Format                 subloom.Format
	ResponseFormat         *ResponseFormat
}

// RequestBuilder constructs a CompletionRequest for a single Chunk.
type RequestBuilder func(ctx context.Context, chunk Chunk, pctx PromptContext) (*CompletionRequest, error)

// ResponseParser parses a CompletionResponse into line operations for a Chunk.
type ResponseParser func(ctx context.Context, chunk Chunk, resp *CompletionResponse) ([]LineOperation, error)

// ChunkHandler processes a single Chunk and returns validated line operations.
type ChunkHandler func(ctx context.Context, chunk Chunk) ([]LineOperation, error)

// Middleware wraps a ChunkHandler to intercept, transform, or observe chunk processing.
type Middleware func(next ChunkHandler) ChunkHandler

// CompleteFunc matches Client.Complete for ClientMiddleware composition.
type CompleteFunc func(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error)

// ClientMiddleware wraps a Client's Complete call for logging, rate limiting, or tracing.
type ClientMiddleware func(next CompleteFunc) CompleteFunc
