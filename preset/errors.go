package preset

import "errors"

// ErrInvalidRTLStrategy indicates an unrecognized RTLStrategy value was passed to FixRTL.
var ErrInvalidRTLStrategy = errors.New("invalid RTL strategy")

// ErrInvalidMinGap indicates a negative minimum gap duration was passed to EnsureMinGap.
var ErrInvalidMinGap = errors.New("invalid minimum cue gap")

// ErrInvalidMaxLineLength indicates a non-positive max line length was passed to WrapLongLines.
var ErrInvalidMaxLineLength = errors.New("invalid max line length")

// ErrInvalidDigitFormat indicates an unrecognized DigitFormat value was passed to ConvertDigits.
var ErrInvalidDigitFormat = errors.New("invalid digit format")
