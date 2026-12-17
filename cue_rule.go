package subloom

import (
	"context"
	"slices"
)

// CueRule is an immutable builder for rules that match and transform subtitle cues.
type CueRule struct {
	predicates []func(*Cue) bool
	ops        []CueAction
}

// OnCues starts a new CueRule matching subtitle cues.
func OnCues() CueRule {
	return CueRule{}
}

// Where narrows the CueRule to cues satisfying all preds.
func (r CueRule) Where(preds ...func(*Cue) bool) CueRule {
	nextPreds := make([]func(*Cue) bool, len(r.predicates), len(r.predicates)+len(preds))
	copy(nextPreds, r.predicates)
	for _, p := range preds {
		if p != nil {
			nextPreds = append(nextPreds, p)
		}
	}

	return CueRule{
		predicates: nextPreds,
		ops:        slices.Clone(r.ops),
	}
}

// Do appends cue actions to execute sequentially on matching cues.
func (r CueRule) Do(actions ...CueAction) CueRule {
	nextOps := make([]CueAction, len(r.ops), len(r.ops)+len(actions))
	copy(nextOps, r.ops)
	for _, a := range actions {
		if a != nil {
			nextOps = append(nextOps, a)
		}
	}

	return CueRule{
		predicates: slices.Clone(r.predicates),
		ops:        nextOps,
	}
}

// ForLines scopes subsequent line operations or deletion to non-drawing lines
// whose plain text satisfies all preds.
func (r CueRule) ForLines(preds ...func(string) bool) LineScope {
	var linePreds []func(string) bool
	if len(preds) > 0 {
		linePreds = make([]func(string) bool, 0, len(preds))
		for _, p := range preds {
			if p != nil {
				linePreds = append(linePreds, p)
			}
		}
	}

	return LineScope{
		parent:     cloneCueRule(r),
		predicates: linePreds,
	}
}

// Delete returns a Rule that removes all matching cues from the document.
func (r CueRule) Delete() Rule {
	preds := slices.Clone(r.predicates)

	return RuleFunc(func(ctx context.Context, doc *Document) error {
		if doc == nil {
			return ErrNilDocument
		}

		kept := make([]Cue, 0, len(doc.Cues))
		for i := range doc.Cues {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !matchesCuePredicates(&doc.Cues[i], preds) {
				kept = append(kept, doc.Cues[i])
			}
		}

		doc.Cues = kept
		return nil
	})
}

// Apply executes the CueRule across all non-comment cues in doc.
func (r CueRule) Apply(ctx context.Context, doc *Document) error {
	if doc == nil {
		return ErrNilDocument
	}

	for i := range doc.Cues {
		if err := ctx.Err(); err != nil {
			return err
		}
		if doc.Cues[i].Comment || !matchesCuePredicates(&doc.Cues[i], r.predicates) {
			continue
		}

		for _, op := range r.ops {
			if err := op(&doc.Cues[i]); err != nil {
				return err
			}
		}
	}

	return nil
}

// LineScope is an immutable intermediate builder scoped to matching lines within
// a CueRule. It does not implement Rule; call Do or Delete to produce a Rule.
type LineScope struct {
	parent     CueRule
	predicates []func(string) bool
}

// Where narrows the LineScope to lines whose plain text satisfies all preds.
func (s LineScope) Where(preds ...func(string) bool) LineScope {
	nextPreds := make([]func(string) bool, len(s.predicates), len(s.predicates)+len(preds))
	copy(nextPreds, s.predicates)
	for _, p := range preds {
		if p != nil {
			nextPreds = append(nextPreds, p)
		}
	}

	return LineScope{
		parent:     cloneCueRule(s.parent),
		predicates: nextPreds,
	}
}

// Do attaches line actions for matching non-drawing lines and returns the
// updated CueRule.
func (s LineScope) Do(actions ...LineAction) CueRule {
	var copiedActions []LineAction
	if len(actions) > 0 {
		copiedActions = make([]LineAction, 0, len(actions))
		for _, a := range actions {
			if a != nil {
				copiedActions = append(copiedActions, a)
			}
		}
	}
	if len(copiedActions) == 0 {
		return cloneCueRule(s.parent)
	}

	linePreds := slices.Clone(s.predicates)
	return s.parent.Do(func(c *Cue) error {
		for j := range c.Lines {
			line := &c.Lines[j]
			if line.IsDrawing() || !matchesLinePredicates(line, linePreds) {
				continue
			}

			for _, action := range copiedActions {
				if err := action(line); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

// Delete returns a Rule that runs any prior cue operations on matching
// non-comment cues, deletes matching non-drawing lines, and prunes cues that
// become empty as a result.
func (s LineScope) Delete() Rule {
	parentPreds := slices.Clone(s.parent.predicates)
	parentOps := slices.Clone(s.parent.ops)
	linePreds := slices.Clone(s.predicates)

	return RuleFunc(func(ctx context.Context, doc *Document) error {
		if doc == nil {
			return ErrNilDocument
		}

		keptCues := make([]Cue, 0, len(doc.Cues))
		for i := range doc.Cues {
			if err := ctx.Err(); err != nil {
				return err
			}

			c := &doc.Cues[i]
			if c.Comment || !matchesCuePredicates(c, parentPreds) {
				keptCues = append(keptCues, *c)
				continue
			}

			cue, keep, err := deleteCueLines(c, parentOps, linePreds)
			if err != nil {
				return err
			}
			if keep {
				keptCues = append(keptCues, cue)
			}
		}

		doc.Cues = keptCues
		return nil
	})
}

func deleteCueLines(c *Cue, parentOps []CueAction, linePreds []func(string) bool) (Cue, bool, error) {
	cue := *c
	for _, op := range parentOps {
		if err := op(&cue); err != nil {
			return Cue{}, false, err
		}
	}
	cue.Lines = filterLines(cue.Lines, linePreds)
	return cue, len(cue.Lines) > 0, nil
}

func cloneCueRule(r CueRule) CueRule {
	return CueRule{
		predicates: slices.Clone(r.predicates),
		ops:        slices.Clone(r.ops),
	}
}

func matchesCuePredicates(cue *Cue, preds []func(*Cue) bool) bool {
	for _, p := range preds {
		if !p(cue) {
			return false
		}
	}
	return true
}

func matchesLinePredicates(line *Line, preds []func(string) bool) bool {
	if len(preds) == 0 {
		return true
	}

	plain := line.PlainText()
	for _, p := range preds {
		if !p(plain) {
			return false
		}
	}

	return true
}

func filterLines(lines []Line, preds []func(string) bool) []Line {
	for i := range lines {
		if !lines[i].IsDrawing() && matchesLinePredicates(&lines[i], preds) {
			kept := make([]Line, i, len(lines)-1)
			copy(kept, lines[:i])
			for j := i + 1; j < len(lines); j++ {
				if lines[j].IsDrawing() || !matchesLinePredicates(&lines[j], preds) {
					kept = append(kept, lines[j])
				}
			}
			return kept
		}
	}
	return lines
}
