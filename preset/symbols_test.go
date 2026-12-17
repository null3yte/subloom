package preset_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestSymbolsAndDigitsPresets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rule     subloom.Rule
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name:     "NormalizeMusicSymbols converts alternates, question marks, and quotes",
			rule:     preset.NormalizeMusicSymbols(),
			cues:     []subloom.Cue{makeCue(1, "♫singing♫", "?do re mi?", "''hello''", "#song #")},
			wantCues: [][]string{{"♪ singing ♪", "♪ do re mi ♪", `"hello"`, "#song ♪"}},
		},
		{
			name:     "ConvertDigits to Persian",
			rule:     preset.ConvertDigits(preset.DigitsPersian),
			cues:     []subloom.Cue{makeCue(1, "Chapter 123, year 2026")},
			wantCues: [][]string{{"Chapter ۱۲۳, year ۲۰۲۶"}},
		},
		{
			name:     "ConvertDigits to English",
			rule:     preset.ConvertDigits(preset.DigitsEnglish),
			cues:     []subloom.Cue{makeCue(1, "فصل ۱۲۳، سال ۱۴۰۵")},
			wantCues: [][]string{{"فصل 123، سال 1405"}},
		},
		{
			name:     "NormalizeMusicSymbols preserves multiple question marks",
			rule:     preset.NormalizeMusicSymbols(),
			cues:     []subloom.Cue{makeCue(1, "??", "???")},
			wantCues: [][]string{{"??", "???"}},
		},
		{
			name:     "NormalizeMusicSymbols preserves musical sharp and C#",
			rule:     preset.NormalizeMusicSymbols(),
			cues:     []subloom.Cue{makeCue(1, "She plays in C#.", "I write C# code")},
			wantCues: [][]string{{"She plays in C#.", "I write C# code"}},
		},
		{
			name:     "NormalizeMusicSymbols preserves non-ASCII hashtags",
			rule:     preset.NormalizeMusicSymbols(),
			cues:     []subloom.Cue{makeCue(1, "#ایران")},
			wantCues: [][]string{{"#ایران"}},
		},
		{
			name:     "NormalizeMusicSymbols spaces non-ASCII words around music notes",
			rule:     preset.NormalizeMusicSymbols(),
			cues:     []subloom.Cue{makeCue(1, "♪Café♪", "♪سلام♪")},
			wantCues: [][]string{{"♪ Café ♪", "♪ سلام ♪"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := &subloom.Document{Cues: tc.cues}
			require.NoError(t, tc.rule.Apply(t.Context(), doc))
			assertCueLines(t, doc, tc.wantCues)
		})
	}

	t.Run("ConvertDigits rejects invalid format", func(t *testing.T) {
		t.Parallel()
		doc := &subloom.Document{Cues: []subloom.Cue{makeCue(1, "123")}}
		err := preset.ConvertDigits(preset.DigitFormat(99)).Apply(t.Context(), doc)
		assert.ErrorIs(t, err, preset.ErrInvalidDigitFormat)
	})
}
