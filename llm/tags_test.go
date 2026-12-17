package llm_test

import (
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/llm"
	"github.com/null3yte/subloom/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line subloom.Line
		want string
	}{
		{
			name: "empty line",
			line: subloom.Line{},
			want: "",
		},
		{
			name: "plain text line",
			line: subloom.NewLine("Hello world"),
			want: "Hello world",
		},
		{
			name: "segments with RawTag",
			line: subloom.NewSegmentedLine([]subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
				{Kind: subloom.SegmentText, Text: "Hello"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
			}, false),
			want: "<i>Hello</i>",
		},
		{
			name: "segments without RawTag synthesize open/close and omit override",
			line: subloom.NewSegmentedLine([]subloom.Segment{
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride},
				{Kind: subloom.SegmentText, Text: "Bold"},
				{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b"},
			}, false),
			want: "<b>Bold</b>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			is.Equal(tt.want, llm.RenderLine(tt.line))
		})
	}
}

func TestParseEditedLine(t *testing.T) {
	t.Parallel()

	orig := subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "orig"}}, false)
	c := style.MustHex("#FF0000")
	orig.ApplyStyle(style.Style{Italic: true, Color: &c})

	tests := []struct {
		name     string
		text     string
		format   subloom.Format
		mode     llm.TagMode
		wantText string
		wantTags []string
	}{
		{
			name:     "simplified mode preserves text and style",
			text:     "<t1>Hello</t1>",
			format:   subloom.FormatSRT,
			mode:     llm.TagModeSimplified,
			wantText: "<t1>Hello</t1>",
		},
		{
			name:     "original SRT tokenizes HTML tags",
			text:     "<i>Hello</i>",
			format:   subloom.FormatSRT,
			mode:     llm.TagModeOriginal,
			wantText: "Hello",
			wantTags: []string{"<i>", "</i>"},
		},
		{
			name:     "original VTT tokenizes VTT tags",
			text:     "<v Alice>Hello</v>",
			format:   subloom.FormatVTT,
			mode:     llm.TagModeOriginal,
			wantText: "Hello",
			wantTags: []string{"<v Alice>", "</v>"},
		},
		{
			name:     "original ASS tokenizes override tags",
			text:     `{\i1}Hello{\i0}`,
			format:   subloom.FormatASS,
			mode:     llm.TagModeOriginal,
			wantText: "Hello",
			wantTags: []string{`{\i1}`, `{\i0}`},
		},
		{
			name:     "unknown format falls back to ASS for braces",
			text:     `{\b1}Hello`,
			format:   subloom.Format(""),
			mode:     llm.TagModeOriginal,
			wantText: "Hello",
			wantTags: []string{`{\b1}`},
		},
		{
			name:     "unknown format falls back to SRT for angle brackets",
			text:     "<u>Hello</u>",
			format:   subloom.Format(""),
			mode:     llm.TagModeOriginal,
			wantText: "Hello",
			wantTags: []string{"<u>", "</u>"},
		},
		{
			name:     "unknown format plain text",
			text:     "Plain",
			format:   subloom.Format(""),
			mode:     llm.TagModeOriginal,
			wantText: "Plain",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			got := llm.ParseEditedLine(tt.text, orig, tt.format, tt.mode)
			is.True(got.Style().Italic)
			must.NotNil(got.Style().Color)
			is.Equal(tt.wantText, got.PlainText())
			if len(tt.wantTags) > 0 {
				is.Equal(tt.wantTags, llm.ExtractTags(llm.RenderLine(got), tt.format, tt.mode, ""))
			}
		})
	}
}

func TestExtractPlainTextAndTags(t *testing.T) {
	t.Parallel()

	t.Run("simplified placeholders ignore malformed and non-matching prefixes", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		input := "<tag1>Hello</tag1> <tagX> <t2>world<tag3"
		is.Equal("Hello <tagX> <t2>world<tag3", llm.ExtractPlainText(input, subloom.FormatSRT, llm.TagModeSimplified, "tag"))
		is.Equal([]string{"<tag1>", "</tag1>"}, llm.ExtractTags(input, subloom.FormatSRT, llm.TagModeSimplified, "tag"))
	})

	t.Run("original mode extracts across formats", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		is.Equal("Hi", llm.ExtractPlainText("<i>Hi</i>", subloom.FormatSRT, llm.TagModeOriginal, ""))
		is.Equal([]string{"<i>", "</i>"}, llm.ExtractTags("<i>Hi</i>", subloom.FormatSRT, llm.TagModeOriginal, ""))

		is.Equal("Hi", llm.ExtractPlainText(`<c.shout>Hi</c>`, subloom.FormatVTT, llm.TagModeOriginal, ""))
		is.Equal([]string{"<c.shout>", "</c>"}, llm.ExtractTags(`<c.shout>Hi</c>`, subloom.FormatVTT, llm.TagModeOriginal, ""))

		is.Equal("Hi", llm.ExtractPlainText(`{\pos(10,20)}Hi`, subloom.FormatSSA, llm.TagModeOriginal, ""))
		is.Equal([]string{`{\pos(10,20)}`}, llm.ExtractTags(`{\pos(10,20)}Hi`, subloom.FormatSSA, llm.TagModeOriginal, ""))
	})
}
