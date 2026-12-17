package preset_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestRemoveBracketed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name:     "removes bracketed cue",
			cues:     []subloom.Cue{makeCue(1, "[sighs]"), makeCue(2, "Hello there.")},
			wantCues: [][]string{{"Hello there."}},
		},
		{
			name: "strips inline bracketed speaker and trailing annotation",
			cues: []subloom.Cue{
				makeCue(1, "[Speaker 002] Yeah, it's good [chuckles]"),
			},
			wantCues: [][]string{{"Yeah, it's good"}},
		},
		{
			name: "prunes only bracketed line from multi line cue",
			cues: []subloom.Cue{
				makeCue(1, "[door slams]", "Come in!"),
			},
			wantCues: [][]string{{"Come in!"}},
		},
		{
			name: "prunes cue when inline brackets leave only whitespace",
			cues: []subloom.Cue{
				makeCue(1, "[sighs]   [coughs]"),
				makeCue(2, "Kept."),
			},
			wantCues: [][]string{{"Kept."}},
		},
		{
			name: "removes multi line bracketed cue",
			cues: []subloom.Cue{
				makeCue(1, "[DOOR CREAKS OPEN", "AND SLAMS SHUT]"),
				makeCue(2, "Kept."),
			},
			wantCues: [][]string{{"Kept."}},
		},
		{
			name: "strips multi line bracketed span and keeps trailing dialogue",
			cues: []subloom.Cue{
				makeCue(1, "[quietly", "whispering] Wait a second."),
			},
			wantCues: [][]string{{"Wait a second."}},
		},
		{
			name: "strips brackets at both ends across multiple dialogue lines",
			cues: []subloom.Cue{
				makeCue(1, "[Speaker 002] Yeah, it's good", "and still good [chuckles]"),
			},
			wantCues: [][]string{{"Yeah, it's good", "and still good"}},
		},
		{
			name: "preserves comment cues and drawing lines",
			cues: []subloom.Cue{
				{Index: 1, Comment: true, Lines: []subloom.Line{subloom.NewLine("[comment]")}},
				{Index: 2, Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "[drawing]"}}, true)}},
			},
			wantCues: [][]string{{"[comment]"}, {"[drawing]"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := &subloom.Document{Cues: tc.cues}
			require.NoError(t, preset.RemoveBracketed().Apply(t.Context(), doc))
			assertCueLines(t, doc, tc.wantCues)
		})
	}
}

func TestRemoveParenthesized(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name:     "removes parenthesized cue with surrounding spaces",
			cues:     []subloom.Cue{makeCue(1, "  (coughing loudly)  "), makeCue(2, "Are you okay?")},
			wantCues: [][]string{{"Are you okay?"}},
		},
		{
			name: "strips inline parenthesized annotations at both ends",
			cues: []subloom.Cue{
				makeCue(1, "(sighs) Yeah, it's good (chuckles)"),
			},
			wantCues: [][]string{{"Yeah, it's good"}},
		},
		{
			name: "prunes only parenthesized line from multi line cue",
			cues: []subloom.Cue{
				makeCue(1, "(door slams)", "Come in!"),
			},
			wantCues: [][]string{{"Come in!"}},
		},
		{
			name: "prunes cue when inline parentheses leave only whitespace",
			cues: []subloom.Cue{
				makeCue(1, "(sighs)   (coughs)"),
				makeCue(2, "Kept."),
			},
			wantCues: [][]string{{"Kept."}},
		},
		{
			name: "removes multi line parenthesized cue",
			cues: []subloom.Cue{
				makeCue(1, "(DOOR CREAKS OPEN", "AND SLAMS SHUT)"),
				makeCue(2, "Kept."),
			},
			wantCues: [][]string{{"Kept."}},
		},
		{
			name: "strips multi line parenthesized span and keeps trailing dialogue",
			cues: []subloom.Cue{
				makeCue(1, "(quietly", "whispering) Wait a second."),
			},
			wantCues: [][]string{{"Wait a second."}},
		},
		{
			name: "preserves comment cues and drawing lines",
			cues: []subloom.Cue{
				{Index: 1, Comment: true, Lines: []subloom.Line{subloom.NewLine("(comment)")}},
				{Index: 2, Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "(drawing)"}}, true)}},
			},
			wantCues: [][]string{{"(comment)"}, {"(drawing)"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := &subloom.Document{Cues: tc.cues}
			require.NoError(t, preset.RemoveParenthesized().Apply(t.Context(), doc))
			assertCueLines(t, doc, tc.wantCues)
		})
	}
}

