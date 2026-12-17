// Package tags simplifies native subtitle inline tags into numbered placeholders and restores them.
package tags

import (
	"errors"
	"fmt"
)

var (
	// ErrNilDocument indicates a nil Document was passed to Restore.
	ErrNilDocument = errors.New("document is nil")
	// ErrUnknownPlaceholder indicates an unrecognized tag placeholder was encountered during strict restore.
	ErrUnknownPlaceholder = errors.New("unknown tag placeholder")
	// ErrUnclosedPlaceholder indicates a paired tag placeholder was missing its matching counterpart.
	ErrUnclosedPlaceholder = errors.New("unclosed tag placeholder")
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
