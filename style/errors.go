// Package style defines color and text styling primitives for subtitle rendering.
package style

import "errors"

// ErrInvalidHexColor indicates a malformed RGB hex color string.
var ErrInvalidHexColor = errors.New("invalid hex color")
