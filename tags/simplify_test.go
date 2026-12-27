package tags_test

import (
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/style"
	"github.com/null3yte/subloom/tags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSimplify_NilDocument(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, table := tags.Simplify(nil)
	is.Nil(doc)
	must.NotNil(table)
	is.Equal(0, table.Len())
	is.Equal("t", table.Prefix())

	var nilTable *tags.Table
	is.Equal("t", nilTable.Prefix())
}

func TestSimplify_DoesNotMutateInput(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	orig := &subloom.Document{
		Format: subloom.FormatSRT,
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
						{Kind: subloom.SegmentText, Text: "hello"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
					}, false),
				},
			},
		},
	}

	simplified, table := tags.Simplify(orig)
	must.NotNil(simplified)
	must.NotNil(table)

	origSegs := orig.Cues[0].Lines[0].Segments()
	is.Equal("<b>", origSegs[0].RawTag)
	is.Equal("b", origSegs[0].TagName)
	is.Equal("</b>", origSegs[2].RawTag)
	is.NotEqual(origSegs[0].RawTag, simplified.Cues[0].Lines[0].Segments()[0].RawTag)
}

func TestSimplify_SkipsCommentsAndDrawings(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc := &subloom.Document{
		Format: subloom.FormatASS,
		Cues: []subloom.Cue{
			{
				Index:   1,
				Comment: true,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
						{Kind: subloom.SegmentText, Text: "comment"},
					}, false),
				},
			},
			{
				Index: 2,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\p1}`},
						{Kind: subloom.SegmentText, Text: "m 0 0 l 10 10"},
					}, true),
				},
			},
			{
				Index: 3,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\i1}`},
						{Kind: subloom.SegmentText, Text: "visible"},
					}, false),
				},
			},
		},
	}

	out, table := tags.Simplify(doc, tags.PerDocument())
	must.NotNil(out)
	must.NotNil(table)

	is.Equal(`{\an8}`, out.Cues[0].Lines[0].Segments()[0].RawTag)
	is.Equal(`{\p1}`, out.Cues[1].Lines[0].Segments()[0].RawTag)
	is.Equal(`<t1>`, out.Cues[2].Lines[0].Segments()[0].RawTag)
	is.Equal(1, table.Len())
}

