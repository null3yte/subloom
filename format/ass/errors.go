// Package ass implements decoding and encoding for ASS and SSA subtitle formats.
package ass

import "errors"

var (
	// ErrInvalidTimestamp indicates an ASS/SSA timestamp could not be parsed.
	ErrInvalidTimestamp = errors.New("invalid timestamp")
	// ErrInvalidEvent indicates a malformed Dialogue or Comment event line.
	ErrInvalidEvent = errors.New("invalid event")
	// ErrNilDocument indicates a nil Document was passed to Encode.
	ErrNilDocument = errors.New("document is nil")
)
