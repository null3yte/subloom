package preset

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/match"
)

var (
	reSpeakerLabelOnly = regexp.MustCompile(`^\s*\p{Lu}[\p{Lu}0-9 .'-]{0,25}:\s*$`)
	reMusicNotes       = regexp.MustCompile(`[♪♫][^♪♫]*[♪♫]`)
)

type spanFinder func(string) [][]int

// RemoveBracketed returns a Rule that strips single line and multi line
// bracketed annotations ([...]), normalizes whitespace, deletes blank lines,
// and prunes empty cues.
func RemoveBracketed() subloom.Rule {
	return stripSpanRule(balancedSpanFinder('[', ']'))
}

// RemoveParenthesized returns a Rule that strips single line and multi line
// parenthesized annotations ((...)), normalizes whitespace, deletes blank
// lines, and prunes empty cues.
func RemoveParenthesized() subloom.Rule {
	return stripSpanRule(balancedSpanFinder('(', ')'))
}

// RemoveMusicNotes returns a Rule that strips single line and multi line music
// note spans (♪...♪ and ♫...♫), normalizes whitespace, deletes blank lines,
// and prunes empty cues.
func RemoveMusicNotes() subloom.Rule {
	return stripSpanRule(func(s string) [][]int {
		return reMusicNotes.FindAllStringIndex(s, -1)
	})
}

// RemoveSpeakerLabels returns a Rule that deletes lines consisting solely of
// an uppercase speaker label (e.g. "JOHN:") and prunes cues that become empty.
func RemoveSpeakerLabels() subloom.Rule {
	return subloom.OnCues().
		ForLines(match.Regexp(reSpeakerLabelOnly)).Delete()
}

func balancedSpanFinder(openRune, closeRune rune) spanFinder {
	return func(text string) [][]int {
		var stack []int
		var spans [][]int
		for i, r := range text {
			switch r {
			case openRune:
				stack = append(stack, i)
			case closeRune:
				if len(stack) == 0 {
					continue
				}
				start := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if len(stack) == 0 {
					spans = append(spans, []int{start, i + utf8.RuneLen(r)})
				}
			}
		}
		return spans
	}
}

func stripSpanRule(findSpans spanFinder) subloom.Rule {
	return subloom.RuleFunc(func(ctx context.Context, doc *subloom.Document) error {
		if doc == nil {
			return subloom.ErrNilDocument
		}

		kept := make([]subloom.Cue, 0, len(doc.Cues))
		for i := range doc.Cues {
			if err := ctx.Err(); err != nil {
				return err
			}

			c := doc.Cues[i]
			if c.Comment {
				kept = append(kept, c)
				continue
			}

			modified := stripCuePattern(&c, findSpans)
			deletedBareHyphen := normalizeAndPruneCueLines(&c, modified)
			if deletedBareHyphen && len(c.Lines) > 0 {
				if err := fixCueRunOnHyphens(&c); err != nil {
					return err
				}
			}
			if len(c.Lines) > 0 {
				kept = append(kept, c)
			}
		}

		doc.Cues = kept
		return nil
	})
}

func normalizeAndPruneCueLines(c *subloom.Cue, modified []bool) bool {
	deletedBareHyphen := false
	kept := make([]subloom.Line, 0, len(c.Lines))
	for i := range c.Lines {
		line := c.Lines[i]
		if line.IsDrawing() {
			kept = append(kept, line)
			continue
		}
		line.ReplaceRegexp(reMultiSpaceOrTab, " ")
		line.TransformText(strings.TrimSpace)
		trimmed := strings.TrimSpace(line.PlainText())
		if trimmed == "" {
			continue
		}
		if i < len(modified) && modified[i] && trimmed == "-" {
			deletedBareHyphen = true
			continue
		}
		kept = append(kept, line)
	}
	c.Lines = kept
	return deletedBareHyphen
}

type lineSpan struct {
	idx   int
	start int
	end   int
}

func stripCuePattern(c *subloom.Cue, findSpans spanFinder) []bool {
	if c == nil || findSpans == nil {
		return nil
	}

	modified := make([]bool, len(c.Lines))
	textLines := make([]int, 0, len(c.Lines))
	for i := range c.Lines {
		if c.Lines[i].IsDrawing() {
			continue
		}
		if stripLineSpans(&c.Lines[i], findSpans) {
			modified[i] = true
		}
		textLines = append(textLines, i)
	}
	if len(textLines) < 2 {
		return modified
	}

	// Join remaining text lines with newlines so spans crossing line
	// boundaries can be matched and trimmed back per line.
	joined, spans := joinTextLines(c, textLines)
	matches := findSpans(joined)
	if len(matches) == 0 {
		return modified
	}

	for _, sp := range spans {
		if next, changed := stripLineRange(joined, sp.start, sp.end, matches); changed {
			c.Lines[sp.idx].SetText(next)
			modified[sp.idx] = true
		}
	}
	return modified
}

func joinTextLines(c *subloom.Cue, textLines []int) (string, []lineSpan) {
	spans := make([]lineSpan, len(textLines))
	var b strings.Builder
	for i, idx := range textLines {
		if i > 0 {
			b.WriteByte('\n')
		}
		start := b.Len()
		b.WriteString(c.Lines[idx].PlainText())
		spans[i] = lineSpan{idx: idx, start: start, end: b.Len()}
	}
	return b.String(), spans
}

func stripLineSpans(l *subloom.Line, findSpans spanFinder) bool {
	if l == nil {
		return false
	}
	plain := l.PlainText()
	matches := findSpans(plain)
	if len(matches) == 0 {
		return false
	}

	var b strings.Builder
	b.Grow(len(plain))
	last := 0
	for _, m := range matches {
		b.WriteString(plain[last:m[0]])
		last = m[1]
	}
	b.WriteString(plain[last:])
	l.SetText(b.String())
	return true
}

func stripLineRange(joined string, lineStart, lineEnd int, matches [][]int) (string, bool) {
	var b strings.Builder
	pos := lineStart
	changed := false

	for _, m := range matches {
		if m[1] <= lineStart {
			continue
		}
		if m[0] >= lineEnd {
			break
		}
		if !changed {
			changed = true
			b.Grow(lineEnd - lineStart)
		}
		if m[0] > pos {
			b.WriteString(joined[pos:m[0]])
		}
		if m[1] >= lineEnd {
			pos = lineEnd
			break
		}
		pos = m[1]
	}

	if !changed {
		return "", false
	}
	if pos < lineEnd {
		b.WriteString(joined[pos:lineEnd])
	}
	return b.String(), true
}
