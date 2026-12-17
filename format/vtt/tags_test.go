package vtt

import (
	"testing"

	"github.com/null3yte/subloom"
	"github.com/stretchr/testify/assert"
)

func TestParseTags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want []subloom.Segment
	}{
		{
			name: "plain text",
			in:   "Hello world",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "Hello world"},
			},
		},
		{
			name: "empty string",
			in:   "",
			want: nil,
		},
		{
			name: "bold italic underline",
			in:   "<b>bold</b> <i>italic</i> <u>under</u>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
				{Kind: subloom.SegmentText, Text: "bold"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
				{Kind: subloom.SegmentText, Text: " "},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
				{Kind: subloom.SegmentText, Text: "italic"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
				{Kind: subloom.SegmentText, Text: " "},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "u", RawTag: "<u>"},
				{Kind: subloom.SegmentText, Text: "under"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "u", RawTag: "</u>"},
			},
		},
		{
			name: "class tag",
			in:   "<c.color_FF0000>red</c>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "c", RawTag: "<c.color_FF0000>"},
				{Kind: subloom.SegmentText, Text: "red"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "c", RawTag: "</c>"},
			},
		},
		{
			name: "voice tag",
			in:   "<v Mary>Hi there</v>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "v", RawTag: "<v Mary>"},
				{Kind: subloom.SegmentText, Text: "Hi there"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "v", RawTag: "</v>"},
			},
		},
		{
			name: "lang tag",
			in:   "<lang en-US>English</lang>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "lang", RawTag: "<lang en-US>"},
				{Kind: subloom.SegmentText, Text: "English"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "lang", RawTag: "</lang>"},
			},
		},
		{
			name: "unclosed angle bracket treated as text",
			in:   "a < b and c",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "a < b and c"},
			},
		},
		{
			name: "angle brackets around non-tag math expression",
			in:   "x < 5 > 2",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "x < 5 > 2"},
			},
		},
		{
			name: "empty tags and empty closing tag treated as text",
			in:   "<> </> <123>",
			want: []subloom.Segment{
				{Kind: subloom.SegmentText, Text: "<> </> <123>"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := ParseTags(tc.in)
			is.Equal(tc.want, got)
		})
	}
}
