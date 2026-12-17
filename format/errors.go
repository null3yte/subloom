// Package format provides format detection, codec lookup, and file helpers for subtitle documents.
package format

import (
	"errors"

	"github.com/null3yte/subloom"
)

var (
	// ErrUnsupportedFormat indicates a subtitle format or file extension is not supported.
	ErrUnsupportedFormat = subloom.ErrUnsupportedFormat
	// ErrNilDocument indicates a nil Document was passed to an encode operation.
	ErrNilDocument = errors.New("document is nil")
)
