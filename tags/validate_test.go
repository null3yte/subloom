package tags_test

import (
	"errors"
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/tags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateCue(t *testing.T) {
	t.Parallel()

	// Build a nested cue: <tg1>some<tg2>thing</tg2></tg1>
	buildNested := func() *subloom.Document {
		return &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 5,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<font color="red">`},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
							{Kind: subloom.SegmentText, Text: "some"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "u", RawTag: `<u class="hi">`},
							{Kind: subloom.SegmentText, Text: "thing"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "u", RawTag: "</u>"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
						}, false),
					},
				},
			},
		}
	}

	tests := []struct {
		name     string
		edited   string
		wantKind tags.IssueKind
		wantSub  []string
	}{
		{
			name:   "valid edited nested tags",
			edited: "<tg1>یه<tg2>چیزی</tg2></tg1>",
		},
		{
			name:     "missing inner tag cites source cue and wrapped span",
			edited:   "<tg1>یه چیزی</tg1>",
			wantKind: tags.IssueMissingTag,
			wantSub:  []string{"<tg2>...</tg2>", "<tg1>some<tg2>thing</tg2></tg1>", "<tg2>thing</tg2>"},
		},
		{
			name:     "empty inner tag reports original inner text",
			edited:   "<tg1>یه چیزی<tg2>   </tg2></tg1>",
			wantKind: tags.IssueEmptyTag,
			wantSub:  []string{"<tg2>...</tg2>", "empty", "thing", "<tg1>some<tg2>thing</tg2></tg1>"},
		},
		{
			name:     "unexpected tag reports unknown placeholder",
			edited:   "<tg1>یه<tg2>چیزی</tg2></tg1><tg9>",
			wantKind: tags.IssueUnexpectedTag,
			wantSub:  []string{"<tg9>", "unexpected"},
		},
		{
			name:     "unbalanced crossed tags",
			edited:   "<tg1>یه<tg2>چیزی</tg1></tg2>",
			wantKind: tags.IssueUnbalancedTag,
			wantSub:  []string{"unbalanced", "<tg2>"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			simplified, table := tags.Simplify(buildNested(), tags.WithPrefix("tg"))
			must.Equal("<tg1>some<tg2>thing</tg2></tg1>", tags.RenderCue(simplified.Cues[0]))

			err := table.ValidateCue(5, tc.edited)
			if tc.wantKind == tags.IssueUnknown {
				must.NoError(err)
				return
			}

			must.ErrorIs(err, tags.ErrValidationFailed)
			ve, ok := errors.AsType[*tags.ValidationError](err)
			must.True(ok)
			must.NotEmpty(ve.Issues)

			var gotKinds []tags.IssueKind
			for _, iss := range ve.Issues {
				gotKinds = append(gotKinds, iss.Kind)
			}
			is.Contains(gotKinds, tc.wantKind)

			msg := ve.Error()
			for _, sub := range tc.wantSub {
				is.Contains(msg, sub)
			}
		})
	}
}

func TestValidateCue_AlreadyEmptySourceAndDedupePartialDrop(t *testing.T) {
	t.Parallel()

	t.Run("does not flag empty tag when source was already empty", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<font color="red">`},
							{Kind: subloom.SegmentText, Text: "   "},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
						}, false),
					},
				},
			},
		}
		_, table := tags.Simplify(doc)
		must.NoError(table.ValidateCue(1, "<t1></t1>"))
	})

	t.Run("deduped placeholder detects partial drop", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<font color="red">`},
							{Kind: subloom.SegmentText, Text: "one"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
							{Kind: subloom.SegmentText, Text: " "},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<font color="red">`},
							{Kind: subloom.SegmentText, Text: "two"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
						}, false),
					},
				},
			},
		}
		_, table := tags.Simplify(doc, tags.Dedupe())
		err := table.ValidateCue(1, "<t1>یک</t1> دو")
		must.ErrorIs(err, tags.ErrValidationFailed)
		is.Contains(err.Error(), "appeared 1 time(s), expected 2")
	})

	t.Run("nil table and nil document handling", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		var nilTable *tags.Table
		must.NoError(nilTable.ValidateCue(1, "text"))
		must.ErrorIs(nilTable.ValidateDocument(nil), tags.ErrNilDocument)
	})
}

func TestValidateDocument_And_RestoreCue(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	doc := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Index: 10,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\c&H00FF00&}`},
						{Kind: subloom.SegmentText, Text: "Hello"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\r}`},
					}, false),
				},
			},
		},
	}

	simplified, table := tags.Simplify(doc)
	must.NoError(table.ValidateDocument(simplified))
	is.Equal("<t1>Hello</t1>", tags.RenderCue(simplified.Cues[0]))

	lines, err := table.RestoreCue(10, "<t1>سلام</t1>", tags.RestoreStrict)
	must.NoError(err)
	must.Len(lines, 1)
	is.Equal(`{\an8}{\c&H00FF00&}سلام{\r}`, tags.RenderLine(lines[0]))

	is.Equal("Hello world", tags.Strip("<t1>Hello</t1> world", "t"))
	is.Len(tags.ParseLine("<i><t1>Hi</t1></i>", "t"), 5)
}

func TestStandaloneValidateCue(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	source := subloom.Cue{
		Index: 3,
		Lines: []subloom.Line{
			subloom.NewSegmentedLine(tags.ParseLine("<tg1>some<tg2>thing</tg2></tg1>", "tg"), false),
		},
	}

	must.NoError(tags.ValidateCue(source, "<tg1>یه<tg2>چیزی</tg2></tg1>", "tg"))

	err := tags.ValidateCue(source, "<tg1>یه چیزی</tg1>", "tg")
	must.ErrorIs(err, tags.ErrValidationFailed)
	is.Contains(err.Error(), "<tg2>thing</tg2>")
	is.Contains(err.Error(), "<tg1>some<tg2>thing</tg2></tg1>")

	err = tags.ValidateCue(source, "<tg1>یه<tg2></tg2></tg1>", "tg")
	must.ErrorIs(err, tags.ErrValidationFailed)
	is.Contains(err.Error(), "empty")
	is.Contains(err.Error(), "thing")
}

func FuzzValidate(f *testing.F) {
	f.Add("<t1>hello</t1>")
	f.Add("<t1></t1>")
	f.Add("<t99>bad</t1>")
	f.Add("")

	doc := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<font color="red">`},
						{Kind: subloom.SegmentText, Text: "hello"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
					}, false),
				},
			},
		},
	}
	_, table := tags.Simplify(doc)

	f.Fuzz(func(_ *testing.T, edited string) {
		err := table.ValidateCue(1, edited)
		if err != nil {
			_ = err.Error()
		}
	})
}
