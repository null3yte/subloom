package subloom

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/null3yte/subloom/style"
)

// Line represents a single subtitle line composed of text/tag segments and style metadata.
type Line struct {
	segments []Segment
	style    style.Style
	drawing  bool
}

// NewLine constructs a Line containing a single plain-text segment.
func NewLine(text string) Line {
	return Line{
		segments: []Segment{{Kind: SegmentText, Text: text}},
	}
}

// NewSegmentedLine constructs a Line from a defensive copy of segments and a drawing flag.
func NewSegmentedLine(segments []Segment, drawing bool) Line {
	return Line{
		segments: slices.Clone(segments),
		drawing:  drawing,
	}
}

// PlainText returns the concatenated text of all SegmentText segments.
func (l *Line) PlainText() string {
	if l == nil {
		return ""
	}

	firstIdx := -1
	totalLen := 0
	count := 0
	for i := range l.segments {
		if l.segments[i].Kind == SegmentText {
			if firstIdx == -1 {
				firstIdx = i
			}
			totalLen += len(l.segments[i].Text)
			count++
		}
	}

	if count == 0 {
		return ""
	}
	if count == 1 {
		return l.segments[firstIdx].Text
	}

	var b strings.Builder
	b.Grow(totalLen)
	for i := firstIdx; i < len(l.segments); i++ {
		if l.segments[i].Kind == SegmentText {
			b.WriteString(l.segments[i].Text)
		}
	}

	return b.String()
}

func (l *Line) writePlainText(b *strings.Builder) {
	for i := range l.segments {
		if l.segments[i].Kind == SegmentText {
			b.WriteString(l.segments[i].Text)
		}
	}
}

// Segments returns a defensive copy of the line's segments.
func (l *Line) Segments() []Segment {
	if l == nil {
		return nil
	}

	return slices.Clone(l.segments)
}

// Style returns a cloned copy of the line's style.
func (l *Line) Style() style.Style {
	if l == nil {
		return style.Style{}
	}

	return l.style.Clone()
}

// IsDrawing reports whether the line contains vector drawing commands rather than text.
func (l *Line) IsDrawing() bool {
	if l == nil {
		return false
	}

	return l.drawing
}

// SetText replaces the line's text while preserving leading TagOverride segments and style.
// Mid-line inline tags are dropped.
func (l *Line) SetText(text string) {
	if l == nil {
		return
	}

	lead := l.leadingOverrideCount()
	if cap(l.segments) >= lead+1 {
		l.segments = append(l.segments[:lead], Segment{Kind: SegmentText, Text: text})
		clear(l.segments[lead+1 : cap(l.segments)])
		return
	}

	next := make([]Segment, 0, lead+1)
	next = append(next, l.segments[:lead]...)
	next = append(next, Segment{Kind: SegmentText, Text: text})
	l.segments = next
}

// TransformText applies fn to each SegmentText segment, preserving all SegmentTag segments.
func (l *Line) TransformText(fn func(string) string) {
	if l == nil || fn == nil {
		return
	}

	for i := range l.segments {
		if l.segments[i].Kind == SegmentText {
			l.segments[i].Text = fn(l.segments[i].Text)
		}
	}
}

// Prepend inserts prefix into the first SegmentText segment, or inserts a new
// SegmentText after any leading TagOverride segments if none exists.
func (l *Line) Prepend(prefix string) {
	if l == nil || prefix == "" {
		return
	}

	for i := range l.segments {
		if l.segments[i].Kind == SegmentText {
			l.segments[i].Text = prefix + l.segments[i].Text
			return
		}
	}

	idx := l.leadingOverrideCount()
	l.segments = slices.Insert(l.segments, idx, Segment{Kind: SegmentText, Text: prefix})
}

// Append appends suffix to the last SegmentText segment, or inserts a new
// SegmentText before any trailing TagClose segments if none exists.
func (l *Line) Append(suffix string) {
	if l == nil || suffix == "" {
		return
	}

	for i := len(l.segments) - 1; i >= 0; i-- {
		if l.segments[i].Kind == SegmentText {
			l.segments[i].Text += suffix
			return
		}
	}

	idx := len(l.segments)
	for idx > 0 && l.segments[idx-1].Kind == SegmentTag && l.segments[idx-1].TagKind == TagClose {
		idx--
	}

	l.segments = slices.Insert(l.segments, idx, Segment{Kind: SegmentText, Text: suffix})
}

// Wrap prepends prefix and appends suffix to the line.
func (l *Line) Wrap(prefix, suffix string) {
	if l == nil {
		return
	}

	l.Prepend(prefix)
	l.Append(suffix)
}

// Unwrap strips prefix and suffix when the trimmed plain text starts with prefix
// and ends with suffix.
func (l *Line) Unwrap(prefix, suffix string) {
	if l == nil {
		return
	}

	trimmed := strings.TrimSpace(l.PlainText())
	if len(trimmed) < len(prefix)+len(suffix) {
		return
	}
	if !strings.HasPrefix(trimmed, prefix) || !strings.HasSuffix(trimmed, suffix) {
		return
	}

	if l.unwrapSegments(prefix, suffix) {
		return
	}

	l.SetText(trimmed[len(prefix) : len(trimmed)-len(suffix)])
}

