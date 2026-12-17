package preset_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestFixRTL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		strategy   preset.RTLStrategy
		input      []string
		want       []string
		applyTwice bool
	}{
		{
			name:     "RTLMark prepends RLM to Arabic and Hebrew lines",
			strategy: preset.RTLMark,
			input:    []string{"سلام دنیا", "שלום עולם", "Hello world"},
			want:     []string{"\u200Fسلام دنیا", "\u200Fשלום עולם", "Hello world"},
		},
		{
			name:       "RTLMark is idempotent",
			strategy:   preset.RTLMark,
			input:      []string{"سلام", "\u200Fاز قبل"},
			want:       []string{"\u200Fسلام", "\u200Fاز قبل"},
			applyTwice: true,
		},
		{
			name:     "RTLIsolate wraps RTL lines with RLI and PDI",
			strategy: preset.RTLIsolate,
			input:    []string{"سلام دنیا", "Hello world"},
			want:     []string{"\u2067سلام دنیا\u2069", "Hello world"},
		},
		{
			name:       "RTLIsolate is idempotent",
			strategy:   preset.RTLIsolate,
			input:      []string{"سلام", "\u2067از قبل\u2069"},
			want:       []string{"\u2067سلام\u2069", "\u2067از قبل\u2069"},
			applyTwice: true,
		},
		{
			name:     "RTLMark does not duplicate RLM after leading spaces",
			strategy: preset.RTLMark,
			input:    []string{"  \u200Fسلام"},
			want:     []string{"  \u200Fسلام"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			cues := make([]subloom.Cue, len(tc.input))
			for i, line := range tc.input {
				cues[i] = makeCue(i+1, line)
			}
			doc := &subloom.Document{Cues: cues}

			rule := preset.FixRTL(tc.strategy)
			must.NoError(rule.Apply(context.Background(), doc))
			if tc.applyTwice {
				must.NoError(rule.Apply(context.Background(), doc))
			}

			must.Len(doc.Cues, len(tc.want))
			for i, want := range tc.want {
				is.Equal(want, doc.Cues[i].PlainText())
			}
		})
	}

	t.Run("invalid strategy returns ErrInvalidRTLStrategy", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		doc := &subloom.Document{Cues: []subloom.Cue{makeCue(1, "سلام")}}
		err := preset.FixRTL(preset.RTLStrategy(99)).Apply(context.Background(), doc)
		is.ErrorIs(err, preset.ErrInvalidRTLStrategy)
	})

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		err := preset.FixRTL(preset.RTLMark).Apply(context.Background(), nil)
		is.ErrorIs(err, subloom.ErrNilDocument)
	})
}
