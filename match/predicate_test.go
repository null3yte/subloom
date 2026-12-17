package match_test

import (
	"testing"

	"github.com/null3yte/subloom/match"
	"github.com/stretchr/testify/assert"
)

func TestPredicateAnd(t *testing.T) {
	t.Parallel()

	isNonEmpty := match.Predicate(func(s string) bool { return s != "" })
	hasA := match.Predicate(func(s string) bool { return len(s) > 0 && s[0] == 'a' })

	tests := []struct {
		name string
		p    match.Predicate
		q    match.Predicate
		text string
		want bool
	}{
		{name: "both true", p: isNonEmpty, q: hasA, text: "abc", want: true},
		{name: "first false", p: isNonEmpty, q: hasA, text: "", want: false},
		{name: "second false", p: isNonEmpty, q: hasA, text: "bcd", want: false},
		{name: "first nil", p: nil, q: hasA, text: "abc", want: false},
		{name: "second nil", p: isNonEmpty, q: nil, text: "abc", want: false},
		{name: "both nil", p: nil, q: nil, text: "abc", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := tc.p.And(tc.q)(tc.text)
			is.Equal(tc.want, got)
		})
	}
}

func TestPredicateOr(t *testing.T) {
	t.Parallel()

	isEmpty := match.Predicate(func(s string) bool { return s == "" })
	startsA := match.Predicate(func(s string) bool { return len(s) > 0 && s[0] == 'a' })

	tests := []struct {
		name string
		p    match.Predicate
		q    match.Predicate
		text string
		want bool
	}{
		{name: "first true", p: isEmpty, q: startsA, text: "", want: true},
		{name: "second true", p: isEmpty, q: startsA, text: "abc", want: true},
		{name: "both false", p: isEmpty, q: startsA, text: "xyz", want: false},
		{name: "first nil second true", p: nil, q: startsA, text: "abc", want: true},
		{name: "first nil second false", p: nil, q: startsA, text: "xyz", want: false},
		{name: "first true second nil", p: isEmpty, q: nil, text: "", want: true},
		{name: "both nil", p: nil, q: nil, text: "abc", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := tc.p.Or(tc.q)(tc.text)
			is.Equal(tc.want, got)
		})
	}
}

func TestPredicateNot(t *testing.T) {
	t.Parallel()

	isEmpty := match.Predicate(func(s string) bool { return s == "" })

	tests := []struct {
		name string
		p    match.Predicate
		text string
		want bool
	}{
		{name: "negate true", p: isEmpty, text: "", want: false},
		{name: "negate false", p: isEmpty, text: "hello", want: true},
		{name: "nil receiver", p: nil, text: "hello", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, tc.p.Not()(tc.text))
			is.Equal(tc.want, match.Not(tc.p)(tc.text))
		})
	}
}

func TestAll(t *testing.T) {
	t.Parallel()

	hasMinLen := match.Predicate(func(s string) bool { return len(s) >= 3 })
	startsA := match.Predicate(func(s string) bool { return len(s) > 0 && s[0] == 'a' })

	tests := []struct {
		name  string
		preds []match.Predicate
		text  string
		want  bool
	}{
		{name: "empty", preds: nil, text: "anything", want: true},
		{name: "only nil", preds: []match.Predicate{nil}, text: "anything", want: true},
		{name: "all match", preds: []match.Predicate{hasMinLen, startsA}, text: "abcd", want: true},
		{name: "one fails", preds: []match.Predicate{hasMinLen, startsA}, text: "ab", want: false},
		{name: "skips nil and matches", preds: []match.Predicate{nil, hasMinLen, nil, startsA}, text: "abcd", want: true},
		{name: "skips nil and fails", preds: []match.Predicate{nil, hasMinLen, nil, startsA}, text: "xyz", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := match.All(tc.preds...)(tc.text)
			is.Equal(tc.want, got)
		})
	}
}

func TestAny(t *testing.T) {
	t.Parallel()

	hasMinLen := match.Predicate(func(s string) bool { return len(s) >= 5 })
	startsA := match.Predicate(func(s string) bool { return len(s) > 0 && s[0] == 'a' })

	tests := []struct {
		name  string
		preds []match.Predicate
		text  string
		want  bool
	}{
		{name: "empty", preds: nil, text: "anything", want: false},
		{name: "only nil", preds: []match.Predicate{nil}, text: "anything", want: false},
		{name: "first matches", preds: []match.Predicate{hasMinLen, startsA}, text: "12345", want: true},
		{name: "second matches", preds: []match.Predicate{hasMinLen, startsA}, text: "ab", want: true},
		{name: "none match", preds: []match.Predicate{hasMinLen, startsA}, text: "xy", want: false},
		{name: "skips nil and matches", preds: []match.Predicate{nil, startsA, nil}, text: "abc", want: true},
		{name: "skips nil and fails", preds: []match.Predicate{nil, startsA, nil}, text: "xyz", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			got := match.Any(tc.preds...)(tc.text)
			is.Equal(tc.want, got)
		})
	}
}
