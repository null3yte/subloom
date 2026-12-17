package subloom_test

import (
	"context"
	"errors"
	"testing"

	"github.com/null3yte/subloom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuleFunc(t *testing.T) {
	t.Parallel()

	t.Run("applies function to document", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var rule subloom.Rule = subloom.RuleFunc(func(_ context.Context, doc *subloom.Document) error {
			doc.Cues[0].Lines[0].SetText("updated")
			return nil
		})

		doc := &subloom.Document{
			Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("initial")}}},
		}
		must.NoError(rule.Apply(t.Context(), doc))
		is.Equal("updated", doc.Cues[0].Lines[0].PlainText())
	})

	t.Run("nil RuleFunc returns ErrNilRule", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		var fn subloom.RuleFunc
		err := fn.Apply(t.Context(), &subloom.Document{})
		is.ErrorIs(err, subloom.ErrNilRule)
	})
}

func TestChain(t *testing.T) {
	t.Parallel()

	t.Run("executes rules sequentially", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		r := subloom.Chain(
			subloom.OnCues().ForLines().Do(subloom.Lower()),
			subloom.OnCues().ForLines().Do(subloom.Append("!")),
		)
		doc := &subloom.Document{
			Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("HELLO")}}},
		}
		must.NoError(r.Apply(t.Context(), doc))
		is.Equal("hello!", doc.Cues[0].Lines[0].PlainText())
	})

	t.Run("supports nested Chain", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		inner := subloom.Chain(
			subloom.OnCues().ForLines().Do(subloom.TrimSpace()),
			subloom.OnCues().ForLines().Do(subloom.Lower()),
		)
		outer := subloom.Chain(
			inner,
			subloom.OnCues().ForLines().Do(subloom.Wrap("[", "]")),
		)
		doc := &subloom.Document{
			Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("  HELLO  ")}}},
		}
		must.NoError(outer.Apply(t.Context(), doc))
		is.Equal("[hello]", doc.Cues[0].Lines[0].PlainText())
	})

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		err := subloom.Chain(subloom.OnCues().ForLines().Do(subloom.Lower())).Apply(t.Context(), nil)
		is.ErrorIs(err, subloom.ErrNilDocument)
	})

	t.Run("nil rule returns ErrNilRule", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		err := subloom.Chain(subloom.OnCues().ForLines().Do(subloom.Lower()), nil).Apply(t.Context(), &subloom.Document{})
		is.ErrorIs(err, subloom.ErrNilRule)
	})

	t.Run("respects context cancellation", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		err := subloom.Chain(subloom.OnCues().ForLines().Do(subloom.Lower())).Apply(ctx, &subloom.Document{})
		is.ErrorIs(err, context.Canceled)
	})

	t.Run("propagates rule error", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		sentinel := errors.New("boom")
		err := subloom.Chain(
			subloom.RuleFunc(func(context.Context, *subloom.Document) error { return sentinel }),
		).Apply(t.Context(), &subloom.Document{})
		is.ErrorIs(err, sentinel)
	})
}
