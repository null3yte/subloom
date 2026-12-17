package preset

import (
	"context"

	"github.com/null3yte/subloom"
)

// Renumber returns a Rule that reindexes non comment cues sequentially
// starting at 1. Comment cues keep their existing index and do not advance
// the counter.
func Renumber() subloom.Rule {
	return subloom.RuleFunc(func(ctx context.Context, doc *subloom.Document) error {
		if doc == nil {
			return subloom.ErrNilDocument
		}

		idx := 1
		for i := range doc.Cues {
			if err := ctx.Err(); err != nil {
				return err
			}
			if doc.Cues[i].Comment {
				continue
			}

			doc.Cues[i].Index = idx
			idx++
		}

		return nil
	})
}

// RemoveEmptyCues returns a Rule that deletes cues matching subloom.EmptyCue().
func RemoveEmptyCues() subloom.Rule {
	return subloom.OnCues().Where(subloom.EmptyCue()).Delete()
}
