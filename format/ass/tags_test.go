package ass_test

import (
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format/ass"
	"github.com/stretchr/testify/assert"
)

func TestParseLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		raw         string
		wantSegs    []subloom.Segment
		wantPlain   string
		wantDrawing bool
	}{
		{
			name: "plain text without tags",
			raw:  "Hello world",
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "Hello world"},
			},
			wantPlain:   "Hello world",
			wantDrawing: false,
		},
		{
			name: "empty line",
			raw:  "",
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: ""},
			},
			wantPlain:   "",
			wantDrawing: false,
		},
		{
			name: "leading override tag",
			raw:  `{\an8}Top subtitle`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "an8", RawTag: `{\an8}`},
				{Kind: subloom.SegmentText, Text: "Top subtitle"},
			},
			wantPlain:   "Top subtitle",
			wantDrawing: false,
		},
		{
			name: "inline override tags",
			raw:  `Hello {\i1}italic{\i0} world`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "Hello "},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "i1", RawTag: `{\i1}`},
				{Kind: subloom.SegmentText, Text: "italic"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "i0", RawTag: `{\i0}`},
				{Kind: subloom.SegmentText, Text: " world"},
			},
			wantPlain:   "Hello italic world",
			wantDrawing: false,
		},
		{
			name: "compound override block with color and pos",
			raw:  `{\pos(100,200)\c&HFF0000&}Styled`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "pos", RawTag: `{\pos(100,200)\c&HFF0000&}`},
				{Kind: subloom.SegmentText, Text: "Styled"},
			},
			wantPlain:   "Styled",
			wantDrawing: false,
		},
		{
			name: "comment brace block without backslash",
			raw:  `{translator note}Actual text`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "", RawTag: `{translator note}`},
				{Kind: subloom.SegmentText, Text: "Actual text"},
			},
			wantPlain:   "Actual text",
			wantDrawing: false,
		},
		{
			name: "unclosed brace treated as plain text",
			raw:  `Hello {world`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "Hello {world"},
			},
			wantPlain:   "Hello {world",
			wantDrawing: false,
		},
		{
			name: "drawing mode p1 active",
			raw:  `{\p1}m 0 0 l 100 0 100 100 0 100`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "p1", RawTag: `{\p1}`},
				{Kind: subloom.SegmentText, Text: "m 0 0 l 100 0 100 100 0 100"},
			},
			wantPlain:   "m 0 0 l 100 0 100 100 0 100",
			wantDrawing: true,
		},
		{
			name: "drawing mode p4 with other tags",
			raw:  `{\an7\pos(10,20)\p4}m 0 0 l 400 0`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "an7", RawTag: `{\an7\pos(10,20)\p4}`},
				{Kind: subloom.SegmentText, Text: "m 0 0 l 400 0"},
			},
			wantPlain:   "m 0 0 l 400 0",
			wantDrawing: true,
		},
		{
			name: "drawing mode closed by trailing p0 with no subsequent text",
			raw:  `{\p1}m 0 0 l 100 0 100 100 0 100{\p0}`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "p1", RawTag: `{\p1}`},
				{Kind: subloom.SegmentText, Text: "m 0 0 l 100 0 100 100 0 100"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "p0", RawTag: `{\p0}`},
			},
			wantPlain:   "m 0 0 l 100 0 100 100 0 100",
			wantDrawing: true,
		},
		{
			name: "drawing mode turned off by p0",
			raw:  `{\p1}m 0 0 l 10 10{\p0}text`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "p1", RawTag: `{\p1}`},
				{Kind: subloom.SegmentText, Text: "m 0 0 l 10 10"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "p0", RawTag: `{\p0}`},
				{Kind: subloom.SegmentText, Text: "text"},
			},
			wantPlain:   "m 0 0 l 10 10text",
			wantDrawing: false,
		},
		{
			name: "pos tag does not trigger drawing mode",
			raw:  `{\pos(100,200)}Normal text`,
			wantSegs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "pos", RawTag: `{\pos(100,200)}`},
				{Kind: subloom.SegmentText, Text: "Normal text"},
			},
			wantPlain:   "Normal text",
			wantDrawing: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			line := ass.ParseLine(tc.raw)
			is.Equal(tc.wantSegs, line.Segments())
			is.Equal(tc.wantPlain, line.PlainText())
			is.Equal(tc.wantDrawing, line.IsDrawing())
		})
	}
}
