// Package tags simplifies native subtitle inline tags into minimal numbered
// placeholders, validates edited or translated text against the simplified
// source snapshot, and restores placeholders back to their original native segments.
package tags

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrNilDocument indicates a nil Document was passed to Restore or ValidateDocument.
	ErrNilDocument = errors.New("document is nil")
	// ErrUnknownPlaceholder indicates an unrecognized tag placeholder was encountered during strict restore.
	ErrUnknownPlaceholder = errors.New("unknown tag placeholder")
	// ErrUnclosedPlaceholder indicates a paired tag placeholder was missing its matching counterpart.
	ErrUnclosedPlaceholder = errors.New("unclosed tag placeholder")
	// ErrValidationFailed indicates edited or translated text failed placeholder validation.
	ErrValidationFailed = errors.New("tag validation failed")
)

// RestoreError describes a placeholder restoration failure within a specific cue.
type RestoreError struct {
	CueIndex    int
	Placeholder string
	Cause       error
}

// Error returns a formatted description of the restoration error.
func (e *RestoreError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("cue %d placeholder %q: %v", e.CueIndex, e.Placeholder, e.Cause)
}

// Unwrap returns the underlying sentinel error cause.
func (e *RestoreError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// IssueKind classifies a placeholder validation problem found in edited or translated text.
type IssueKind uint8

const (
	// IssueUnknown indicates an unspecified validation issue.
	IssueUnknown IssueKind = iota
	// IssueMissingTag indicates an expected placeholder from the source cue was dropped or appeared too few times.
	IssueMissingTag
	// IssueEmptyTag indicates a paired placeholder wrapped no visible text when the source span had text.
	IssueEmptyTag
	// IssueUnexpectedTag indicates a placeholder does not exist in the source cue or closed a standalone tag.
	IssueUnexpectedTag
	// IssueUnbalancedTag indicates a paired placeholder was unclosed, stray, or improperly nested.
	IssueUnbalancedTag
)

var issueKindNames = map[IssueKind]string{
	IssueUnknown:       "unknown",
	IssueMissingTag:    "missing_tag",
	IssueEmptyTag:      "empty_tag",
	IssueUnexpectedTag: "unexpected_tag",
	IssueUnbalancedTag: "unbalanced_tag",
}

// String returns the canonical snake_case name of k.
func (k IssueKind) String() string {
	if name, ok := issueKindNames[k]; ok {
		return name
	}
	return "unknown"
}

// ValidationIssue describes a single placeholder mismatch between a source cue
// snapshot and edited or translated text.
type ValidationIssue struct {
	CueIndex   int
	Kind       IssueKind
	Tag        string
	SourceCue  string
	SourceSpan string
	SourceText string
	Message    string
}

// ValidationError reports one or more human-readable placeholder validation issues.
type ValidationError struct {
	Issues []ValidationIssue
}

// Error joins all issue messages with newlines for direct human or LLM feedback.
func (e *ValidationError) Error() string {
	if e == nil || len(e.Issues) == 0 {
		return ""
	}
	parts := make([]string, len(e.Issues))
	for i, iss := range e.Issues {
		parts[i] = iss.Message
	}
	return strings.Join(parts, "\n")
}

// Unwrap returns ErrValidationFailed for errors.Is checks.
func (e *ValidationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return ErrValidationFailed
}
