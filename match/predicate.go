// Package match provides composable text and Unicode predicates.
package match

// Predicate reports whether text satisfies a condition.
type Predicate func(text string) bool

// And returns a predicate that is true when both p and other return true.
// If either predicate is nil, the returned predicate always returns false.
func (p Predicate) And(other Predicate) Predicate {
	if p == nil || other == nil {
		return func(string) bool { return false }
	}
	return func(text string) bool {
		return p(text) && other(text)
	}
}

// Or returns a predicate that is true when either p or other returns true.
// Nil predicates are treated as always returning false.
func (p Predicate) Or(other Predicate) Predicate {
	return func(text string) bool {
		return (p != nil && p(text)) || (other != nil && other(text))
	}
}

// Not returns a predicate that negates p.
// If p is nil, the returned predicate always returns false.
func (p Predicate) Not() Predicate {
	return Not(p)
}

// All returns a predicate that is true when every non-nil predicate in preds returns true.
// An empty slice or a slice containing only nil predicates returns true.
func All(preds ...Predicate) Predicate {
	return func(text string) bool {
		for _, p := range preds {
			if p == nil {
				continue
			}
			if !p(text) {
				return false
			}
		}
		return true
	}
}

// Any returns a predicate that is true when at least one non-nil predicate in preds returns true.
// An empty slice or a slice containing only nil predicates returns false.
func Any(preds ...Predicate) Predicate {
	return func(text string) bool {
		for _, p := range preds {
			if p == nil {
				continue
			}
			if p(text) {
				return true
			}
		}
		return false
	}
}

// Not returns a predicate that negates p.
// If p is nil, the returned predicate always returns false.
func Not(p Predicate) Predicate {
	if p == nil {
		return func(string) bool { return false }
	}
	return func(text string) bool {
		return !p(text)
	}
}
