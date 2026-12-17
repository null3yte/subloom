package style_test

import (
	"testing"

	"github.com/null3yte/subloom/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRGB(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		r, g, b uint8
		want    style.Color
	}{
		{
			name: "black",
			r:    0,
			g:    0,
			b:    0,
			want: style.Color{R: 0, G: 0, B: 0},
		},
		{
			name: "white",
			r:    255,
			g:    255,
			b:    255,
			want: style.Color{R: 255, G: 255, B: 255},
		},
		{
			name: "distinct channels",
			r:    0x12,
			g:    0x34,
			b:    0xAB,
			want: style.Color{R: 0x12, G: 0x34, B: 0xAB},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := style.RGB(tc.r, tc.g, tc.b)
			is.Equal(tc.want, got)
		})
	}
}

func TestParseHex(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    style.Color
		wantErr error
	}{
		{
			name:  "uppercase with hash",
			input: "#FF00AA",
			want:  style.Color{R: 0xFF, G: 0x00, B: 0xAA},
		},
		{
			name:  "lowercase with hash",
			input: "#ff00aa",
			want:  style.Color{R: 0xFF, G: 0x00, B: 0xAA},
		},
		{
			name:  "mixed case without hash",
			input: "12aBcD",
			want:  style.Color{R: 0x12, G: 0xAB, B: 0xCD},
		},
		{
			name:  "black without hash",
			input: "000000",
			want:  style.Color{R: 0x00, G: 0x00, B: 0x00},
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: style.ErrInvalidHexColor,
		},
		{
			name:    "hash only",
			input:   "#",
			wantErr: style.ErrInvalidHexColor,
		},
		{
			name:    "short three digit hex",
			input:   "#FFF",
			wantErr: style.ErrInvalidHexColor,
		},
		{
			name:    "too long eight digit hex",
			input:   "#FF00AAFF",
			wantErr: style.ErrInvalidHexColor,
		},
		{
			name:    "five chars",
			input:   "12345",
			wantErr: style.ErrInvalidHexColor,
		},
		{
			name:    "non-hex character",
			input:   "#GGGGGG",
			wantErr: style.ErrInvalidHexColor,
		},
		{
			name:    "double hash",
			input:   "##12345",
			wantErr: style.ErrInvalidHexColor,
		},
		{
			name:    "whitespace inside",
			input:   "#12 345",
			wantErr: style.ErrInvalidHexColor,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			got, err := style.ParseHex(tc.input)
			if tc.wantErr != nil {
				must.ErrorIs(err, tc.wantErr)
				is.Zero(got)
				return
			}

			must.NoError(err)
			is.Equal(tc.want, got)
		})
	}
}

func TestMustHex(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		want      style.Color
		wantPanic bool
	}{
		{
			name:  "valid with hash",
			input: "#1a2b3c",
			want:  style.Color{R: 0x1A, G: 0x2B, B: 0x3C},
		},
		{
			name:  "valid without hash",
			input: "ABCDEF",
			want:  style.Color{R: 0xAB, G: 0xCD, B: 0xEF},
		},
		{
			name:      "invalid panics",
			input:     "not-hex",
			wantPanic: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			if tc.wantPanic {
				is.Panics(func() {
					style.MustHex(tc.input)
				})
				return
			}

			is.Equal(tc.want, style.MustHex(tc.input))
		})
	}
}

func TestColorFormatting(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		color      style.Color
		wantHex    string
		wantASSBGR string
	}{
		{
			name:       "black",
			color:      style.RGB(0, 0, 0),
			wantHex:    "#000000",
			wantASSBGR: "&H000000&",
		},
		{
			name:       "white",
			color:      style.RGB(255, 255, 255),
			wantHex:    "#FFFFFF",
			wantASSBGR: "&HFFFFFF&",
		},
		{
			name:       "distinct RGB to verify BGR order",
			color:      style.RGB(0x12, 0x34, 0xAB),
			wantHex:    "#1234AB",
			wantASSBGR: "&HAB3412&",
		},
		{
			name:       "leading zeros preserved",
			color:      style.RGB(0x01, 0x02, 0x0A),
			wantHex:    "#01020A",
			wantASSBGR: "&H0A0201&",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.wantHex, tc.color.Hex())
			is.Equal(tc.wantASSBGR, tc.color.ASSBGR())
		})
	}
}
