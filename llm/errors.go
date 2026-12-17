// Package llm provides concurrent, chunked LLM subtitle transformation with
// struct-based JSON schemas, tag handling, and validation feedback loops.
package llm

import (
	"errors"
	"fmt"
	"strings"

	"github.com/null3yte/subloom"
)

var (
	// ErrNilDocument indicates a nil Document was passed to the LLM runner.
	ErrNilDocument = subloom.ErrNilDocument
	// ErrNilClient indicates a nil Client was passed to NewRunner.
	ErrNilClient = errors.New("llm client is nil")
	// ErrUnsupportedSDK indicates an unrecognized LLM SDK was configured.
	ErrUnsupportedSDK = errors.New("unsupported llm sdk")
	// ErrMissingModel indicates no model name was configured.
	ErrMissingModel = errors.New("llm model is required")
	// ErrMissingAPIKey indicates no API key was configured for an SDK that requires one.
	ErrMissingAPIKey = errors.New("llm api key is required")
	// ErrMissingPrompt indicates no prompt or custom request builder was configured.
	ErrMissingPrompt = errors.New("llm prompt is required")
	// ErrNilOutputMapper indicates a nil mapping function was passed to WithOutput.
	ErrNilOutputMapper = errors.New("llm output mapper is nil")
	// ErrInvalidChunkSize indicates a non-positive chunk size was configured.
	ErrInvalidChunkSize = errors.New("chunk size must be positive")
	// ErrInvalidConcurrency indicates a non-positive concurrency limit was configured.
	ErrInvalidConcurrency = errors.New("concurrency must be positive")
	// ErrNegativeRetries indicates a negative retry count was configured.
	ErrNegativeRetries = errors.New("max retries cannot be negative")
	// ErrInvalidRateLimit indicates a negative RPM or TPM rate limit was configured.
	ErrInvalidRateLimit = errors.New("rate limit cannot be negative")
	// ErrInvalidSchemaTarget indicates a non-struct value was passed for schema generation.
	ErrInvalidSchemaTarget = errors.New("schema target must be a struct or pointer to struct")
	// ErrInvalidResponse indicates the LLM returned an unparseable or empty response.
	ErrInvalidResponse = errors.New("invalid llm response")
	// ErrValidationFailed indicates the LLM output violated one or more validation rules.
	ErrValidationFailed = errors.New("llm output validation failed")
	// ErrRetriesExhausted indicates all self-correction attempts failed.
	ErrRetriesExhausted = errors.New("llm self-correction retries exhausted")
	// ErrAPIRequest indicates an HTTP or transport failure calling an LLM SDK.
	ErrAPIRequest = errors.New("llm api request failed")
)

// APIError describes an error returned by an LLM SDK API call.
type APIError struct {
	SDK        SDK
	StatusCode int
	Message    string
	Retryable  bool
	Cause      error
}

// Error returns a formatted description of the SDK API failure.
func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s api error (status %d): %s", e.SDK, e.StatusCode, e.Message)
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s api error: %v", e.SDK, e.Cause)
	}
	return fmt.Sprintf("%s api error: %s", e.SDK, e.Message)
}

// Unwrap returns the underlying sentinel and transport errors.
func (e *APIError) Unwrap() []error {
	if e == nil {
		return nil
	}
	if e.Cause != nil {
		return []error{ErrAPIRequest, e.Cause}
	}
	return []error{ErrAPIRequest}
}

// IssueKind classifies a single validation mistake in an LLM response.
type IssueKind uint8

const (
	// IssueUnknown indicates an unclassified validation issue.
	IssueUnknown IssueKind = iota
	// IssueUnknownCue indicates an operation targeted a cue ID not present in the chunk.
	IssueUnknownCue
	// IssueUnknownLine indicates an operation targeted a line number not present in the cue.
	IssueUnknownLine
	// IssueDuplicateOp indicates multiple operations targeted the same cue and line.
	IssueDuplicateOp
	// IssueInvalidOp indicates an operation kind other than "delete" or "edit".
	IssueInvalidOp
	// IssueEmptyEdit indicates an edit operation produced empty or whitespace-only text.
	IssueEmptyEdit
	// IssueTagsChanged indicates an edit dropped, altered, or invented inline tags.
	IssueTagsChanged
	// IssueAdditiveEdit indicates an edit added or changed words in subtractive-only mode.
	IssueAdditiveEdit
	// IssueDeleteNotAllowed indicates a delete operation was emitted while line deletion is disabled.
	IssueDeleteNotAllowed
)

// String returns the canonical snake_case identifier for k.
func (k IssueKind) String() string {
	switch k {
	case IssueUnknown:
		return "unknown"
	case IssueUnknownCue:
		return "unknown_cue"
	case IssueUnknownLine:
		return "unknown_line"
	case IssueDuplicateOp:
		return "duplicate_op"
	case IssueInvalidOp:
		return "invalid_op"
	case IssueEmptyEdit:
		return "empty_edit"
	case IssueTagsChanged:
		return "tags_changed"
	case IssueAdditiveEdit:
		return "additive_edit"
	case IssueDeleteNotAllowed:
		return "delete_not_allowed"
	default:
		return "unknown"
	}
}

// ValidationIssue describes a single human-readable validation failure on a line operation.
type ValidationIssue struct {
	CueID      int
	LineNumber int
	Kind       IssueKind
	Message    string
	Original   string
	Edited     string
}

// ValidationError collects all validation issues found in a single chunk attempt.
type ValidationError struct {
	ChunkIndex int
	Attempt    int
	Issues     []ValidationIssue
	Cause      error
}

// Error returns a summary of the validation failure.
func (e *ValidationError) Error() string {
	if e == nil {
		return ""
	}
	if len(e.Issues) == 0 {
		return fmt.Sprintf("chunk %d attempt %d: %v", e.ChunkIndex, e.Attempt, e.Unwrap())
	}
	return fmt.Sprintf("chunk %d attempt %d (%d issue(s)): %s", e.ChunkIndex, e.Attempt, len(e.Issues), e.Issues[0].Message)
}

// Unwrap returns the underlying sentinel and cause errors.
func (e *ValidationError) Unwrap() []error {
	if e == nil {
		return nil
	}
	if e.Cause != nil && !errors.Is(e.Cause, ErrValidationFailed) {
		return []error{ErrValidationFailed, e.Cause}
	}
	if e.Cause != nil {
		return []error{e.Cause}
	}
	return []error{ErrValidationFailed}
}

// ModelMessage formats a clear, human-like explanation of every issue so the LLM
// can understand what went wrong and correct its output in the next turn.
func (e *ValidationError) ModelMessage() string {
	if e == nil || len(e.Issues) == 0 {
		return "Your previous response was invalid. Please review the instructions and try again."
	}

	var b strings.Builder
	b.WriteString("I could not apply your previous response because of the following issue(s):\n\n")
	for i, issue := range e.Issues {
		fmt.Fprintf(&b, "%d. %s\n", i+1, issue.Message)
	}
	b.WriteString("\nPlease fix every issue listed above and respond again with the corrected output.")
	return b.String()
}

// ChunkError wraps an error with the 0-based index of the chunk that failed.
type ChunkError struct {
	ChunkIndex int
	Cause      error
}

// Error returns a formatted description of the chunk failure.
func (e *ChunkError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("chunk %d: %v", e.ChunkIndex, e.Cause)
}

// Unwrap returns the underlying cause error.
func (e *ChunkError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
