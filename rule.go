package subloom

import (
	"context"
	"slices"
)

// Rule transforms or validates a subtitle Document in place.
type Rule interface {
	Apply(ctx context.Context, doc *Document) error
}

// RuleFunc adapts a function into a Rule.
type RuleFunc func(ctx context.Context, doc *Document) error

// Apply invokes f(ctx, doc) or returns ErrNilRule if f is nil.
func (f RuleFunc) Apply(ctx context.Context, doc *Document) error {
	if f == nil {
		return ErrNilRule
	}

	return f(ctx, doc)
}

// Chain combines rules into a single sequential Rule.
//
// Chain supports nesting (including chaining presets that are themselves chains),
// though nesting chained presets is not recommended because hidden multi-step
// ordering can cause unintended or order-dependent behavior; chaining
// individual rules directly is preferred.
func Chain(rules ...Rule) Rule {
	copied := slices.Clone(rules)

	return RuleFunc(func(ctx context.Context, doc *Document) error {
		return applyRules(ctx, doc, copied)
	})
}

func applyRules(ctx context.Context, doc *Document, rules []Rule) error {
	if doc == nil {
		return ErrNilDocument
	}

	for _, r := range rules {
		if r == nil {
			return ErrNilRule
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.Apply(ctx, doc); err != nil {
			return err
		}
	}

	return nil
}
