package preset

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/null3yte/subloom"
)

const musicNote = "♪"

var (
	reMusicAfterWord  = regexp.MustCompile(`(\x{266A})([\p{L}\p{N}_])`)
	reMusicBeforeWord = regexp.MustCompile(`([\p{L}\p{N}_])(\x{266A})`)
	reWhitespaceRun   = regexp.MustCompile(`[ \t]+`)
)

// DigitFormat selects the target numeral script for ConvertDigits.
type DigitFormat uint8

const (
	// DigitsEnglish converts Persian digits (۰ to ۹) to ASCII digits (0 to 9).
	DigitsEnglish DigitFormat = iota
	// DigitsPersian converts ASCII digits (0 to 9) to Persian digits (۰ to ۹).
	DigitsPersian
)

var (
	persianDigitReplacer = strings.NewReplacer(
		"0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴",
		"5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹",
	)
	englishDigitReplacer = strings.NewReplacer(
		"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
		"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	)
)

// NormalizeMusicSymbols returns a Rule that standardizes music notation to ♪,
// converts double apostrophes (”) to double quotes ("), turns "? text ?"
// into "♪ text ♪", and ensures spacing around music notes.
func NormalizeMusicSymbols() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(normalizeLineMusicSymbols)
}

func normalizeLineMusicSymbols(l *subloom.Line) error {
	if l == nil {
		return nil
	}

	orig := l.PlainText()
	text := strings.ReplaceAll(orig, "''", `"`)
	text = convertQuestionMusic(text)
	text = strings.ReplaceAll(text, "♫", musicNote)
	text = strings.ReplaceAll(text, "âTª", musicNote)
	if strings.Contains(text, "#") {
		text = replaceMusicHash(text)
	}

	if strings.Contains(text, musicNote) {
		text = reMusicAfterWord.ReplaceAllString(text, "$1 $2")
		text = reMusicBeforeWord.ReplaceAllString(text, "$1 $2")
		text = reWhitespaceRun.ReplaceAllString(text, " ")
		text = strings.TrimSpace(text)
	}

	if text != orig {
		l.SetText(text)
	}
	return nil
}

func convertQuestionMusic(text string) string {
	stripped := strings.TrimSpace(text)
	leadingQuote, trailingQuote := "", ""
	core := stripped
	if len(stripped) > 1 {
		if (strings.HasPrefix(stripped, `"`) && strings.HasSuffix(stripped, `"`)) ||
			(strings.HasPrefix(stripped, `'`) && strings.HasSuffix(stripped, `'`)) {
			leadingQuote = stripped[:1]
			trailingQuote = stripped[len(stripped)-1:]
			core = stripped[1 : len(stripped)-1]
		}
	}
	if strings.HasPrefix(core, "?") && strings.HasSuffix(core, "?") && len(core) > 1 {
		inner := strings.TrimSpace(core[1 : len(core)-1])
		if !hasAlphaNum(inner) {
			return text
		}
		return leadingQuote + musicNote + " " + inner + " " + musicNote + trailingQuote
	}
	return text
}

func hasAlphaNum(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func replaceMusicHash(text string) string {
	var out strings.Builder
	out.Grow(len(text))

	var prevRune rune
	hasPrev := false
	for i, r := range text {
		if r != '#' {
			out.WriteRune(r)
			prevRune = r
			hasPrev = true
			continue
		}
		// Keep hashtags, alphanumeric identifiers, and musical/language sharps (e.g. C#) untouched.
		nextRune, nextW := utf8.DecodeRuneInString(text[i+1:])
		if (nextW > 0 && isHashIdent(nextRune)) || (hasPrev && unicode.IsLetter(prevRune)) {
			out.WriteByte('#')
		} else {
			out.WriteString(musicNote)
		}
		prevRune = '#'
		hasPrev = true
	}
	return out.String()
}

func isHashIdent(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// ConvertDigits returns a Rule that converts numeric digits on every
// non-drawing line to target.
func ConvertDigits(target DigitFormat) subloom.Rule {
	var replacer *strings.Replacer
	switch target {
	case DigitsEnglish:
		replacer = englishDigitReplacer
	case DigitsPersian:
		replacer = persianDigitReplacer
	default:
		return subloom.RuleFunc(func(context.Context, *subloom.Document) error {
			return fmt.Errorf("%w: %d", ErrInvalidDigitFormat, target)
		})
	}

	return subloom.OnCues().
		ForLines().Do(func(l *subloom.Line) error {
		if l == nil {
			return nil
		}
		orig := l.PlainText()
		next := replacer.Replace(orig)
		if next != orig {
			l.SetText(next)
		}
		return nil
	})
}
