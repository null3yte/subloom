package preset

import (
	"context"
	"fmt"
	"time"

	"github.com/null3yte/subloom"
)

// DefaultMinGap is the recommended minimum gap between consecutive
// non overlapping cues (50ms avoids inclusive boundary checks and frame or
// centisecond rounding collisions).
const DefaultMinGap = 50 * time.Millisecond

// EnsureMinGap returns a Rule that enforces at least minGap between
// consecutive non comment, non overlapping cues by pulling the preceding cue's
// End earlier.
//
// Overlapping cues (next.Start < prev.End) and cues already separated by at
// least minGap are left untouched. If pulling End back would make the
// preceding cue zero length or negative, End is clamped to prev.Start + 1ms.
// Negative minGap values fail with ErrInvalidMinGap when applied.
func EnsureMinGap(minGap time.Duration) subloom.Rule {
	return subloom.RuleFunc(func(ctx context.Context, doc *subloom.Document) error {
		if minGap < 0 {
			return fmt.Errorf("%w: %s", ErrInvalidMinGap, minGap)
		}
		if doc == nil {
			return subloom.ErrNilDocument
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if minGap == 0 {
			return nil
		}

		prevIdx := -1
		for i := range doc.Cues {
			if err := ctx.Err(); err != nil {
				return err
			}
			if doc.Cues[i].Comment {
				continue
			}
			if prevIdx >= 0 {
				adjustCueGap(&doc.Cues[prevIdx], &doc.Cues[i], minGap)
			}
			prevIdx = i
		}

		return nil
	})
}

func adjustCueGap(prev, curr *subloom.Cue, minGap time.Duration) {
	if prev.Timing.End <= prev.Timing.Start {
		return
	}

	gap := curr.Timing.Start - prev.Timing.End
	if gap < 0 || gap >= minGap {
		return
	}

	targetEnd := curr.Timing.Start - minGap
	minEnd := prev.Timing.Start + time.Millisecond
	prev.Timing.End = max(minEnd, targetEnd)
}
