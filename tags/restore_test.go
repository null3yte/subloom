package tags_test

import (
	"errors"
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/style"
	"github.com/null3yte/subloom/tags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestore_NilDocument(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	_, table := tags.Simplify(nil)
	out, err := table.Restore(nil, tags.RestoreStrict)
	is.Nil(out)
	is.ErrorIs(err, tags.ErrNilDocument)
}

func TestRestore_RoundTripSegmentedAndPlainText(t *testing.T) {
	t.Parallel()

	line := subloom.NewSegmentedLine([]subloom.Segment{
		{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
		{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
		{Kind: subloom.SegmentText, Text: "Hello "},
		{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
		{Kind: subloom.SegmentText, Text: "world"},
		{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
		{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
	}, false)
	line.ApplyStyle(style.Style{Bold: true})

	orig := &subloom.Document{
		Format: subloom.FormatSRT,
		Cues: []subloom.Cue{
			{Index: 1, Lines: []subloom.Line{line}},
			{
				Index: 2,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "u", RawTag: "<u>"},
						{Kind: subloom.SegmentText, Text: "Second"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "u", RawTag: "</u>"},
					}, false),
				},
			},
		},
	}

	t.Run("round-trip segmented document PerCue", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		simplified, table := tags.Simplify(orig)
		restored, err := table.Restore(simplified, tags.RestoreStrict)
		must.NoError(err)
		must.NotNil(restored)

		is.Equal(orig.Cues[0].Lines[0].Segments(), restored.Cues[0].Lines[0].Segments())
		is.Equal(orig.Cues[1].Lines[0].Segments(), restored.Cues[1].Lines[0].Segments())
		is.True(restored.Cues[0].Lines[0].Style().Bold)
	})

	t.Run("restore from PlainText placeholders", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		_, table := tags.Simplify(orig, tags.PerDocument(), tags.WithPrefix("tag"))

		translated := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewLine("<tag1><tag2>Hola <tag3>mundo</tag3></tag2>"),
					},
				},
				{
					Index: 2,
					Lines: []subloom.Line{
						subloom.NewLine("<tag4>Segundo</tag4>"),
					},
				},
			},
		}

		restored, err := table.Restore(translated, tags.RestoreStrict)
		must.NoError(err)
		must.NotNil(restored)

		wantCue0 := []subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
			{Kind: subloom.SegmentText, Text: "Hola "},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
			{Kind: subloom.SegmentText, Text: "mundo"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
		}
		is.Equal(wantCue0, restored.Cues[0].Lines[0].Segments())
		is.Equal("Segundo", restored.Cues[1].Lines[0].PlainText())
	})
}

func TestRestore_StrictErrors(t *testing.T) {
	t.Parallel()

	orig := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Index: 7,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
						{Kind: subloom.SegmentText, Text: "hi"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
					}, false),
				},
			},
		},
	}

	tests := []struct {
		name            string
		lineText        string
		wantCause       error
		wantPlaceholder string
	}{
		{
			name:            "unknown open placeholder",
			lineText:        "<t99>hi",
			wantCause:       tags.ErrUnknownPlaceholder,
			wantPlaceholder: "<t99>",
		},
		{
			name:            "unknown close placeholder",
			lineText:        "hi</t99>",
			wantCause:       tags.ErrUnknownPlaceholder,
			wantPlaceholder: "</t99>",
		},
		{
			name:            "close placeholder on override tag",
			lineText:        "hi</t2>",
			wantCause:       tags.ErrUnknownPlaceholder,
			wantPlaceholder: "</t2>",
		},
		{
			name:            "unclosed paired placeholder",
			lineText:        "<t1>hi",
			wantCause:       tags.ErrUnclosedPlaceholder,
			wantPlaceholder: "<t1>",
		},
		{
			name:            "dangling close paired placeholder",
			lineText:        "hi</t1>",
			wantCause:       tags.ErrUnclosedPlaceholder,
			wantPlaceholder: "</t1>",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			is := assert.New(t)
			must := require.New(t)

			_, table := tags.Simplify(orig)
			doc := &subloom.Document{
				Cues: []subloom.Cue{
					{Index: 7, Lines: []subloom.Line{subloom.NewLine(tc.lineText)}},
				},
			}

			out, err := table.Restore(doc, tags.RestoreStrict)
			is.Nil(out)
			must.Error(err)
			must.ErrorIs(err, tc.wantCause)

			re, ok := errors.AsType[*tags.RestoreError](err)
			must.True(ok)
			is.Equal(7, re.CueIndex)
			is.Equal(tc.wantPlaceholder, re.Placeholder)
			must.ErrorIs(re.Unwrap(), tc.wantCause)
			is.Contains(re.Error(), tc.wantPlaceholder)
		})
	}
}

func TestRestore_BestEffort(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	orig := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
						{Kind: subloom.SegmentText, Text: "a"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
						{Kind: subloom.SegmentText, Text: "b"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
					}, false),
				},
			},
		},
	}

	_, table := tags.Simplify(orig)

	badDoc := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewLine("<t99>Hello <t1>unclosed <t2>world</t2></t99>!"),
					subloom.NewLine("dangling</t1> end"),
				},
			},
		},
	}

	out, err := table.Restore(badDoc, tags.RestoreBestEffort)
	must.NoError(err)
	must.NotNil(out)

	want := []subloom.Segment{
		{Kind: subloom.SegmentText, Text: "Hello unclosed "},
		{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
		{Kind: subloom.SegmentText, Text: "world"},
		{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
		{Kind: subloom.SegmentText, Text: "!"},
	}
	is.Equal(want, out.Cues[0].Lines[0].Segments())
	is.Equal("Hello unclosed world!", out.Cues[0].Lines[0].PlainText())
	is.Equal("dangling end", out.Cues[0].Lines[1].PlainText())

	var nilTable *tags.Table
	nilOut, err := nilTable.Restore(badDoc, tags.RestoreBestEffort)
	must.NoError(err)
	is.Equal("Hello unclosed world!", nilOut.Cues[0].Lines[0].PlainText())
}

func TestRestore_DoesNotMutateInput(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	orig := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
						{Kind: subloom.SegmentText, Text: "hi"},
					}, false),
				},
			},
		},
	}

	simplified, table := tags.Simplify(orig)
	restored, err := table.Restore(simplified, tags.RestoreStrict)
	must.NoError(err)
	must.NotNil(restored)

	is.Equal("<t1>", simplified.Cues[0].Lines[0].Segments()[0].RawTag)
	is.Equal(`{\an8}`, restored.Cues[0].Lines[0].Segments()[0].RawTag)
}

func FuzzRestore(f *testing.F) {
	f.Add("<t1>hello</t1>")
	f.Add("<t99>unclosed <t1>world</t2></t99>")
	f.Add("</t1><t0><t><t-1><>")
	f.Add("")

	orig := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
						{Kind: subloom.SegmentText, Text: "x"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
					}, false),
				},
			},
		},
	}
	_, table := tags.Simplify(orig)

	f.Fuzz(func(t *testing.T, input string) {
		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{subloom.NewLine(input)},
				},
			},
		}

		out, err := table.Restore(doc, tags.RestoreBestEffort)
		if err != nil {
			t.Fatalf("RestoreBestEffort returned unexpected error: %v", err)
		}
		if out == nil {
			t.Fatal("RestoreBestEffort returned nil document")
		}
	})
}