// Replace replaces occurrences of old with repl. If old matches within individual
// text segments, they are updated in place; otherwise, if old crosses a segment
// boundary, SetText is applied to the plain text.
func (l *Line) Replace(old, repl string) {
	if l == nil || old == "" {
		return
	}

	matched := false
	for i := range l.segments {
		if l.segments[i].Kind == SegmentText && strings.Contains(l.segments[i].Text, old) {
			l.segments[i].Text = strings.ReplaceAll(l.segments[i].Text, old, repl)
			matched = true
		}
	}
	if matched {
		return
	}

	plain := l.PlainText()
	if strings.Contains(plain, old) {
		l.SetText(strings.ReplaceAll(plain, old, repl))
	}
}

// ReplaceRegexp replaces matches of re with repl. If re matches within individual
// text segments, they are updated in place; otherwise, if re matches across a
// segment boundary, SetText is applied to the plain text.
func (l *Line) ReplaceRegexp(re *regexp.Regexp, repl string) {
	if l == nil || re == nil {
		return
	}

	matched := false
	for i := range l.segments {
		if l.segments[i].Kind == SegmentText && re.MatchString(l.segments[i].Text) {
			l.segments[i].Text = re.ReplaceAllString(l.segments[i].Text, repl)
			matched = true
		}
	}
	if matched {
		return
	}

	plain := l.PlainText()
	if re.MatchString(plain) {
		l.SetText(re.ReplaceAllString(plain, repl))
	}
}

// ApplyStyle merges s into the line's style.
func (l *Line) ApplyStyle(s style.Style) {
	if l == nil {
		return
	}

	l.style = l.style.Merge(s)
}

// StripTags replaces all segments with a single SegmentText containing PlainText.
func (l *Line) StripTags() {
	if l == nil {
		return
	}

	if len(l.segments) == 1 && l.segments[0].Kind == SegmentText {
		return
	}

	plain := l.PlainText()
	if cap(l.segments) >= 1 {
		l.segments[0] = Segment{Kind: SegmentText, Text: plain}
		clear(l.segments[1:cap(l.segments)])
		l.segments = l.segments[:1]
		return
	}

	l.segments = []Segment{{Kind: SegmentText, Text: plain}}
}

// Clone returns a deep copy of the Line.
func (l Line) Clone() Line {
	return Line{
		segments: slices.Clone(l.segments),
		style:    l.style.Clone(),
		drawing:  l.drawing,
	}
}

func (l *Line) leadingOverrideCount() int {
	count := 0
	for count < len(l.segments) {
		seg := l.segments[count]
		if seg.Kind != SegmentTag || seg.TagKind != TagOverride {
			break
		}
		count++
	}
	return count
}

func (l *Line) unwrapSegments(prefix, suffix string) bool {
	if !l.stripLeadingSpacesAndPrefix(prefix) {
		return false
	}
	return l.stripTrailingSpacesAndSuffix(suffix)
}

func (l *Line) stripLeadingSpacesAndPrefix(prefix string) bool {
	rem := prefix
	skippingSpace := true

	for i := range l.segments {
		if l.segments[i].Kind != SegmentText {
			continue
		}

		txt := l.segments[i].Text
		if skippingSpace {
			txt = strings.TrimLeftFunc(txt, unicode.IsSpace)
			if txt != "" {
				skippingSpace = false
			}
		}

		if rem == "" {
			l.segments[i].Text = txt
			return true
		}

		if len(txt) <= len(rem) {
			if !strings.HasPrefix(rem, txt) {
				return false
			}
			rem = rem[len(txt):]
			l.segments[i].Text = ""
			continue
		}

		if !strings.HasPrefix(txt, rem) {
			return false
		}
		l.segments[i].Text = txt[len(rem):]
		return true
	}

	return rem == ""
}

func (l *Line) stripTrailingSpacesAndSuffix(suffix string) bool {
	rem := suffix
	skippingSpace := true

	for i := len(l.segments) - 1; i >= 0; i-- {
		if l.segments[i].Kind != SegmentText {
			continue
		}

		txt := l.segments[i].Text
		if skippingSpace {
			txt = strings.TrimRightFunc(txt, unicode.IsSpace)
			if txt != "" {
				skippingSpace = false
			}
		}

		if rem == "" {
			l.segments[i].Text = txt
			return true
		}

		if len(txt) <= len(rem) {
			if !strings.HasSuffix(rem, txt) {
				return false
			}
			rem = rem[:len(rem)-len(txt)]
			l.segments[i].Text = ""
			continue
		}

		if !strings.HasSuffix(txt, rem) {
			return false
		}
		l.segments[i].Text = txt[:len(txt)-len(rem)]
		return true
	}

	return rem == ""
}