func TestRemoveMusicNotes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name:     "removes eighth note music cue",
			cues:     []subloom.Cue{makeCue(1, "♪ singing softly ♪"), makeCue(2, "Nice song.")},
			wantCues: [][]string{{"Nice song."}},
		},
		{
			name:     "removes beamed note music cue",
			cues:     []subloom.Cue{makeCue(1, "♫ instrumental ♫"), makeCue(2, "Done.")},
			wantCues: [][]string{{"Done."}},
		},
		{
			name: "strips inline music note annotations",
			cues: []subloom.Cue{
				makeCue(1, "♪ humming ♪ Yeah, it's good ♪ humming ♪"),
			},
			wantCues: [][]string{{"Yeah, it's good"}},
		},
		{
			name: "removes inline music lines wrapping dialogue",
			cues: []subloom.Cue{
				makeCue(1, "♪ intro ♪", "Hey! I'm back!", "♪ outro ♪"),
			},
			wantCues: [][]string{{"Hey! I'm back!"}},
		},
		{
			name: "removes multi line eighth note music cue",
			cues: []subloom.Cue{
				makeCue(1, "♪ singing line one", "and line two ♪"),
				makeCue(2, "Kept."),
			},
			wantCues: [][]string{{"Kept."}},
		},
		{
			name: "removes multi line beamed note music cue",
			cues: []subloom.Cue{
				makeCue(1, "♫ instrumental", "continues ♫"),
				makeCue(2, "Kept."),
			},
			wantCues: [][]string{{"Kept."}},
		},
		{
			name: "removes multi line music span and keeps following dialogue line",
			cues: []subloom.Cue{
				makeCue(1, "♪ singing line one", "and line two ♪", "Hey! I'm back!"),
			},
			wantCues: [][]string{{"Hey! I'm back!"}},
		},
		{
			name: "preserves comment cues and drawing lines",
			cues: []subloom.Cue{
				{Index: 1, Comment: true, Lines: []subloom.Line{subloom.NewLine("♪ comment ♪")}},
				{Index: 2, Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "♫ drawing ♫"}}, true)}},
			},
			wantCues: [][]string{{"♪ comment ♪"}, {"♫ drawing ♫"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := &subloom.Document{Cues: tc.cues}
			require.NoError(t, preset.RemoveMusicNotes().Apply(t.Context(), doc))
			assertCueLines(t, doc, tc.wantCues)
		})
	}
}

func TestRemoveSpeakerLabels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name: "removes speaker label only lines",
			cues: []subloom.Cue{
				makeCue(1, "JOHN:"),
				makeCue(2, "DR. SMITH:"),
				makeCue(3, "O'CONNOR:"),
				makeCue(4, "MARY-JANE 2:  "),
				makeCue(5, "Actual dialogue."),
			},
			wantCues: [][]string{{"Actual dialogue."}},
		},
		{
			name: "keeps speaker label followed by dialogue and lowercase colon",
			cues: []subloom.Cue{
				makeCue(1, "JOHN: Hello!"),
				makeCue(2, "note:"),
			},
			wantCues: [][]string{{"JOHN: Hello!"}, {"note:"}},
		},
		{
			name: "prunes speaker label line from multi line cue",
			cues: []subloom.Cue{
				makeCue(1, "JOHN:", "Hello there"),
			},
			wantCues: [][]string{{"Hello there"}},
		},
		{
			name: "preserves comment cues and drawing lines",
			cues: []subloom.Cue{
				{Index: 1, Comment: true, Lines: []subloom.Line{subloom.NewLine("JOHN:")}},
				{Index: 2, Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "JOHN:"}}, true)}},
			},
			wantCues: [][]string{{"JOHN:"}, {"JOHN:"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := &subloom.Document{Cues: tc.cues}
			require.NoError(t, preset.RemoveSpeakerLabels().Apply(t.Context(), doc))
			assertCueLines(t, doc, tc.wantCues)
		})
	}
}

