package style_test

import (
	"testing"

	"github.com/null3yte/subloom/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStyleIsZero(t *testing.T) {
	t.Parallel()

	c := style.RGB(10, 20, 30)

	tests := []struct {
		name  string
		style style.Style
		want  bool
	}{
		{
			name:  "zero value",
			style: style.Style{},
			want:  true,
		},
		{
			name:  "color set",
			style: style.Style{Color: &c},
			want:  false,
		},
		{
			name:  "bold set",
			style: style.Style{Bold: true},
			want:  false,
		},
		{
			name:  "italic set",
			style: style.Style{Italic: true},
			want:  false,
		},
		{
			name:  "underline set",
			style: style.Style{Underline: true},
			want:  false,
		},
		{
			name:  "strike set",
			style: style.Style{Strike: true},
			want:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, tc.style.IsZero())
		})
	}
}

func TestStyleClone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input style.Style
	}{
		{
			name:  "zero style",
			input: style.Style{},
		},
		{
			name: "style with color and flags",
			input: style.Style{
				Color:     new(style.RGB(0x11, 0x22, 0x33)),
				Bold:      true,
				Italic:    true,
				Underline: true,
				Strike:    true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			cloned := tc.input.Clone()
			is.Equal(tc.input, cloned)

			if tc.input.Color != nil {
				must.NotNil(cloned.Color)
				is.NotSame(tc.input.Color, cloned.Color)

				cloned.Color.R = 0xFF
				is.NotEqual(tc.input.Color.R, cloned.Color.R)
			} else {
				is.Nil(cloned.Color)
			}
		})
	}
}

func TestStyleMerge(t *testing.T) {
	t.Parallel()

	red := style.RGB(255, 0, 0)
	blue := style.RGB(0, 0, 255)

	tests := []struct {
		name     string
		base     style.Style
		override style.Style
		want     style.Style
	}{
		{
			name:     "both zero",
			base:     style.Style{},
			override: style.Style{},
			want:     style.Style{},
		},
		{
			name:     "override color nil keeps base color",
			base:     style.Style{Color: &red, Bold: true},
			override: style.Style{Italic: true},
			want:     style.Style{Color: &red, Bold: true, Italic: true},
		},
		{
			name:     "override color replaces base color",
			base:     style.Style{Color: &red, Underline: true},
			override: style.Style{Color: &blue, Strike: true},
			want:     style.Style{Color: &blue, Underline: true, Strike: true},
		},
		{
			name:     "override color sets color when base is nil",
			base:     style.Style{Bold: true},
			override: style.Style{Color: &blue},
			want:     style.Style{Color: &blue, Bold: true},
		},
		{
			name: "bools OR-merge",
			base: style.Style{
				Bold:      true,
				Italic:    false,
				Underline: true,
				Strike:    false,
			},
			override: style.Style{
				Bold:      false,
				Italic:    true,
				Underline: false,
				Strike:    true,
			},
			want: style.Style{
				Bold:      true,
				Italic:    true,
				Underline: true,
				Strike:    true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			merged := tc.base.Merge(tc.override)
			is.Equal(tc.want, merged)

			if tc.override.Color != nil {
				must.NotNil(merged.Color)
				is.NotSame(tc.override.Color, merged.Color)
			}
			if tc.base.Color != nil && tc.override.Color == nil {
				must.NotNil(merged.Color)
				is.NotSame(tc.base.Color, merged.Color)
			}
		})
	}
}
