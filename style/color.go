package style

import (
	"fmt"
	"strings"
)

const hexDigits = "0123456789ABCDEF"

// Color represents an 8-bit per channel RGB color.
type Color struct {
	R uint8
	G uint8
	B uint8
}

// RGB constructs a Color from red, green, and blue channel values.
func RGB(r, g, b uint8) Color {
	return Color{R: r, G: g, B: b}
}

// ParseHex parses a 6-digit RGB hex string with or without a leading "#".
func ParseHex(raw string) (Color, error) {
	trimmed := strings.TrimPrefix(raw, "#")
	if len(trimmed) != 6 {
		return Color{}, fmt.Errorf("%w: %q", ErrInvalidHexColor, raw)
	}

	r, ok1 := parseHexByte(trimmed[0], trimmed[1])
	g, ok2 := parseHexByte(trimmed[2], trimmed[3])
	b, ok3 := parseHexByte(trimmed[4], trimmed[5])
	if !ok1 || !ok2 || !ok3 {
		return Color{}, fmt.Errorf("%w: %q", ErrInvalidHexColor, raw)
	}

	return Color{R: r, G: g, B: b}, nil
}

func parseHexByte(hi, lo byte) (uint8, bool) {
	h, ok1 := parseHexNibble(hi)
	l, ok2 := parseHexNibble(lo)
	if !ok1 || !ok2 {
		return 0, false
	}
	return h<<4 | l, true
}

func parseHexNibble(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

// MustHex parses a hex color string and panics if it is invalid.
func MustHex(raw string) Color {
	c, err := ParseHex(raw)
	if err != nil {
		panic(err)
	}
	return c
}

// Hex formats the color as an uppercase "#RRGGBB" string.
func (c Color) Hex() string {
	var buf [7]byte
	buf[0] = '#'
	buf[1] = hexDigits[c.R>>4]
	buf[2] = hexDigits[c.R&0x0F]
	buf[3] = hexDigits[c.G>>4]
	buf[4] = hexDigits[c.G&0x0F]
	buf[5] = hexDigits[c.B>>4]
	buf[6] = hexDigits[c.B&0x0F]
	return string(buf[:])
}

// ASSBGR formats the color in uppercase ASS BGR notation ("&HBBGGRR&").
func (c Color) ASSBGR() string {
	var buf [9]byte
	buf[0] = '&'
	buf[1] = 'H'
	buf[2] = hexDigits[c.B>>4]
	buf[3] = hexDigits[c.B&0x0F]
	buf[4] = hexDigits[c.G>>4]
	buf[5] = hexDigits[c.G&0x0F]
	buf[6] = hexDigits[c.R>>4]
	buf[7] = hexDigits[c.R&0x0F]
	buf[8] = '&'
	return string(buf[:])
}
