package preset

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/null3yte/subloom"
)

// DefaultMaxLineLength is the default maximum rune count per line used when
// wrapping long subtitle lines.
const DefaultMaxLineLength = 43

var (
	reInlineDialogSep = regexp.MustCompile(`\s+-\s*`)
	sentenceEndings   = []string{".", "!", "?", "؟", "…", "—", "]"}
)

// RemoveDoubleGreaterThan returns a Rule that normalizes leading ">>" speaker
// markers within each cue. When two or more lines in a cue start with ">>",
// they are converted to "- "; when only one line starts with ">>", the marker
// is removed.
func RemoveDoubleGreaterThan() subloom.Rule {
	return subloom.OnCues().Do(normalizeDoubleGreaterThan)
}

func normalizeDoubleGreaterThan(c *subloom.Cue) error {
	if c == nil {
		return nil
	}

	var count int
	for i := range c.Lines {
		if c.Lines[i].IsDrawing() {
			continue
		}
		if strings.HasPrefix(strings.TrimLeft(c.Lines[i].PlainText(), " \t"), ">>") {
			count++
		}
	}
	if count == 0 {
		return nil
	}

	repl := ""
	if count >= 2 {
		repl = "- "
	}

	for i := range c.Lines {
		if c.Lines[i].IsDrawing() {
			continue
		}
		text := c.Lines[i].PlainText()
		trimmed := strings.TrimLeft(text, " \t")
		if !strings.HasPrefix(trimmed, ">>") {
			continue
		}
		after := strings.TrimLeft(strings.TrimPrefix(trimmed, ">>"), " \t")
		c.Lines[i].SetText(repl + after)
	}
	return nil
}

// SplitInlineDialogue returns a Rule that splits inline dialogue markers
// (" - ") onto separate lines within a cue.
func SplitInlineDialogue() subloom.Rule {
	return subloom.OnCues().Do(splitCueDialogue)
}

func splitCueDialogue(c *subloom.Cue) error {
	if c == nil {
		return nil
	}

	var nextLines []subloom.Line
	changed := false
	for i := range c.Lines {
		line := &c.Lines[i]
		text, locs := dialogueSplitLocs(line)
		if len(locs) == 0 {
			if changed {
				nextLines = append(nextLines, *line)
			}
			continue
		}

		if !changed {
			changed = true
			nextLines = make([]subloom.Line, 0, len(c.Lines)+len(locs))
			nextLines = append(nextLines, c.Lines[:i]...)
		}
		nextLines = appendSplitDialogue(nextLines, line, text, locs)
	}

	if changed {
		c.Lines = nextLines
	}
	return nil
}

func dialogueSplitLocs(line *subloom.Line) (string, [][]int) {
	if line.IsDrawing() {
		return "", nil
	}
	text := line.PlainText()
	if !strings.Contains(text, "-") {
		return text, nil
	}
	return text, filterDialogueSplits(text, reInlineDialogSep.FindAllStringIndex(text, -1))
}

func appendSplitDialogue(dst []subloom.Line, line *subloom.Line, text string, locs [][]int) []subloom.Line {
	pos := 0
	for _, loc := range locs {
		part := strings.TrimRight(text[pos:loc[0]], " \t")
		if pos > 0 {
			part = "- " + strings.TrimLeft(part, " \t")
		}
		dst = append(dst, cloneLineWithText(line, part))
		pos = loc[1]
	}
	last := "- " + strings.TrimLeft(text[pos:], " \t")
	return append(dst, cloneLineWithText(line, last))
}

func filterDialogueSplits(text string, locs [][]int) [][]int {
	if len(locs) == 0 {
		return nil
	}
	var kept [][]int
	for _, loc := range locs {
		if loc[1] >= len(text) {
			continue
		}
		nextRune, _ := utf8.DecodeRuneInString(text[loc[1]:])
		if nextRune == '-' {
			continue
		}
		// Keep negative numbers (e.g. "-5") intact when there is no space after '-'.
		if text[loc[1]-1] == '-' && unicode.IsDigit(nextRune) {
			continue
		}
		kept = append(kept, loc)
	}
	return kept
}

// FixRunOnHyphens returns a Rule that removes superfluous leading hyphens from
// single line cues and from two line run-on sentences where only one line
// carries a hyphen and the first line has no sentence ending punctuation.
func FixRunOnHyphens() subloom.Rule {
	return subloom.OnCues().Do(fixCueRunOnHyphens)
}

func fixCueRunOnHyphens(c *subloom.Cue) error {
	if c == nil {
		return nil
	}

	count, i0, i1 := 0, -1, -1
	for i := range c.Lines {
		if c.Lines[i].IsDrawing() {
			continue
		}
		switch count {
		case 0:
			i0 = i
		case 1:
			i1 = i
		default:
			return nil
		}
		count++
	}

	switch count {
	case 1:
		trimmed := strings.TrimSpace(c.Lines[i0].PlainText())
		if strings.HasPrefix(trimmed, "-") {
			c.Lines[i0].SetText(stripLeadingHyphen(trimmed))
		}
	case 2:
		fixTwoLineRunOnHyphens(c, i0, i1)
	}
	return nil
}