func TestAnnotationPresetsGuards(t *testing.T) {
	t.Parallel()

	rules := []struct {
		name string
		rule subloom.Rule
		text string
	}{
		{name: "RemoveBracketed", rule: preset.RemoveBracketed(), text: "[sighs]"},
		{name: "RemoveParenthesized", rule: preset.RemoveParenthesized(), text: "(sighs)"},
		{name: "RemoveMusicNotes", rule: preset.RemoveMusicNotes(), text: "♪ singing ♪"},
		{name: "RemoveSpeakerLabels", rule: preset.RemoveSpeakerLabels(), text: "JOHN:"},
	}

	for _, tc := range rules {
		t.Run(tc.name+"/nil document returns ErrNilDocument", func(t *testing.T) {
			t.Parallel()
			err := tc.rule.Apply(context.Background(), nil)
			assert.ErrorIs(t, err, subloom.ErrNilDocument)
		})

		t.Run(tc.name+"/cancelled context returns context error", func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			doc := &subloom.Document{Cues: []subloom.Cue{makeCue(1, tc.text)}}
			err := tc.rule.Apply(ctx, doc)
			assert.ErrorIs(t, err, context.Canceled)
		})
	}
}

func TestAnnotationPresets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rule     subloom.Rule
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name:     "RemoveBracketed strips brackets only and leaves parens and music",
			rule:     preset.RemoveBracketed(),
			cues:     []subloom.Cue{makeCue(1, "[sighs] Hello (on screen)", "♪ music ♪"), makeCue(2, "[door", "slams]"), makeCue(3, "[only]")},
			wantCues: [][]string{{"Hello (on screen)", "♪ music ♪"}},
		},
		{
			name:     "RemoveParenthesized strips parens only and leaves brackets",
			rule:     preset.RemoveParenthesized(),
			cues:     []subloom.Cue{makeCue(1, "(whispers) [SFX] Hello"), makeCue(2, "(multi", "line)"), makeCue(3, "(only)")},
			wantCues: [][]string{{"[SFX] Hello"}},
		},
		{
			name:     "RemoveMusicNotes strips music spans only",
			rule:     preset.RemoveMusicNotes(),
			cues:     []subloom.Cue{makeCue(1, "♪ singing ♪ [sighs] (note)"), makeCue(2, "♫ multi", "line ♫"), makeCue(3, "♪ only ♪")},
			wantCues: [][]string{{"[sighs] (note)"}},
		},
		{
			name:     "RemoveSpeakerLabels strips uppercase speaker lines only",
			rule:     preset.RemoveSpeakerLabels(),
			cues:     []subloom.Cue{makeCue(1, "JOHN:", "Hello there"), makeCue(2, "NARRATOR:"), makeCue(3, "John: inline")},
			wantCues: [][]string{{"Hello there"}, {"John: inline"}},
		},
		{
			name:     "RemoveSpeakerLabels strips uppercase Unicode speaker labels",
			rule:     preset.RemoveSpeakerLabels(),
			cues:     []subloom.Cue{makeCue(1, "JOSÉ:", "Hello there")},
			wantCues: [][]string{{"Hello there"}},
		},
		{
			name:     "RemoveMusicNotes strips mixed music note delimiters",
			rule:     preset.RemoveMusicNotes(),
			cues:     []subloom.Cue{makeCue(1, "♪ Singing in the rain ♫")},
			wantCues: [][]string{},
		},
		{
			name:     "RemoveBracketed strips nested brackets cleanly",
			rule:     preset.RemoveBracketed(),
			cues:     []subloom.Cue{makeCue(1, "[sighs [softly]] Hello")},
			wantCues: [][]string{{"Hello"}},
		},
		{
			name:     "RemoveBracketed does not leave dangling hyphen when dialogue line was bracket-only",
			rule:     preset.RemoveBracketed(),
			cues:     []subloom.Cue{makeCue(1, "- [sighs]", "- I'm fine.")},
			wantCues: [][]string{{"I'm fine."}},
		},
		{
			name:     "RemoveParenthesized does not leave dangling hyphen when dialogue line was paren-only",
			rule:     preset.RemoveParenthesized(),
			cues:     []subloom.Cue{makeCue(1, "- (sighs)", "- I'm fine.")},
			wantCues: [][]string{{"I'm fine."}},
		},
		{
			name:     "RemoveParenthesized strips nested parentheses cleanly",
			rule:     preset.RemoveParenthesized(),
			cues:     []subloom.Cue{makeCue(1, "(sighs (softly)) Hello")},
			wantCues: [][]string{{"Hello"}},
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