func TestSimplify_TagsAndPairing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		segments []subloom.Segment
		want     []subloom.Segment
		wantLen  int
	}{
		{
			name: "paired nested tags coalesce to single placeholder",
			segments: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
				{Kind: subloom.SegmentText, Text: "hello"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
			},
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "t1", RawTag: "<t1>"},
				{Kind: subloom.SegmentText, Text: "hello"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "t1", RawTag: "</t1>"},
			},
			wantLen: 1,
		},
		{
			name: "nested distinct inner scope stays separate",
			segments: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<font color="red">`},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
				{Kind: subloom.SegmentText, Text: "some"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "u", RawTag: `<u class="x">`},
				{Kind: subloom.SegmentText, Text: "thing"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "u", RawTag: "</u>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
			},
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "t1", RawTag: "<t1>"},
				{Kind: subloom.SegmentText, Text: "some"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "t2", RawTag: "<t2>"},
				{Kind: subloom.SegmentText, Text: "thing"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "t2", RawTag: "</t2>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "t1", RawTag: "</t1>"},
			},
			wantLen: 2,
		},
		{
			name: "ASS adjacent overrides coalesce and pair with reset",
			segments: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\c&H00FFFF&}`},
				{Kind: subloom.SegmentText, Text: "Hello"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\r}`},
			},
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "t1", RawTag: "<t1>"},
				{Kind: subloom.SegmentText, Text: "Hello"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "t1", RawTag: "</t1>"},
			},
			wantLen: 1,
		},
		{
			name: "ASS distinct inner scope stays separate",
			segments: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
				{Kind: subloom.SegmentText, Text: "some"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\c&HFF&}`},
				{Kind: subloom.SegmentText, Text: "thing"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\r}`},
			},
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "t1", RawTag: "<t1>"},
				{Kind: subloom.SegmentText, Text: "some"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "t2", RawTag: "<t2>"},
				{Kind: subloom.SegmentText, Text: "thing"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "t2", RawTag: "</t2>"},
			},
			wantLen: 2,
		},
		{
			name: "ASS inline drawing span collapsed into single placeholder",
			segments: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "Hi "},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\p1}`},
				{Kind: subloom.SegmentText, Text: "m 0 0 l 10 10"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\p0}`},
				{Kind: subloom.SegmentText, Text: " bye"},
			},
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "Hi "},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "t1", RawTag: "<t1>"},
				{Kind: subloom.SegmentText, Text: " bye"},
			},
			wantLen: 1,
		},
		{
			name: "override and unpaired tags",
			segments: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
				{Kind: subloom.SegmentText, Text: "text"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
			},
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "t1", RawTag: "<t1>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "t2", RawTag: "<t2>"},
				{Kind: subloom.SegmentText, Text: "text"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "t3", RawTag: "<t3>"},
			},
			wantLen: 3,
		},
		{
			name: "crossed tags pair matching name",
			segments: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
				{Kind: subloom.SegmentText, Text: "word"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
			},
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "t1", RawTag: "<t1>"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "t2", RawTag: "<t2>"},
				{Kind: subloom.SegmentText, Text: "word"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "t1", RawTag: "</t1>"},
			},
			wantLen: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			is := assert.New(t)
			must := require.New(t)

			doc := &subloom.Document{
				Cues: []subloom.Cue{
					{
						Index: 1,
						Lines: []subloom.Line{subloom.NewSegmentedLine(tc.segments, false)},
					},
				},
			}

			out, table := tags.Simplify(doc)
			must.NotNil(out)
			must.NotNil(table)
			is.Equal(tc.want, out.Cues[0].Lines[0].Segments())
			is.Equal(tc.wantLen, table.Len())
		})
	}
}

func TestSimplify_ScopesAndOptions(t *testing.T) {
	t.Parallel()

	makeDoc := func() *subloom.Document {
		return &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
							{Kind: subloom.SegmentText, Text: "one"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
							{Kind: subloom.SegmentText, Text: "two"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
						}, false),
					},
				},
				{
					Index: 2,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
							{Kind: subloom.SegmentText, Text: "three"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
						}, false),
					},
				},
			},
		}
	}

	t.Run("default PerCue resets each cue", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		out, table := tags.Simplify(makeDoc(), tags.PerCue())
		must.NotNil(out)
		is.Equal("<t1>", out.Cues[0].Lines[0].Segments()[0].RawTag)
		is.Equal("<t2>", out.Cues[0].Lines[0].Segments()[3].RawTag)
		is.Equal("<t1>", out.Cues[1].Lines[0].Segments()[0].RawTag)
		is.Equal(3, table.Len())
	})

	t.Run("PerDocument numbers sequentially", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		out, table := tags.Simplify(makeDoc(), tags.PerDocument())
		must.NotNil(out)
		is.Equal("<t1>", out.Cues[0].Lines[0].Segments()[0].RawTag)
		is.Equal("<t2>", out.Cues[0].Lines[0].Segments()[3].RawTag)
		is.Equal("<t3>", out.Cues[1].Lines[0].Segments()[0].RawTag)
		is.Equal(3, table.Len())
	})

	t.Run("Dedupe with PerCue", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		out, table := tags.Simplify(makeDoc(), tags.PerCue(), tags.Dedupe())
		must.NotNil(out)
		is.Equal("<t1>", out.Cues[0].Lines[0].Segments()[0].RawTag)
		is.Equal("<t1>", out.Cues[0].Lines[0].Segments()[3].RawTag)
		is.Equal("<t1>", out.Cues[1].Lines[0].Segments()[0].RawTag)
		is.Equal(2, table.Len())
	})

	t.Run("Dedupe with PerDocument", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		out, table := tags.Simplify(makeDoc(), tags.PerDocument(), tags.Dedupe())
		must.NotNil(out)
		is.Equal("<t1>", out.Cues[0].Lines[0].Segments()[0].RawTag)
		is.Equal("<t1>", out.Cues[0].Lines[0].Segments()[3].RawTag)
		is.Equal("<t1>", out.Cues[1].Lines[0].Segments()[0].RawTag)
		is.Equal(1, table.Len())
	})

	t.Run("KeepSimpleTags preserves bare simple tags while collapsing complex outer runs", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
							{Kind: subloom.SegmentText, Text: "plain italic"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
						}, false),
					},
				},
				{
					Index: 2,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<font color="red">`},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
							{Kind: subloom.SegmentText, Text: "some"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
							{Kind: subloom.SegmentText, Text: "thing"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
						}, false),
					},
				},
			},
		}

		out, table := tags.Simplify(doc, tags.KeepSimpleTags())
		must.NotNil(out)
		is.Equal("<i>plain italic</i>", tags.RenderCue(out.Cues[0]))
		is.Equal("<t1>some<i>thing</i></t1>", tags.RenderCue(out.Cues[1]))
		is.Equal(1, table.Len())
	})

	t.Run("WithPrefix custom and empty ignored", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		out, _ := tags.Simplify(makeDoc(), tags.WithPrefix("tag"), tags.WithPrefix(""))
		must.NotNil(out)
		seg := out.Cues[0].Lines[0].Segments()[0]
		is.Equal("tag1", seg.TagName)
		is.Equal("<tag1>", seg.RawTag)
	})
}

func TestSimplify_PreservesLineStyle(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	line := subloom.NewSegmentedLine([]subloom.Segment{
		{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, RawTag: `{\an8}`},
		{Kind: subloom.SegmentText, Text: "styled"},
	}, false)
	line.ApplyStyle(style.Style{Bold: true, Italic: true})

	doc := &subloom.Document{
		Cues: []subloom.Cue{{Index: 1, Lines: []subloom.Line{line}}},
	}

	out, _ := tags.Simplify(doc)
	must.NotNil(out)
	gotStyle := out.Cues[0].Lines[0].Style()
	is.True(gotStyle.Bold)
	is.True(gotStyle.Italic)
}
