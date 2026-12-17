// Package subloom provides core subtitle document types, rules, and weaving pipelines.
package subloom

import "errors"

var (
	// ErrNilDocument indicates a nil Document was passed to a rule or pipeline.
	ErrNilDocument = errors.New("document is nil")
	// ErrNilRule indicates a nil Rule was included in a chain or pipeline.
	ErrNilRule = errors.New("rule is nil")
	// ErrUnsupportedFormat indicates a subtitle format is not supported.
	ErrUnsupportedFormat = errors.New("unsupported subtitle format")
)
