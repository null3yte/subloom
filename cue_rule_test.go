package subloom_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCueRuleAndActions(t *testing.T) {
	t.Parallel()

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		must.ErrorIs(subloom.OnCues().Do(subloom.Shift(time.Second)).Apply(t.Context(), nil), subloom.ErrNilDocument)
		must.ErrorIs(subloom.OnCues().Delete().Apply(t.Context(), nil), subloom.ErrNilDocument)
		must.ErrorIs(subloom.OnCues().ForLines().Delete().Apply(t.Context(), nil), subloom.ErrNilDocument)
	})

	t.Run("respects context cancellation", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		doc := &subloom.Document{Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("hi")}}}}
		must.ErrorIs(subloom.OnCues().Do(subloom.Shift(time.Second)).Apply(ctx, doc), context.Canceled)
		must.ErrorIs(subloom.OnCues().Delete().Apply(ctx, doc), context.Canceled)
		must.ErrorIs(subloom.OnCues().ForLines().Delete().Apply(ctx, doc), context.Canceled)
	})

	t.Run("skips comments and drawing lines", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		col := style.RGB(1, 2, 3)
		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Comment: true,
					Timing:  subloom.Timing{Start: time.Second, End: 2 * time.Second},
					Lines:   []subloom.Line{subloom.NewLine("  Note  ")},
				},
				{
					Timing: subloom.Timing{Start: time.Second, End: 1200 * time.Millisecond},
					Lines: []subloom.Line{
						subloom.NewLine("  Dialog  "),
						subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "m 0 0 l 10 10"}}, true),
					},
				},
			},
		}

		rule := subloom.OnCues().
			Do(subloom.Shift(500*time.Millisecond), subloom.ClampMinDuration(time.Second)).
			ForLines().
			Do(subloom.TrimSpace(), subloom.Lower(), subloom.Color(col), subloom.Bold())

		must.NoError(rule.Apply(t.Context(), doc))

		// Comment cue untouched.
		is.Equal(time.Second, doc.Cues[0].Timing.Start)
		is.Equal("  Note  ", doc.Cues[0].Lines[0].PlainText())
		is.True(doc.Cues[0].Lines[0].Style().IsZero())

		// Non-comment cue shifted and clamped; non-drawing line transformed & styled; drawing line untouched.
		is.Equal(1500*time.Millisecond, doc.Cues[1].Timing.Start)
		is.Equal(2500*time.Millisecond, doc.Cues[1].Timing.End)
		is.Equal("dialog", doc.Cues[1].Lines[0].PlainText())
		must.NotNil(doc.Cues[1].Lines[0].Style().Color)
		is.Equal(col, *doc.Cues[1].Lines[0].Style().Color)
		is.True(doc.Cues[1].Lines[0].Style().Bold)
		is.Equal("m 0 0 l 10 10", doc.Cues[1].Lines[1].PlainText())
		is.True(doc.Cues[1].Lines[1].Style().IsZero())
	})

	t.Run("CueRule and LineScope are immutable when branching", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		baseCue := subloom.OnCues().Do(subloom.Shift(time.Second))
		_ = baseCue.Do(subloom.Shift(5 * time.Second))
		_ = baseCue.Where(func(c *subloom.Cue) bool { return c.Index == 999 })

		baseScope := baseCue.ForLines(func(s string) bool { return strings.Contains(s, "foo") })
		branchA := baseScope.Where(func(s string) bool { return strings.Contains(s, "bar") }).Do(subloom.Upper())
		branchB := baseScope.Do(subloom.Lower())

		docA := &subloom.Document{
			Cues: []subloom.Cue{{
				Index:  1,
				Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
				Lines:  []subloom.Line{subloom.NewLine("FOO"), subloom.NewLine("foo bar")},
			}},
		}
		docB := docA.Clone()

		must.NoError(baseCue.Apply(t.Context(), docA.Clone()))
		must.NoError(branchA.Apply(t.Context(), docA))
		must.NoError(branchB.Apply(t.Context(), docB))

		is.Equal(2*time.Second, docA.Cues[0].Timing.Start)
		is.Equal("FOO", docA.Cues[0].Lines[0].PlainText())
		is.Equal("FOO BAR", docA.Cues[0].Lines[1].PlainText())

		is.Equal(2*time.Second, docB.Cues[0].Timing.Start)
		is.Equal("FOO", docB.Cues[0].Lines[0].PlainText())
		is.Equal("foo bar", docB.Cues[0].Lines[1].PlainText())
	})

	t.Run("multiple predicates AND together and nil predicates/actions are ignored", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{subloom.NewLine("alpha beta"), subloom.NewLine("alpha")},
				},
				{
					Index: 2,
					Lines: []subloom.Line{subloom.NewLine("alpha beta")},
				},
			},
		}

		rule := subloom.OnCues().
			Where(
				nil,
				func(c *subloom.Cue) bool { return c.Index == 1 },
				func(c *subloom.Cue) bool { return len(c.Lines) == 2 },
			).
			Do(nil).
			ForLines(
				nil,
				func(s string) bool { return strings.Contains(s, "alpha") },
				func(s string) bool { return strings.Contains(s, "beta") },
			).
			Where(nil, func(s string) bool { return len(s) > 5 }).
			Do(nil, subloom.Upper())

		must.NoError(rule.Apply(t.Context(), doc))
		is.Equal("ALPHA BETA", doc.Cues[0].Lines[0].PlainText())
		is.Equal("alpha", doc.Cues[0].Lines[1].PlainText())
		is.Equal("alpha beta", doc.Cues[1].Lines[0].PlainText())

		// Empty Do after ForLines returns parent CueRule unchanged.
		noopScopeRule := subloom.OnCues().
			Do(subloom.Shift(time.Second)).
			ForLines(func(string) bool { return true }).
			Do(nil)
		doc2 := &subloom.Document{
			Cues: []subloom.Cue{{
				Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
				Lines:  []subloom.Line{subloom.NewLine("keep")},
			}},
		}
		must.NoError(noopScopeRule.Apply(t.Context(), doc2))
		is.Equal(2*time.Second, doc2.Cues[0].Timing.Start)
		is.Equal("keep", doc2.Cues[0].Lines[0].PlainText())
	})

	t.Run("all line actions and styles", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		col := style.RGB(12, 34, 56)
		doc := &subloom.Document{
			Cues: []subloom.Cue{{Lines: []subloom.Line{
				subloom.NewSegmentedLine([]subloom.Segment{
					{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
					{Kind: subloom.SegmentText, Text: " (FOO 123) "},
					{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
				}, false),
			}}},
		}

		rule := subloom.OnCues().
			ForLines().
			Do(
				subloom.StripTags(),
				subloom.TrimSpace(),
				subloom.Lower(),
				subloom.Unwrap("(", ")"),
				subloom.Replace("foo", "bar"),
				subloom.ReplaceRegexp(regexp.MustCompile(`\d+`), "42"),
				subloom.Prepend("["),
				subloom.Append("]"),
				subloom.Wrap("<", ">"),
				subloom.Color(col),
				subloom.Italic(),
				subloom.Underline(),
				subloom.Strike(),
				subloom.Style(style.Style{Bold: true}),
			)

		must.NoError(rule.Apply(t.Context(), doc))

		line := doc.Cues[0].Lines[0]
		is.Equal("<[bar 42]>", line.PlainText())
		is.Len(line.Segments(), 1)
		st := line.Style()
		must.NotNil(st.Color)
		is.Equal(col, *st.Color)
		is.True(st.Bold)
		is.True(st.Italic)
		is.True(st.Underline)
		is.True(st.Strike)
	})

	t.Run("line-level transform and styling inside multi-line cue", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		sdhColor := style.RGB(150, 150, 150)
		doc := &subloom.Document{
			Cues: []subloom.Cue{{
				Timing: subloom.Timing{Start: time.Second, End: 3 * time.Second},
				Lines: []subloom.Line{
					subloom.NewLine("DOOR SOUND"),
					subloom.NewLine("hey! I'm back!"),
				},
			}},
		}

		rule := subloom.OnCues().
			Do(subloom.Shift(250*time.Millisecond)).
			ForLines(func(s string) bool { return s == "DOOR SOUND" }).
			Do(subloom.Lower(), subloom.Wrap("(", ")"), subloom.Color(sdhColor))

		must.NoError(rule.Apply(t.Context(), doc))

		is.Equal(1250*time.Millisecond, doc.Cues[0].Timing.Start)
		is.Equal(3250*time.Millisecond, doc.Cues[0].Timing.End)

		sdhLine := doc.Cues[0].Lines[0]
		is.Equal("(door sound)", sdhLine.PlainText())
		must.NotNil(sdhLine.Style().Color)
		is.Equal(sdhColor, *sdhLine.Style().Color)

		dialogLine := doc.Cues[0].Lines[1]
		is.Equal("hey! I'm back!", dialogLine.PlainText())
		is.True(dialogLine.Style().IsZero())
	})

	t.Run("whole-cue styling via ForLines().Do", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		col := style.RGB(200, 100, 50)
		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{subloom.NewLine("first"), subloom.NewLine("second")},
				},
				{
					Index: 2,
					Lines: []subloom.Line{subloom.NewLine("untouched")},
				},
			},
		}

		rule := subloom.OnCues().
			Where(func(c *subloom.Cue) bool { return c.Index == 1 }).
			ForLines().
			Do(subloom.Color(col), subloom.Bold())

		must.NoError(rule.Apply(t.Context(), doc))

		for _, line := range doc.Cues[0].Lines {
			must.NotNil(line.Style().Color)
			is.Equal(col, *line.Style().Color)
			is.True(line.Style().Bold)
		}
		is.True(doc.Cues[1].Lines[0].Style().IsZero())
	})

	t.Run("custom CueAction and LineAction propagate errors", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		cueErr := errors.New("cue fail")
		doc := &subloom.Document{
			Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("x")}}},
		}
		err := subloom.OnCues().Do(func(*subloom.Cue) error { return cueErr }).Apply(t.Context(), doc)
		must.ErrorIs(err, cueErr)

		lineErr := errors.New("line fail")
		err = subloom.OnCues().ForLines().Do(func(*subloom.Line) error { return lineErr }).Apply(t.Context(), doc)
		must.ErrorIs(err, lineErr)
	})

	t.Run("actions handle nil Cue and nil Line safely", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		must.NoError(subloom.Shift(time.Second)(nil))
		must.NoError(subloom.ClampMinDuration(time.Second)(nil))

		lineActions := []subloom.LineAction{
			subloom.Lower(),
			subloom.Upper(),
			subloom.TrimSpace(),
			subloom.Prepend("a"),
			subloom.Append("b"),
			subloom.Wrap("a", "b"),
			subloom.Unwrap("a", "b"),
			subloom.Replace("a", "b"),
			subloom.ReplaceRegexp(regexp.MustCompile(`a`), "b"),
			subloom.StripTags(),
			subloom.Color(style.RGB(1, 2, 3)),
			subloom.Bold(),
			subloom.Italic(),
			subloom.Underline(),
			subloom.Strike(),
			subloom.Style(style.Style{Bold: true}),
		}
		for _, action := range lineActions {
			must.NoError(action(nil))
		}
	})

	t.Run("LineScope does not implement Rule", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		var scope any = subloom.OnCues().ForLines()
		_, implementsRule := scope.(subloom.Rule)
		is.False(implementsRule)
	})
}

