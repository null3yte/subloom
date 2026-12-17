package preset_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestDialoguePresets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rule     subloom.Rule
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name:     "RemoveDoubleGreaterThan strips single and converts multi to hyphens",
			rule:     preset.RemoveDoubleGreaterThan(),
			cues:     []subloom.Cue{makeCue(1, ">> Hello there"), makeCue(2, ">> First", ">> Second")},
			wantCues: [][]string{{"Hello there"}, {"- First", "- Second"}},
		},
		{
			name:     "SplitInlineDialogue splits inline dialogue onto separate lines",
			rule:     preset.SplitInlineDialogue(),
			cues:     []subloom.Cue{makeCue(1, "Hello. - Hi there!"), makeCue(2, "well-known fact")},
			wantCues: [][]string{{"Hello.", "- Hi there!"}, {"well-known fact"}},
		},
		{
			name:     "FixRunOnHyphens removes superfluous hyphen on single and run-on lines",
			rule:     preset.FixRunOnHyphens(),
			cues:     []subloom.Cue{makeCue(1, "- Single line"), makeCue(2, "- Continuing thought", "next line"), makeCue(3, "- First speaker.", "- Second speaker.")},
			wantCues: [][]string{{"Single line"}, {"Continuing thought", "next line"}, {"- First speaker.", "- Second speaker."}},
		},
		{
			name:     "WrapLongLines splits long single line into two balanced lines",
			rule:     preset.WrapLongLines(preset.DefaultMaxLineLength),
			cues:     []subloom.Cue{makeCue(1, "This is a fairly long subtitle line that should wrap cleanly"), makeCue(2, "Short line")},
			wantCues: [][]string{{"This is a fairly long subtitle", "line that should wrap cleanly"}, {"Short line"}},
		},
		{
			name:     "SplitInlineDialogue preserves negative numbers",
			rule:     preset.SplitInlineDialogue(),
			cues:     []subloom.Cue{makeCue(1, "The temperature is -5 degrees outside.")},
			wantCues: [][]string{{"The temperature is -5 degrees outside."}},
		},
		{
			name:     "SplitInlineDialogue preserves interrupted speech ending with hyphen",
			rule:     preset.SplitInlineDialogue(),
			cues:     []subloom.Cue{makeCue(1, "I was going to -")},
			wantCues: [][]string{{"I was going to -"}},
		},
		{
			name:     "SplitInlineDialogue preserves double dashes and splits messy inline dialogue",
			rule:     preset.SplitInlineDialogue(),
			cues:     []subloom.Cue{makeCue(1, "Wait -- what?"), makeCue(2, "- سلام - هی! چطوری"), makeCue(3, "Hello. -Hi!")},
			wantCues: [][]string{{"Wait -- what?"}, {"- سلام", "- هی! چطوری"}, {"Hello.", "- Hi!"}},
		},
		{
			name:     "FixRunOnHyphens keeps dialogue hyphen after quoted sentence ending",
			rule:     preset.FixRunOnHyphens(),
			cues:     []subloom.Cue{makeCue(1, `He said, "Stop."`, "- I can't.")},
			wantCues: [][]string{{`He said, "Stop."`, "- I can't."}},
		},
		{
			name:     "FixRunOnHyphens keeps dialogue hyphen after Persian question mark",
			rule:     preset.FixRunOnHyphens(),
			cues:     []subloom.Cue{makeCue(1, "کجا می\u200cروی؟", "- خانه.")},
			wantCues: [][]string{{"کجا می\u200cروی؟", "- خانه."}},
		},
		{
			name:     "WrapLongLines wraps long two-word line when each word fits maxLength",
			rule:     preset.WrapLongLines(preset.DefaultMaxLineLength),
			cues:     []subloom.Cue{makeCue(1, "Congratulations, supercalifragilisticexpialidocious!")},
			wantCues: [][]string{{"Congratulations,", "supercalifragilisticexpialidocious!"}},
		},
		{
			name:     "WrapLongLines handles tab-separated words",
			rule:     preset.WrapLongLines(preset.DefaultMaxLineLength),
			cues:     []subloom.Cue{makeCue(1, "This\tis\ta\tfairly\tlong\tsubtitle\tline\tthat\tshould\twrap")},
			wantCues: [][]string{{"This\tis\ta\tfairly\tlong", "subtitle\tline\tthat\tshould\twrap"}},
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

	t.Run("WrapLongLines rejects non-positive maxLength", func(t *testing.T) {
		t.Parallel()
		doc := &subloom.Document{Cues: []subloom.Cue{makeCue(1, "hello")}}
		err := preset.WrapLongLines(0).Apply(t.Context(), doc)
		assert.ErrorIs(t, err, preset.ErrInvalidMaxLineLength)
	})
}
