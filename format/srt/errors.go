// Package srt implements SubRip (.srt) subtitle decoding and encoding.
package srt

import "errors"

var (
	// ErrInvalidTimestamp indicates a malformed SRT timestamp or timing range.
	ErrInvalidTimestamp = errors.New("invalid timestamp")
	// ErrInvalidCue indicates a malformed SRT cue block or invalid I/O target.
	ErrInvalidCue = errors.New("invalid cue")
	// ErrNilDocument indicates a nil Document was passed to Encode.
	ErrNilDocument = errors.New("document is nil")
)
