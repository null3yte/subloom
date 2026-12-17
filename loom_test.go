package subloom_test

import (
	"context"
	"testing"

	"github.com/null3yte/subloom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoom(t *testing.T) {
	t.Parallel()

	t.Run("weaves cloned document without mutating input", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		l := subloom.New(subloom.OnCues().ForLines().Do(subloom.TrimSpace())).
			Use(subloom.OnCues().ForLines().Do(subloom.Lower()))

		orig := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues:   []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("  HELLO  ")}}},
		}

		out, err := l.Weave(t.Context(), orig)
		must.NoError(err)
		must.NotNil(out)

		is.Equal("  HELLO  ", orig.Cues[0].Lines[0].PlainText())
		is.Equal("hello", out.Cues[0].Lines[0].PlainText())
	})

	t.Run("immutable Use", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		base := subloom.New(subloom.OnCues().ForLines().Do(subloom.Lower()))
		extended := base.Use(subloom.OnCues().ForLines().Do(subloom.Append("!")))

		doc := &subloom.Document{
			Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("HI")}}},
		}

		out1, err := base.Weave(t.Context(), doc)
		must.NoError(err)
		is.Equal("hi", out1.Cues[0].Lines[0].PlainText())

		out2, err := extended.Weave(t.Context(), doc)
		must.NoError(err)
		is.Equal("hi!", out2.Cues[0].Lines[0].PlainText())
	})

	t.Run("error cases", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		doc := &subloom.Document{}

		_, err := subloom.New().Weave(t.Context(), nil)
		must.ErrorIs(err, subloom.ErrNilDocument)

		_, err = subloom.New(nil).Weave(t.Context(), doc)
		must.ErrorIs(err, subloom.ErrNilRule)

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err = subloom.New(subloom.OnCues().ForLines().Do(subloom.Lower())).Weave(ctx, doc)
		must.ErrorIs(err, context.Canceled)
	})

	t.Run("nil Loom receiver works safely with Weave and Use", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		orig := &subloom.Document{
			Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("HI")}}},
		}

		var nilLoom *subloom.Loom

		cloned, err := nilLoom.Weave(t.Context(), orig)
		must.NoError(err)
		must.NotNil(cloned)
		is.Equal("HI", cloned.Cues[0].Lines[0].PlainText())
		cloned.Cues[0].Lines[0].SetText("mutated")
		is.Equal("HI", orig.Cues[0].Lines[0].PlainText())

		used := nilLoom.Use(subloom.OnCues().ForLines().Do(subloom.Lower()))
		out, err := used.Weave(t.Context(), orig)
		must.NoError(err)
		is.Equal("hi", out.Cues[0].Lines[0].PlainText())
		is.Equal("HI", orig.Cues[0].Lines[0].PlainText())
	})
}
