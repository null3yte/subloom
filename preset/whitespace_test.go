package preset_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestCleanWhitespace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cues     []subloom.Cue
		wantCues [][]string
	}{
		{
			name: "trims edges and collapses spaces and tabs",
			cues: []subloom.Cue{
				makeCue(1, "  hello   world\t\t!  "),
				makeCue(2, "\t  foo\t bar   baz \t"),
			},
			wantCues: [][]string{
				{"hello world !"},
				{"foo bar baz"},
			},
		},
		{
			name: "deletes blank lines and prunes empty cues",
			cues: []subloom.Cue{
				makeCue(1, "   \t  "),
				makeCue(2, "line one", "   ", "line two"),
				makeCue(3, ""),
			},
			wantCues: [][]string{
				{"line one", "line two"},
			},
		},
		{
			name: "preserves comment cues and drawing lines",
			cues: []subloom.Cue{
				{Index: 1, Comment: true, Lines: []subloom.Line{subloom.NewLine("  keep   spaces  ")}},
				{Index: 2, Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "   "}}, true)}},
			},
			wantCues: [][]string{
				{"  keep   spaces  "},
				{"   "},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			doc := &subloom.Document{Cues: tc.cues}
			err := preset.CleanWhitespace().Apply(context.Background(), doc)
			must.NoError(err)

			must.Len(doc.Cues, len(tc.wantCues))
			for i, wantLines := range tc.wantCues {
				gotLines := make([]string, len(doc.Cues[i].Lines))
				for j := range doc.Cues[i].Lines {
					gotLines[j] = doc.Cues[i].Lines[j].PlainText()
				}
				is.Equal(wantLines, gotLines)
			}
		})
	}

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		err := preset.CleanWhitespace().Apply(context.Background(), nil)
		is.ErrorIs(err, subloom.ErrNilDocument)
	})
}

func TestStripControlChars(t *testing.T) {
	t.Parallel()

	doc := &subloom.Document{
		Cues: []subloom.Cue{
			makeCue(1, "\u200EHello\u00A0world\u200F", "\u202A\u202Btest\u202C\u202D\u202E"),
			{Index: 2, Comment: true, Lines: []subloom.Line{subloom.NewLine("\u200Fcomment")}},
		},
	}

	require.NoError(t, preset.StripControlChars().Apply(t.Context(), doc))
	assertCueLines(t, doc, [][]string{
		{"Hello world", "test"},
		{"\u200Fcomment"},
	})

	t.Run("strips directional isolates added by RTLIsolate", func(t *testing.T) {
		t.Parallel()
		d := &subloom.Document{
			Cues: []subloom.Cue{makeCue(1, "\u2067سلام\u2069")},
		}
		require.NoError(t, preset.StripControlChars().Apply(t.Context(), d))
		assertCueLines(t, d, [][]string{{"سلام"}})
	})
}
