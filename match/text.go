package match

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// WrappedIn returns a predicate that is true when trimmed text starts with openDelim,
// ends with closeDelim, and is at least len(openDelim)+len(closeDelim) bytes long.
func WrappedIn(openDelim, closeDelim string) Predicate {
	minLen := len(openDelim) + len(closeDelim)
	return func(text string) bool {
		trimmed := strings.TrimSpace(text)
		return len(trimmed) >= minLen &&
			strings.HasPrefix(trimmed, openDelim) &&
			strings.HasSuffix(trimmed, closeDelim)
	}
}

// Prefix returns a predicate that is true when text begins with s.
func Prefix(s string) Predicate {
	return func(text string) bool {
		return strings.HasPrefix(text, s)
	}
}

// Suffix returns a predicate that is true when text ends with s.
func Suffix(s string) Predicate {
	return func(text string) bool {
		return strings.HasSuffix(text, s)
	}
}

// Contains returns a predicate that is true when s is within text.
func Contains(s string) Predicate {
	return func(text string) bool {
		return strings.Contains(text, s)
	}
}

// ContainsFold returns a predicate that performs a case-insensitive substring check.
func ContainsFold(s string) Predicate {
	if s == "" {
		return func(string) bool { return true }
	}
	lower := strings.ToLower(s)
	return func(text string) bool {
		return strings.Contains(strings.ToLower(text), lower)
	}
}

// Regexp returns a predicate that is true when re matches text.
// If re is nil, the returned predicate always returns false.
func Regexp(re *regexp.Regexp) Predicate {
	if re == nil {
		return func(string) bool { return false }
	}
	return re.MatchString
}

// MinLetters returns a predicate that is true when text contains at least n letter runes.
func MinLetters(n int) Predicate {
	if n <= 0 {
		return func(string) bool { return true }
	}
	return func(text string) bool {
		count := 0
		for _, r := range text {
			if unicode.IsLetter(r) {
				count++
				if count >= n {
					return true
				}
			}
		}
		return false
	}
}

// MaxRunes returns a predicate that is true when text contains at most n runes.
func MaxRunes(n int) Predicate {
	if n < 0 {
		return func(string) bool { return false }
	}
	return func(text string) bool {
		return len(text) <= n || utf8.RuneCountInString(text) <= n
	}
}

// Blank returns a predicate that is true when text contains only whitespace.
func Blank() Predicate {
	return func(text string) bool {
		return strings.TrimSpace(text) == ""
	}
}
