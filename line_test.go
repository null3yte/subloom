package subloom_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLineConstructionAndAccessors(t *testing.T) {
	t.Parallel()

	t.Run("NewLine and PlainText", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewLine("hello world")
		is.Equal("hello world", l.PlainText())
		is.False(l.IsDrawing())
		is.True(l.Style().IsZero())
		is.Len(l.Segments(), 1)
	})

	t.Run("NewSegmentedLine defensive copy and Segments defensive copy", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		segs := []subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "pos", RawTag: `{\pos(10,20)}`},
			{Kind: subloom.SegmentText, Text: "hi"},
		}
		l := subloom.NewSegmentedLine(segs, true)
		segs[1].Text = "mutated"

		is.Equal("hi", l.PlainText())
		is.True(l.IsDrawing())

		got := l.Segments()
		got[1].Text = "mutated-again"
		is.Equal("hi", l.PlainText())
	})

	t.Run("Clone deep copies segments and style", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		c := style.RGB(255, 0, 0)
		l := subloom.NewLine("orig")
		l.ApplyStyle(style.Style{Color: &c, Bold: true})

		cloned := l.Clone()
		cloned.SetText("changed")
		c2 := style.RGB(0, 255, 0)
		cloned.ApplyStyle(style.Style{Color: &c2})

		is.Equal("orig", l.PlainText())
		is.Equal(c, *l.Style().Color)
		is.Equal("changed", cloned.PlainText())
		is.Equal(c2, *cloned.Style().Color)
	})
}

func TestLineMutations(t *testing.T) {
	t.Parallel()

	t.Run("SetText preserves leading TagOverride and style, drops mid-line tags", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "an", RawTag: `{\an8}`},
			{Kind: subloom.SegmentText, Text: "hello "},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
			{Kind: subloom.SegmentText, Text: "world"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
		}, false)
		l.ApplyStyle(style.Style{Italic: true})

		l.SetText("replaced")
		is.Equal("replaced", l.PlainText())
		is.True(l.Style().Italic)
		segs := l.Segments()
		is.Len(segs, 2)
		is.Equal(subloom.TagOverride, segs[0].TagKind)
		is.Equal("replaced", segs[1].Text)
	})

	t.Run("TransformText maps only text segments", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
			{Kind: subloom.SegmentText, Text: "hello"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
		}, false)

		l.TransformText(strings.ToUpper)
		is.Equal("HELLO", l.PlainText())
		segs := l.Segments()
		is.Len(segs, 3)
		is.Equal("<i>", segs[0].RawTag)
		is.Equal("</i>", segs[2].RawTag)
	})

	t.Run("Prepend and Append with and without text segments", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "pos", RawTag: `{\pos(0,0)}`},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
		}, false)

		l.Prepend("[")
		l.Append("]")
		is.Equal("[]", l.PlainText())
		segs := l.Segments()
		is.Len(segs, 3)
		is.Equal(subloom.TagOverride, segs[0].TagKind)
		is.Equal("[]", segs[1].Text)
		is.Equal(subloom.TagClose, segs[2].TagKind)
	})

	t.Run("Wrap and Unwrap", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewLine("core")
		l.Wrap("(", ")")
		is.Equal("(core)", l.PlainText())

		l.Unwrap("(", ")")
		is.Equal("core", l.PlainText())

		// Unwrap with whitespace around plain text.
		l2 := subloom.NewLine("  [note]  ")
		l2.Unwrap("[", "]")
		is.Equal("note", l2.PlainText())

		// Unwrap multi-segment preserves tags.
		l3 := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
			{Kind: subloom.SegmentText, Text: "(hello)"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
		}, false)
		l3.Unwrap("(", ")")
		is.Equal("hello", l3.PlainText())
		is.Len(l3.Segments(), 3)

		// Unwrap no-op when prefix/suffix do not match.
		l4 := subloom.NewLine("-")
		l4.Unwrap("-", "-")
		is.Equal("-", l4.PlainText())
	})

	t.Run("Replace in-segment and cross-boundary", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		// In-segment replacement preserves tags.
		l := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
			{Kind: subloom.SegmentText, Text: "foo bar"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
		}, false)
		l.Replace("foo", "baz")
		is.Equal("baz bar", l.PlainText())
		is.Len(l.Segments(), 3)

		// Cross-boundary replacement falls back to SetText.
		l2 := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "an", RawTag: `{\an8}`},
			{Kind: subloom.SegmentText, Text: "hel"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
			{Kind: subloom.SegmentText, Text: "lo"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
		}, false)
		l2.Replace("hello", "world")
		is.Equal("world", l2.PlainText())
		is.Len(l2.Segments(), 2)
		is.Equal(subloom.TagOverride, l2.Segments()[0].TagKind)

		// Empty old is a no-op.
		l2.Replace("", "x")
		is.Equal("world", l2.PlainText())
	})

	t.Run("ReplaceRegexp nil-safe, in-segment, and cross-boundary", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
			{Kind: subloom.SegmentText, Text: "item 123"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
		}, false)
		l.ReplaceRegexp(nil, "X")
		is.Equal("item 123", l.PlainText())

		re := regexp.MustCompile(`\d+`)
		l.ReplaceRegexp(re, "999")
		is.Equal("item 999", l.PlainText())
		is.Len(l.Segments(), 3)

		// Cross-boundary regexp.
		l2 := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentText, Text: "ab"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
			{Kind: subloom.SegmentText, Text: "cd"},
		}, false)
		l2.ReplaceRegexp(regexp.MustCompile(`abcd`), "xy")
		is.Equal("xy", l2.PlainText())
		is.Len(l2.Segments(), 1)
	})

	t.Run("StripTags", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewSegmentedLine([]subloom.Segment{
			{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
			{Kind: subloom.SegmentText, Text: "bold"},
			{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
		}, false)
		l.StripTags()
		is.Equal("bold", l.PlainText())
		segs := l.Segments()
		is.Len(segs, 1)
		is.Equal(subloom.SegmentText, segs[0].Kind)
		is.Equal("bold", segs[0].Text)
	})
}

