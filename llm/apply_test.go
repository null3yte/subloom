package llm_test

import (
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/llm"
	"github.com/null3yte/subloom/tags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyOperations(t *testing.T) {
	t.Parallel()

	t.Run("rejects nil document", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		_, err := llm.ApplyOperations(nil, nil, llm.ApplyOptions{})
		must.ErrorIs(err, llm.ErrNilDocument)
	})

	t.Run("edits, deletes, prunes empty cues, and leaves input untouched", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewLine("[SIGHS]"),
						subloom.NewLine("Hello world"),
					},
				},
				{
					Index: 2,
					Lines: []subloom.Line{
						subloom.NewLine("[DOOR SLAMS]"),
					},
				},
				{
					Index:   3,
					Comment: true,
					Lines:   []subloom.Line{subloom.NewLine("Keep comment")},
				},
			},
		}

		out, err := llm.ApplyOperations(doc, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpDeleteLine},
			{CueID: 1, LineNumber: 2, Op: llm.OpEditLine, Text: "Hello"},
			{CueID: 2, LineNumber: 1, Op: llm.OpDeleteLine},
		}, llm.ApplyOptions{TagMode: llm.TagModeOriginal})
		must.NoError(err)

		// Original document must remain unchanged.
		must.Len(doc.Cues, 3)
		must.Len(doc.Cues[0].Lines, 2)
		is.Equal("Hello world", doc.Cues[0].Lines[1].PlainText())

		// Cue 2 was pruned because its only line was deleted; cue 1 & comment cue 3 remain.
		must.Len(out.Cues, 2)
		must.Len(out.Cues[0].Lines, 1)
		is.Equal("Hello", out.Cues[0].Lines[0].PlainText())
		is.True(out.Cues[1].Comment)
	})

	t.Run("restores simplified tags and enforces strict policy", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		rawDoc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
							{Kind: subloom.SegmentText, Text: "Hello"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
							{Kind: subloom.SegmentText, Text: " [SIGHS] world"},
						}, false),
					},
				},
			},
		}

		simplified, table := tags.Simplify(rawDoc)

		out, err := llm.ApplyOperations(simplified, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "<t1>Hello</t1> world"},
		}, llm.ApplyOptions{
			TagMode:                llm.TagModeSimplified,
			EnforceTagPreservation: true,
			Table:                  table,
		})
		must.NoError(err)
		is.Equal("<i>Hello</i> world", llm.RenderLine(out.Cues[0].Lines[0]))

		// Unclosed placeholder under strict restoration returns an error.
		_, err = llm.ApplyOperations(simplified, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "<t1>Hello world"},
		}, llm.ApplyOptions{
			TagMode:                llm.TagModeSimplified,
			EnforceTagPreservation: true,
			Table:                  table,
		})
		must.Error(err)
	})

	t.Run("rejects invalid cue, line, drawing, and unsupported op", func(t *testing.T) {
		t.Parallel()

		doc := &subloom.Document{
			Format: subloom.FormatASS,
			Cues: []subloom.Cue{
				{Comment: true, Lines: []subloom.Line{subloom.NewLine("comment")}},
				{Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "m 0 0"}}, true),
					subloom.NewLine("dialogue"),
				}},
			},
		}

		tests := []struct {
			name string
			op   llm.LineOperation
		}{
			{name: "cue out of range low", op: llm.LineOperation{CueID: 0, LineNumber: 1, Op: llm.OpDeleteLine}},
			{name: "cue out of range high", op: llm.LineOperation{CueID: 9, LineNumber: 1, Op: llm.OpDeleteLine}},
			{name: "comment cue", op: llm.LineOperation{CueID: 1, LineNumber: 1, Op: llm.OpDeleteLine}},
			{name: "line out of range", op: llm.LineOperation{CueID: 2, LineNumber: 5, Op: llm.OpDeleteLine}},
			{name: "drawing line", op: llm.LineOperation{CueID: 2, LineNumber: 1, Op: llm.OpDeleteLine}},
			{name: "unsupported op", op: llm.LineOperation{CueID: 2, LineNumber: 2, Op: llm.OperationKind("replace")}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				must := require.New(t)

				_, err := llm.ApplyOperations(doc, []llm.LineOperation{tt.op}, llm.ApplyOptions{})
				must.ErrorIs(err, llm.ErrValidationFailed)
			})
		}
	})
}
