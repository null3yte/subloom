package srt_test

import (
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format/srt"
	"github.com/stretchr/testify/assert"
)

func TestTokenizeTags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  []subloom.Segment
	}{
		{
			name:  "empty string",
			input: "",
			want:  nil,
		},
		{
			name:  "plain text only",
			input: "Hello, world!",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "Hello, world!"},
			},
		},
		{
			name:  "italic open and close",
			input: "<i>Hello</i>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
				{Kind: subloom.SegmentText, Text: "Hello"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
			},
		},
		{
			name:  "bold underline strike tags",
			input: "<b>bold</b> <u>under</u> <s>strike</s>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
				{Kind: subloom.SegmentText, Text: "bold"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
				{Kind: subloom.SegmentText, Text: " "},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "u", RawTag: "<u>"},
				{Kind: subloom.SegmentText, Text: "under"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "u", RawTag: "</u>"},
				{Kind: subloom.SegmentText, Text: " "},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "s", RawTag: "<s>"},
				{Kind: subloom.SegmentText, Text: "strike"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "s", RawTag: "</s>"},
			},
		},
		{
			name:  "font tag with color attribute and uppercase",
			input: `<FONT color="#FF00AA">colored</FONT>`,
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: `<FONT color="#FF00AA">`},
				{Kind: subloom.SegmentText, Text: "colored"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</FONT>"},
			},
		},
		{
			name:  "bare font tag",
			input: "<font>text</font>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "font", RawTag: "<font>"},
				{Kind: subloom.SegmentText, Text: "text"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "font", RawTag: "</font>"},
			},
		},
		{
			name:  "non-SRT angle brackets preserved as text",
			input: "1 < 2 and <unknown> stays",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "1 < 2 and <unknown> stays"},
			},
		},
		{
			name:  "unclosed angle bracket preserved as text",
			input: "hello <i world",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "hello <i world"},
			},
		},
		{
			name:  "tag prefix without boundary is text",
			input: "<img src=\"a\"> and <fontx>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "<img src=\"a\"> and <fontx>"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := srt.TokenizeTags(tc.input)
			is.Equal(tc.want, got)
		})
	}
}

func TestSerializeSegments(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		segs []subloom.Segment
		want string
	}{
		{
			name: "nil segments",
			segs: nil,
			want: "",
		},
		{
			name: "text and raw tags",
			segs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<I>"},
				{Kind: subloom.SegmentText, Text: "Hello"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</I>"},
			},
			want: "<I>Hello</I>",
		},
		{
			name: "tags without RawTag fallback to TagName",
			segs: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b"},
				{Kind: subloom.SegmentText, Text: "Bold"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b"},
			},
			want: "<b>Bold</b>",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := srt.SerializeSegments(tc.segs)
			is.Equal(tc.want, got)
		})
	}
}