func TestLineStyleAndNilSafety(t *testing.T) {
	t.Parallel()

	t.Run("nil line methods are safe no-ops", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		var l *subloom.Line
		is.Empty(l.PlainText())
		is.Nil(l.Segments())
		is.True(l.Style().IsZero())
		is.False(l.IsDrawing())

		l.SetText("ignored")
		l.TransformText(func(s string) string { return s + "!" })
		l.Prepend("a")
		l.Append("b")
		l.Wrap("(", ")")
		l.Unwrap("(", ")")
		l.Replace("a", "b")
		l.ReplaceRegexp(regexp.MustCompile(`a`), "b")
		l.ApplyStyle(style.Style{Bold: true})
		l.StripTags()
	})

	t.Run("Style returns deep copy and ApplyStyle merges colors and flags", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		green := style.MustHex("#00FF00")
		gold := style.MustHex("#FFD700")

		l := subloom.NewLine("سلام")
		l.ApplyStyle(style.Style{Color: &green})
		l.ApplyStyle(style.Style{Bold: true})

		st := l.Style()
		must.NotNil(st.Color)
		is.Equal(green, *st.Color)
		is.True(st.Bold)

		// Mutating returned Color pointer must not mutate line's internal style.
		st.Color.R = 0x99
		is.Equal(green, *l.Style().Color)

		// Applying a new color overrides the previous color while keeping Bold.
		l.ApplyStyle(style.Style{Color: &gold})
		got := l.Style()
		must.NotNil(got.Color)
		is.Equal(gold, *got.Color)
		is.True(got.Bold)
	})

	t.Run("Unwrap handles multilingual UTF-8 and RTL isolates", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		l := subloom.NewLine("\u2067سلام دنیا\u2069")
		l.Unwrap("\u2067", "\u2069")
		is.Equal("سلام دنیا", l.PlainText())
	})
}
