package match

import "unicode"

type textDirection int

const (
	dirUnknown textDirection = iota
	dirRTL
	dirLTR
)

var rtlScripts = []*unicode.RangeTable{
	unicode.Arabic,
	unicode.Hebrew,
	unicode.Syriac,
	unicode.Thaana,
	unicode.Nko,
	unicode.Mandaic,
	unicode.Samaritan,
}

// AllUpper returns a predicate that is true when text contains at least one cased letter
// and every cased letter is uppercase.
func AllUpper() Predicate {
	return func(text string) bool {
		hasCased := false
		for _, r := range text {
			if unicode.IsUpper(r) {
				hasCased = true
				continue
			}
			if unicode.IsLower(r) {
				return false
			}
		}
		return hasCased
	}
}

// AllLower returns a predicate that is true when text contains at least one cased letter
// and every cased letter is lowercase.
func AllLower() Predicate {
	return func(text string) bool {
		hasCased := false
		for _, r := range text {
			if unicode.IsLower(r) {
				hasCased = true
				continue
			}
			if unicode.IsUpper(r) {
				return false
			}
		}
		return hasCased
	}
}

// HasScript returns a predicate that is true when text contains any rune in rt.
// If rt is nil, the returned predicate always returns false.
func HasScript(rt *unicode.RangeTable) Predicate {
	if rt == nil {
		return func(string) bool { return false }
	}
	return func(text string) bool {
		for _, r := range text {
			if unicode.Is(rt, r) {
				return true
			}
		}
		return false
	}
}

// IsRTL returns a predicate that is true when the first strong directional rune in text
// belongs to a right-to-left script or is an RTL directional mark.
func IsRTL() Predicate {
	return func(text string) bool {
		return detectDirection(text) == dirRTL
	}
}

// IsLTR returns a predicate that is true when the first strong directional rune in text
// is a left-to-right letter or an LTR directional mark.
func IsLTR() Predicate {
	return func(text string) bool {
		return detectDirection(text) == dirLTR
	}
}

func detectDirection(text string) textDirection {
	for _, r := range text {
		switch {
		case r == '\u200F' || r == '\u061C':
			return dirRTL
		case r == '\u200E':
			return dirLTR
		case r >= '\u2066' && r <= '\u2069':
			continue
		case unicode.In(r, rtlScripts...):
			return dirRTL
		case unicode.IsLetter(r):
			return dirLTR
		}
	}
	return dirUnknown
}
