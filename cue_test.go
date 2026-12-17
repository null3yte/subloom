package subloom_test

import (
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/stretchr/testify/assert"
)

func TestTiming(t *testing.T) {
	t.Parallel()

	t.Run("duration", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		tm := subloom.Timing{Start: 1500 * time.Millisecond, End: 4 * time.Second}
		is.Equal(2500*time.Millisecond, tm.Duration())
	})

	tests := []struct {
		name  string
		start time.Duration
		end   time.Duration
		delta time.Duration
		want  subloom.Timing
	}{
		{
			name:  "positive shift",
			start: time.Second,
			end:   3 * time.Second,
			delta: 500 * time.Millisecond,
			want:  subloom.Timing{Start: 1500 * time.Millisecond, End: 3500 * time.Millisecond},
		},
		{
			name:  "negative shift clamps start to zero",
			start: time.Second,
			end:   3 * time.Second,
			delta: -2 * time.Second,
			want:  subloom.Timing{Start: 0, End: time.Second},
		},
		{
			name:  "negative shift clamps both to zero",
			start: time.Second,
			end:   2 * time.Second,
			delta: -5 * time.Second,
			want:  subloom.Timing{Start: 0, End: 0},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			tm := subloom.Timing{Start: tc.start, End: tc.end}
			is.Equal(tc.want, tm.Shift(tc.delta))
		})
	}
}

func TestCuePlainTextAndClone(t *testing.T) {
	t.Parallel()

	t.Run("nil cue plain text", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		var c *subloom.Cue
		is.Empty(c.PlainText())
	})

	t.Run("joins lines with newline", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		c := subloom.Cue{
			Lines: []subloom.Line{
				subloom.NewLine("first"),
				subloom.NewLine("second"),
			},
		}
		is.Equal("first\nsecond", c.PlainText())
	})

	t.Run("clone deep copies lines", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		orig := subloom.Cue{
			Index:  2,
			Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
			Lines:  []subloom.Line{subloom.NewLine("alpha")},
			Meta:   subloom.CueMeta{Layer: 1, Name: "Speaker"},
		}
		cloned := orig.Clone()
		is.Equal(orig, cloned)

		cloned.Lines[0].SetText("beta")
		is.Equal("alpha", orig.Lines[0].PlainText())
		is.Equal("beta", cloned.Lines[0].PlainText())
	})
}
