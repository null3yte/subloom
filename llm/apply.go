package llm

import (
	"fmt"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/tags"
)

// ApplyOptions configures how ApplyOperations commits line edits and deletions.
type ApplyOptions struct {
	TagMode                TagMode
	EnforceTagPreservation bool
	Table                  *tags.Table
}

// ApplyOperations clones doc, applies edit and delete LineOperations, restores
// simplified tags if opts.Table is provided, and prunes cues whose lines are all deleted.
func ApplyOperations(doc *subloom.Document, ops []LineOperation, opts ApplyOptions) (*subloom.Document, error) {
	if doc == nil {
		return nil, ErrNilDocument
	}
	return applyOperationsInPlace(doc.Clone(), ops, opts)
}

func applyOperationsInPlace(out *subloom.Document, ops []LineOperation, opts ApplyOptions) (*subloom.Document, error) {
	if out == nil {
		return nil, ErrNilDocument
	}

	deleted := make(map[int]map[int]bool)

	for _, op := range ops {
		if err := applySingleOperation(out, op, deleted, opts.TagMode); err != nil {
			return nil, err
		}
	}

	// Restore simplified tags before deleting cues so PerCue slice positions remain aligned.
	if opts.TagMode == TagModeSimplified && opts.Table != nil {
		policy := tags.RestoreBestEffort
		if opts.EnforceTagPreservation {
			policy = tags.RestoreStrict
		}
		var err error
		out, err = opts.Table.Restore(out, policy)
		if err != nil {
			return nil, err
		}
	}

	if len(deleted) > 0 {
		out.Cues = pruneDeletedLinesAndCues(out.Cues, deleted)
	}

	return out, nil
}

func applySingleOperation(
	out *subloom.Document,
	op LineOperation,
	deleted map[int]map[int]bool,
	mode TagMode,
) error {
	cuePos := op.CueID - 1
	linePos := op.LineNumber - 1
	if cuePos < 0 || cuePos >= len(out.Cues) {
		return fmt.Errorf("%w: cue %d out of range", ErrValidationFailed, op.CueID)
	}
	cue := &out.Cues[cuePos]
	if cue.Comment {
		return fmt.Errorf("%w: cue %d is a comment cue", ErrValidationFailed, op.CueID)
	}
	if linePos < 0 || linePos >= len(cue.Lines) {
		return fmt.Errorf("%w: cue %d line %d out of range", ErrValidationFailed, op.CueID, op.LineNumber)
	}
	if cue.Lines[linePos].IsDrawing() {
		return fmt.Errorf("%w: cue %d line %d is a drawing line", ErrValidationFailed, op.CueID, op.LineNumber)
	}

	switch op.Op {
	case OpEditLine:
		orig := cue.Lines[linePos]
		cue.Lines[linePos] = ParseEditedLine(op.Text, orig, out.Format, mode)
	case OpDeleteLine:
		if deleted[cuePos] == nil {
			deleted[cuePos] = make(map[int]bool)
		}
		deleted[cuePos][linePos] = true
	default:
		return fmt.Errorf("%w: unsupported op %q", ErrValidationFailed, op.Op)
	}
	return nil
}

func pruneDeletedLinesAndCues(cues []subloom.Cue, deleted map[int]map[int]bool) []subloom.Cue {
	keptCues := make([]subloom.Cue, 0, len(cues))

	for cuePos := range cues {
		cue := cues[cuePos]
		delLines, hasDeletes := deleted[cuePos]
		if !hasDeletes || cue.Comment {
			keptCues = append(keptCues, cue)
			continue
		}

		keptLines := make([]subloom.Line, 0, len(cue.Lines))
		for linePos := range cue.Lines {
			if !delLines[linePos] {
				keptLines = append(keptLines, cue.Lines[linePos])
			}
		}
		if len(keptLines) > 0 {
			cue.Lines = keptLines
			keptCues = append(keptCues, cue)
		}
	}

	return keptCues
}
