// Package vtt implements decoding and encoding for WebVTT (.vtt) subtitles.
package vtt

import "errors"

var (
	// ErrInvalidHeader indicates the input does not start with a valid WEBVTT header.
	ErrInvalidHeader = errors.New("invalid webvtt header")
	// ErrInvalidTimestamp indicates a cue timestamp is malformed.
	ErrInvalidTimestamp = errors.New("invalid timestamp")
	// ErrInvalidCue indicates a cue block is missing a valid timing line or structure.
	ErrInvalidCue = errors.New("invalid cue")
	// ErrNilDocument indicates a nil Document was passed to Encode.
	ErrNilDocument = errors.New("document is nil")
)
