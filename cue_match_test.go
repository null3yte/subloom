package subloom_test

import (
	"strings"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/stretchr/testify/assert"
)

func TestCueMatchers(t *testing.T) {
	t.Parallel()

	isNonEmpty := func(s string) bool { return strings.TrimSpace(s) != "" }

	t.Run("AllLines", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		pred := subloom.AllLines(isNonEmpty)
		is.False(pred(nil))
		is.False(pred(&subloom.Cue{}))
		is.True(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("a"), subloom.NewLine("b")}}))
		is.False(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("a"), subloom.NewLine(" ")}}))
	})

	t.Run("AnyLine", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		pred := subloom.AnyLine(isNonEmpty)
		is.False(pred(nil))
		is.False(pred(&subloom.Cue{}))
		is.True(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine(" "), subloom.NewLine("b")}}))
		is.False(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine(" ")}}))
	})

	t.Run("CueText", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		pred := subloom.CueText(func(s string) bool { return s == "a\nb" })
		is.False(pred(nil))
		is.True(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("a"), subloom.NewLine("b")}}))
		is.False(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("a")}}))
	})

	t.Run("EmptyCue", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		pred := subloom.EmptyCue()
		is.False(pred(nil))
		is.True(pred(&subloom.Cue{}))
		is.True(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("  \t ")}}))
		is.False(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("text")}}))
	})

	t.Run("LineCount", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		pred := subloom.LineCount(2)
		is.False(pred(nil))
		is.True(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("a"), subloom.NewLine("b")}}))
		is.False(pred(&subloom.Cue{Lines: []subloom.Line{subloom.NewLine("a")}}))
	})

	t.Run("MinDuration and MaxDuration", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		cue := &subloom.Cue{Timing: subloom.Timing{Start: time.Second, End: 3 * time.Second}}
		is.False(subloom.MinDuration(time.Second)(nil))
		is.True(subloom.MinDuration(2 * time.Second)(cue))
		is.False(subloom.MinDuration(3 * time.Second)(cue))

		is.False(subloom.MaxDuration(time.Second)(nil))
		is.True(subloom.MaxDuration(2 * time.Second)(cue))
		is.False(subloom.MaxDuration(time.Second)(cue))
	})
}