func fixTwoLineRunOnHyphens(c *subloom.Cue, i0, i1 int) {
	t0 := strings.TrimSpace(c.Lines[i0].PlainText())
	t1 := strings.TrimSpace(c.Lines[i1].PlainText())
	if t0 == "" || t1 == "" || endsWithSentence(t0) {
		return
	}

	has0 := strings.HasPrefix(t0, "-")
	has1 := strings.HasPrefix(t1, "-")
	if has0 == has1 {
		return
	}

	if has0 {
		c.Lines[i0].SetText(stripLeadingHyphen(t0))
	} else {
		c.Lines[i1].SetText(stripLeadingHyphen(t1))
	}
}

func stripLeadingHyphen(s string) string {
	return strings.TrimLeft(strings.TrimPrefix(s, "-"), " \t")
}

func endsWithSentence(s string) bool {
	trimmed := strings.TrimRight(s, "\"'”’»)")
	return endsWithAny(trimmed, sentenceEndings)
}

func endsWithAny(s string, suffixes []string) bool {
	for _, suf := range suffixes {
		if strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

// WrapLongLines returns a Rule that splits single line cues longer than
// maxLength runes into two balanced lines.
func WrapLongLines(maxLength int) subloom.Rule {
	if maxLength <= 0 {
		return subloom.RuleFunc(func(context.Context, *subloom.Document) error {
			return fmt.Errorf("%w: %d", ErrInvalidMaxLineLength, maxLength)
		})
	}

	return subloom.OnCues().Do(func(c *subloom.Cue) error {
		return wrapCueLongLine(c, maxLength)
	})
}

func wrapCueLongLine(c *subloom.Cue, maxLength int) error {
	if c == nil {
		return nil
	}

	idx := singleTextLineIndex(c.Lines)
	if idx < 0 {
		return nil
	}

	line := &c.Lines[idx]
	text := line.PlainText()
	if len(text) <= maxLength || utf8.RuneCountInString(text) <= maxLength {
		return nil
	}
	runes := []rune(text)
	splitAt := findWrapBreak(runes, maxLength)
	if splitAt < 0 {
		return nil
	}

	l1 := strings.TrimSpace(string(runes[:splitAt]))
	l2 := strings.TrimSpace(string(runes[splitAt+1:]))
	if l1 == "" || l2 == "" {
		return nil
	}

	next := make([]subloom.Line, 0, len(c.Lines)+1)
	next = append(next, c.Lines[:idx]...)
	next = append(next, cloneLineWithText(line, l1), cloneLineWithText(line, l2))
	next = append(next, c.Lines[idx+1:]...)
	c.Lines = next
	return nil
}

func singleTextLineIndex(lines []subloom.Line) int {
	idx := -1
	for i := range lines {
		if lines[i].IsDrawing() {
			continue
		}
		if idx >= 0 {
			return -1
		}
		idx = i
	}
	return idx
}

func findWrapBreak(runes []rune, maxLength int) int {
	if len(runes) <= maxLength {
		return -1
	}

	var breakPoints []int
	for i, ch := range runes {
		if ch == ' ' || ch == '\t' {
			breakPoints = append(breakPoints, i)
		}
	}
	if len(breakPoints) == 0 {
		return -1
	}

	if float64(breakPoints[0]) > float64(maxLength)*0.60 {
		return breakPoints[0]
	}
	if bp := bestBalancedBreak(runes, breakPoints, maxLength, 2); bp >= 0 {
		return bp
	}
	return bestBalancedBreak(runes, breakPoints, maxLength, 1)
}

func bestBalancedBreak(runes []rune, breakPoints []int, maxLength, minSecondWords int) int {
	idealLen := float64(len(runes)) / 2
	bestBreak := -1
	bestScore := math.Inf(1)

	for _, bp := range breakPoints {
		if bp > maxLength {
			continue
		}
		secondWords := countRuneWords(runes[bp+1:])
		if secondWords < minSecondWords {
			continue
		}

		firstLen := bp
		secondLen := len(runes) - bp - 1
		lengthDiff := math.Abs(float64(firstLen - secondLen))
		distFromIdeal := math.Abs(float64(firstLen) - idealLen)
		score := lengthDiff*2 + distFromIdeal

		if secondWords <= 4 {
			score += 15
		}
		if firstLen > secondLen+5 {
			score += 5
		}

		if score < bestScore {
			bestScore = score
			bestBreak = bp
		}
	}

	return bestBreak
}

func countRuneWords(runes []rune) int {
	words := 0
	inWord := false
	for _, r := range runes {
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			inWord = true
			words++
		}
	}
	return words
}

func cloneLineWithText(orig *subloom.Line, text string) subloom.Line {
	out := subloom.NewLine(text)
	out.ApplyStyle(orig.Style())
	return out
}
