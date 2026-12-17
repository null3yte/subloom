package preset_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestPunctuationPresets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rule     subloom.Rule
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name:     "FixDoubleDash replaces double hyphens with ellipses",
			rule:     preset.FixDoubleDash(),
			cues:     []subloom.Cue{makeCue(1, "Wait-- what?", "Stop--")},
			wantCues: [][]string{{"Wait... what?", "Stop..."}},
		},
		{
			name:     "FixDuplicateCommas collapses English and Persian commas",
			rule:     preset.FixDuplicateCommas(),
			cues:     []subloom.Cue{makeCue(1, "Hello,, world", "سلام،، دنیا،،،")},
			wantCues: [][]string{{"Hello, world", "سلام، دنیا،"}},
		},
		{
			name:     "FixUnneededPeriods cleans stray periods around ? and ! but keeps ellipses",
			rule:     preset.FixUnneededPeriods(),
			cues:     []subloom.Cue{makeCue(1, "Really.? Yes!. Wait...?", "No..!")},
			wantCues: [][]string{{"Really? Yes! Wait...?", "No..!"}},
		},
		{
			name:     "FixPunctuationSpacing strips spaces before punctuation and adds after sentence enders",
			rule:     preset.FixPunctuationSpacing(),
			cues:     []subloom.Cue{makeCue(1, "Hello , world !How are you ?")},
			wantCues: [][]string{{"Hello, world! How are you?"}},
		},
		{
			name:     "RemoveLeadingEllipses strips leading ellipses",
			rule:     preset.RemoveLeadingEllipses(),
			cues:     []subloom.Cue{makeCue(1, "...and then", "  ... next", "keep...")},
			wantCues: [][]string{{"and then", "next", "keep..."}},
		},
		{
			name:     "RemoveTrailingEllipses strips trailing ellipses but not four dots",
			rule:     preset.RemoveTrailingEllipses(),
			cues:     []subloom.Cue{makeCue(1, "Wait...", "...keep", "Hmm....")},
			wantCues: [][]string{{"Wait", "...keep", "Hmm...."}},
		},
		{
			name:     "RemoveTrailingPeriod strips single trailing period only",
			rule:     preset.RemoveTrailingPeriod(),
			cues:     []subloom.Cue{makeCue(1, "Done.", "Wait...", "Double..")},
			wantCues: [][]string{{"Done", "Wait...", "Double.."}},
		},
		{
			name:     "FixUnneededPeriods preserves ellipsis after question or exclamation mark",
			rule:     preset.FixUnneededPeriods(),
			cues:     []subloom.Cue{makeCue(1, "What?...", "No!...")},
			wantCues: [][]string{{"What?...", "No!..."}},
		},
		{
			name:     "FixPunctuationSpacing preserves initialisms like U.S.A. and F.B.I.",
			rule:     preset.FixPunctuationSpacing(),
			cues:     []subloom.Cue{makeCue(1, "I work at the F.B.I. in the U.S.A.")},
			wantCues: [][]string{{"I work at the F.B.I. in the U.S.A."}},
		},
		{
			name:     "FixPunctuationSpacing inserts space after initialism followed by capitalized word",
			rule:     preset.FixPunctuationSpacing(),
			cues:     []subloom.Cue{makeCue(1, "He joined the F.B.I.Today.Sentence A.Next")},
			wantCues: [][]string{{"He joined the F.B.I. Today. Sentence A. Next"}},
		},
		{
			name:     "FixDoubleDash does not corrupt triple hyphens",
			rule:     preset.FixDoubleDash(),
			cues:     []subloom.Cue{makeCue(1, "Wait---what?")},
			wantCues: [][]string{{"Wait...what?"}},
		},
		{
			name:     "FixDoubleDash converts trailing long dashes to ellipses while keeping mid-line dashes",
			rule:     preset.FixDoubleDash(),
			cues:     []subloom.Cue{makeCue(1, "I was going to—", "Wait – ", "Stop―", "2020–2025", "He's—wait")},
			wantCues: [][]string{{"I was going to...", "Wait...", "Stop...", "2020–2025", "He's—wait"}},
		},
		{
			name:     "RemoveTrailingPeriod preserves trailing initialism",
			rule:     preset.RemoveTrailingPeriod(),
			cues:     []subloom.Cue{makeCue(1, "I live in the U.S.")},
			wantCues: [][]string{{"I live in the U.S."}},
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
}
