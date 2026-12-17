package preset

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/null3yte/subloom"
)

var (
	reMultiDash           = regexp.MustCompile(`-{2,}`)
	reTrailingLongDash    = regexp.MustCompile(`[ \t]*[\x{2013}\x{2014}\x{2015}]+[ \t]*$`)
	reEnCommaRun          = regexp.MustCompile(`,{2,}`)
	reFaCommaRun          = regexp.MustCompile(`،{2,}`)
	reUnneededPeriod      = regexp.MustCompile(`(\.)\s*([?!])`)
	reSpaceBeforePunct    = regexp.MustCompile(`[\p{Zs}\t]+([.?!,;:])`)
	reAfterPunctBeforeCap = regexp.MustCompile(`([.!?])([A-Z])`)
	reLeadingEllipses     = regexp.MustCompile(`^\s*\.\.\.\s*`)
)

// FixDoubleDash returns a Rule that converts runs of two or more hyphens and
// trailing long dashes (en-dash, em-dash, horizontal bar) into ellipses.
func FixDoubleDash() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(
		subloom.ReplaceRegexp(reMultiDash, "..."),
		subloom.ReplaceRegexp(reTrailingLongDash, "..."),
	)
}

// FixDuplicateCommas returns a Rule that collapses consecutive English and
// Persian commas into a single comma.
func FixDuplicateCommas() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(
		subloom.ReplaceRegexp(reEnCommaRun, ","),
		subloom.ReplaceRegexp(reFaCommaRun, "،"),
	)
}

// FixUnneededPeriods returns a Rule that removes stray periods immediately
// before or after question and exclamation marks while leaving ellipses intact.
func FixUnneededPeriods() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(
		stripUnneededPeriodAfterPunct,
		stripUnneededPeriodBeforePunct,
	)
}

func stripUnneededPeriodAfterPunct(l *subloom.Line) error {
	if l == nil {
		return nil
	}
	text := l.PlainText()
	if !strings.ContainsAny(text, "?!") || !strings.Contains(text, ".") {
		return nil
	}

	var b strings.Builder
	changed := false
	for i := 0; i < len(text); i++ {
		b.WriteByte(text[i])
		if isUnneededPeriodAfter(text, i) {
			changed = true
			i++
		}
	}
	if !changed {
		return nil
	}
	l.SetText(b.String())
	return nil
}

func isUnneededPeriodAfter(text string, i int) bool {
	if text[i] != '?' && text[i] != '!' {
		return false
	}
	if i+1 >= len(text) || text[i+1] != '.' {
		return false
	}
	// Leave ellipses after ? or ! (e.g. "What?...") untouched.
	return i+2 >= len(text) || text[i+2] != '.'
}

func stripUnneededPeriodBeforePunct(l *subloom.Line) error {
	if l == nil {
		return nil
	}
	text := l.PlainText()
	if !strings.Contains(text, ".") || !strings.ContainsAny(text, "?!") {
		return nil
	}

	matches := reUnneededPeriod.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return nil
	}

	var b strings.Builder
	last := 0
	changed := false
	for _, m := range matches {
		periodStart := m[2]
		if periodStart > 0 && text[periodStart-1] == '.' {
			continue
		}
		if !changed {
			changed = true
			b.Grow(len(text))
		}
		b.WriteString(text[last:m[0]])
		b.WriteString(text[m[4]:m[5]])
		last = m[1]
	}
	if !changed {
		return nil
	}
	b.WriteString(text[last:])
	l.SetText(b.String())
	return nil
}

// FixPunctuationSpacing returns a Rule that removes spaces before sentence
// punctuation and inserts a missing space after sentence enders followed by an
// uppercase letter.
func FixPunctuationSpacing() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(
		subloom.ReplaceRegexp(reSpaceBeforePunct, "$1"),
		insertSpaceAfterSentenceEnd,
	)
}

func insertSpaceAfterSentenceEnd(l *subloom.Line) error {
	if l == nil {
		return nil
	}
	text := l.PlainText()
	if !strings.ContainsAny(text, ".!?") {
		return nil
	}
	matches := reAfterPunctBeforeCap.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return nil
	}

	var b strings.Builder
	last := 0
	changed := false
	for _, m := range matches {
		punctIdx := m[2]
		capIdx := m[4]
		if text[punctIdx] == '.' && isInsideInitialism(text, punctIdx, capIdx) {
			continue
		}
		if !changed {
			changed = true
			b.Grow(len(text) + len(matches))
		}
		b.WriteString(text[last:capIdx])
		b.WriteByte(' ')
		last = capIdx
	}
	if !changed {
		return nil
	}
	b.WriteString(text[last:])
	l.SetText(b.String())
	return nil
}

func isInsideInitialism(text string, punctIdx, capIdx int) bool {
	if punctIdx < 1 || text[punctIdx-1] < 'A' || text[punctIdx-1] > 'Z' {
		return false
	}
	if punctIdx >= 2 && unicode.IsLetter(rune(text[punctIdx-2])) {
		return false
	}
	return capIdx+1 < len(text) && text[capIdx+1] == '.'
}

// RemoveLeadingEllipses returns a Rule that strips leading ellipses from each
// non-drawing line.
func RemoveLeadingEllipses() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(subloom.ReplaceRegexp(reLeadingEllipses, ""))
}

// RemoveTrailingEllipses returns a Rule that strips a trailing ellipsis from
// each non-drawing line without altering longer dot runs.
func RemoveTrailingEllipses() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(stripTrailingEllipsis)
}

func stripTrailingEllipsis(l *subloom.Line) error {
	if l == nil {
		return nil
	}
	text := l.PlainText()
	trimmed := strings.TrimRight(text, " \t")
	if !strings.HasSuffix(trimmed, "...") {
		return nil
	}
	prefix := strings.TrimSuffix(trimmed, "...")
	if strings.HasSuffix(prefix, ".") {
		return nil
	}
	l.SetText(strings.TrimRight(prefix, " \t"))
	return nil
}

// RemoveTrailingPeriod returns a Rule that strips a single trailing period from
// each non-drawing line while leaving ellipses untouched.
func RemoveTrailingPeriod() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(stripTrailingPeriod)
}

func stripTrailingPeriod(l *subloom.Line) error {
	if l == nil {
		return nil
	}
	text := l.PlainText()
	trimmed := strings.TrimRight(text, " \t")
	if !strings.HasSuffix(trimmed, ".") || strings.HasSuffix(trimmed, "..") || endsWithInitialism(trimmed) {
		return nil
	}
	l.SetText(strings.TrimSuffix(trimmed, "."))
	return nil
}

func endsWithInitialism(s string) bool {
	r1, w1 := utf8.DecodeLastRuneInString(s)
	if r1 != '.' {
		return false
	}
	s = s[:len(s)-w1]
	r2, w2 := utf8.DecodeLastRuneInString(s)
	if !unicode.IsLetter(r2) {
		return false
	}
	s = s[:len(s)-w2]
	r3, w3 := utf8.DecodeLastRuneInString(s)
	if r3 != '.' {
		return false
	}
	s = s[:len(s)-w3]
	r4, _ := utf8.DecodeLastRuneInString(s)
	return unicode.IsLetter(r4)
}
