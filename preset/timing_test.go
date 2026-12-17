package preset_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestEnsureMinGap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		minGap      time.Duration
		cues        []subloom.Cue
		wantTimings []subloom.Timing
	}{
		{
			name:   "pulls back zero-gap adjacent cue by DefaultMinGap",
			minGap: preset.DefaultMinGap,
			cues: []subloom.Cue{
				makeTimedCue(1, 1*time.Second, 2*time.Second, "First"),
				makeTimedCue(2, 2*time.Second, 3*time.Second, "Second"),
			},
			wantTimings: []subloom.Timing{
				{Start: 1 * time.Second, End: 1950 * time.Millisecond},
				{Start: 2 * time.Second, End: 3 * time.Second},
			},
		},
		{
			name:   "expands small gap to minGap",
			minGap: preset.DefaultMinGap,
			cues: []subloom.Cue{
				makeTimedCue(1, 1*time.Second, 1980*time.Millisecond, "First"),
				makeTimedCue(2, 2*time.Second, 3*time.Second, "Second"),
			},
			wantTimings: []subloom.Timing{
				{Start: 1 * time.Second, End: 1950 * time.Millisecond},
				{Start: 2 * time.Second, End: 3 * time.Second},
			},
		},
		{
			name:   "leaves cues with exact or larger gap untouched",
			minGap: preset.DefaultMinGap,
			cues: []subloom.Cue{
				makeTimedCue(1, 1*time.Second, 1950*time.Millisecond, "First"),
				makeTimedCue(2, 2*time.Second, 3*time.Second, "Second"),
				makeTimedCue(3, 3200*time.Millisecond, 4*time.Second, "Third"),
			},
			wantTimings: []subloom.Timing{
				{Start: 1 * time.Second, End: 1950 * time.Millisecond},
				{Start: 2 * time.Second, End: 3 * time.Second},
				{Start: 3200 * time.Millisecond, End: 4 * time.Second},
			},
		},
		{
			name:   "leaves overlapping cues untouched",
			minGap: preset.DefaultMinGap,
			cues: []subloom.Cue{
				makeTimedCue(1, 1*time.Second, 2500*time.Millisecond, "First"),
				makeTimedCue(2, 2*time.Second, 3*time.Second, "Second"),
			},
			wantTimings: []subloom.Timing{
				{Start: 1 * time.Second, End: 2500 * time.Millisecond},
				{Start: 2 * time.Second, End: 3 * time.Second},
			},
		},
		{
			name:   "skips comment cues when checking adjacency",
			minGap: preset.DefaultMinGap,
			cues: []subloom.Cue{
				makeTimedCue(1, 1*time.Second, 2*time.Second, "First"),
				{Index: 2, Comment: true, Timing: subloom.Timing{Start: 2 * time.Second, End: 2 * time.Second}, Lines: []subloom.Line{subloom.NewLine("comment")}},
				makeTimedCue(3, 2*time.Second, 3*time.Second, "Second"),
			},
			wantTimings: []subloom.Timing{
				{Start: 1 * time.Second, End: 1950 * time.Millisecond},
				{Start: 2 * time.Second, End: 2 * time.Second},
				{Start: 2 * time.Second, End: 3 * time.Second},
			},
		},
		{
			name:   "clamps very short cue end to Start + 1ms",
			minGap: preset.DefaultMinGap,
			cues: []subloom.Cue{
				makeTimedCue(1, 1000*time.Millisecond, 1030*time.Millisecond, "Flash"),
				makeTimedCue(2, 1030*time.Millisecond, 2*time.Second, "Next"),
			},
			wantTimings: []subloom.Timing{
				{Start: 1000 * time.Millisecond, End: 1001 * time.Millisecond},
				{Start: 1030 * time.Millisecond, End: 2 * time.Second},
			},
		},
		{
			name:   "leaves zero-duration cue untouched",
			minGap: preset.DefaultMinGap,
			cues: []subloom.Cue{
				makeTimedCue(1, 2*time.Second, 2*time.Second, "Zero"),
				makeTimedCue(2, 2*time.Second, 3*time.Second, "Next"),
			},
			wantTimings: []subloom.Timing{
				{Start: 2 * time.Second, End: 2 * time.Second},
				{Start: 2 * time.Second, End: 3 * time.Second},
			},
		},
		{
			name:   "zero minGap is a no-op",
			minGap: 0,
			cues: []subloom.Cue{
				makeTimedCue(1, 1*time.Second, 2*time.Second, "First"),
				makeTimedCue(2, 2*time.Second, 3*time.Second, "Second"),
			},
			wantTimings: []subloom.Timing{
				{Start: 1 * time.Second, End: 2 * time.Second},
				{Start: 2 * time.Second, End: 3 * time.Second},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			doc := &subloom.Document{Cues: tc.cues}
			must.NoError(preset.EnsureMinGap(tc.minGap).Apply(context.Background(), doc))

			gotTimings := make([]subloom.Timing, len(doc.Cues))
			for i := range doc.Cues {
				gotTimings[i] = doc.Cues[i].Timing
			}
			is.Equal(tc.wantTimings, gotTimings)
		})
	}

	t.Run("negative minGap returns ErrInvalidMinGap", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		doc := &subloom.Document{Cues: []subloom.Cue{makeTimedCue(1, 1*time.Second, 2*time.Second, "a")}}
		err := preset.EnsureMinGap(-time.Millisecond).Apply(context.Background(), doc)
		is.ErrorIs(err, preset.ErrInvalidMinGap)
	})

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		err := preset.EnsureMinGap(preset.DefaultMinGap).Apply(context.Background(), nil)
		is.ErrorIs(err, subloom.ErrNilDocument)
	})

	t.Run("cancelled context returns context error", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		doc := &subloom.Document{Cues: []subloom.Cue{makeTimedCue(1, 1*time.Second, 2*time.Second, "a")}}
		err := preset.EnsureMinGap(preset.DefaultMinGap).Apply(ctx, doc)
		is.ErrorIs(err, context.Canceled)
	})
}