func TestCueRuleAndLineScopeDelete(t *testing.T) {
	t.Parallel()

	t.Run("CueRule.Delete removes matching cues including comments", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{Index: 1, Comment: true, Lines: []subloom.Line{}},
				{Index: 2, Lines: []subloom.Line{subloom.NewLine("keep")}},
				{Index: 3, Lines: []subloom.Line{subloom.NewLine("   ")}},
			},
		}

		must.NoError(subloom.OnCues().Where(subloom.EmptyCue()).Delete().Apply(t.Context(), doc))
		must.Len(doc.Cues, 1)
		is.Equal(2, doc.Cues[0].Index)
	})

	t.Run("LineScope.Delete standalone deletes matching lines and prunes empty non-comment cues", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{Index: 1, Lines: []subloom.Line{subloom.NewLine("[music]")}},
				{Index: 2, Lines: []subloom.Line{subloom.NewLine("[sfx]"), subloom.NewLine("Hello!")}},
				{Index: 3, Comment: true, Lines: []subloom.Line{subloom.NewLine("[comment]")}},
				{Index: 4, Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "[drawing]"}}, true)}},
			},
		}

		rule := subloom.OnCues().
			ForLines(func(s string) bool { return strings.HasPrefix(s, "[") }).
			Delete()

		must.NoError(rule.Apply(t.Context(), doc))

		must.Len(doc.Cues, 3)
		is.Equal(2, doc.Cues[0].Index)
		must.Len(doc.Cues[0].Lines, 1)
		is.Equal("Hello!", doc.Cues[0].Lines[0].PlainText())

		is.Equal(3, doc.Cues[1].Index)
		is.True(doc.Cues[1].Comment)

		is.Equal(4, doc.Cues[2].Index)
		is.True(doc.Cues[2].Lines[0].IsDrawing())
	})

	t.Run("LineScope.Delete runs prior cue ops before deleting and propagates errors", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{
				{
					Index:  1,
					Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("  [sfx]  "), subloom.NewLine("  Hello!  ")},
				},
				{
					Index:  2,
					Timing: subloom.Timing{Start: 5 * time.Second, End: 6 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("[sfx]")},
				},
			},
		}

		rule := subloom.OnCues().
			Where(func(c *subloom.Cue) bool { return c.Index == 1 }).
			Do(subloom.Shift(500 * time.Millisecond)).
			ForLines().
			Do(subloom.TrimSpace()).
			ForLines(func(s string) bool { return strings.HasPrefix(s, "[") }).
			Delete()

		must.NoError(rule.Apply(t.Context(), doc))

		must.Len(doc.Cues, 2)
		// Cue 1 had Shift and TrimSpace applied before "[sfx]" was deleted.
		is.Equal(1500*time.Millisecond, doc.Cues[0].Timing.Start)
		must.Len(doc.Cues[0].Lines, 1)
		is.Equal("Hello!", doc.Cues[0].Lines[0].PlainText())

		// Cue 2 did not match CueRule.Where, so it remained untouched.
		is.Equal(5*time.Second, doc.Cues[1].Timing.Start)
		must.Len(doc.Cues[1].Lines, 1)
		is.Equal("[sfx]", doc.Cues[1].Lines[0].PlainText())

		// Error from prior op propagates.
		sentinel := errors.New("prior op fail")
		errRule := subloom.OnCues().
			Do(func(*subloom.Cue) error { return sentinel }).
			ForLines(func(string) bool { return true }).
			Delete()
		is.ErrorIs(errRule.Apply(t.Context(), doc), sentinel)
	})
}
