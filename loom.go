package subloom

import (
	"context"
	"slices"
)

// Loom is an immutable subtitle transformation pipeline.
type Loom struct {
	rules []Rule
}

// New creates a Loom initialized with rules.
func New(rules ...Rule) *Loom {
	return &Loom{
		rules: slices.Clone(rules),
	}
}

// Use returns a new Loom with additional rules appended.
func (l *Loom) Use(rules ...Rule) *Loom {
	if l == nil {
		return New(rules...)
	}

	combined := make([]Rule, 0, len(l.rules)+len(rules))
	combined = append(combined, l.rules...)
	combined = append(combined, rules...)

	return &Loom{
		rules: combined,
	}
}

// Weave clones doc, applies the configured rules sequentially, and returns the resulting Document.
func (l *Loom) Weave(ctx context.Context, doc *Document) (*Document, error) {
	if doc == nil {
		return nil, ErrNilDocument
	}

	var rules []Rule
	if l != nil {
		rules = l.rules
	}

	out := doc.Clone()
	if err := applyRules(ctx, out, rules); err != nil {
		return nil, err
	}
	return out, nil
}
