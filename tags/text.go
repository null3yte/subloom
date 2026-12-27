package tags

import (
	"strings"

	"github.com/null3yte/subloom"
)

// RenderLine serializes a subloom.Line into its string representation,
// preserving inline tags.
func RenderLine(line subloom.Line) string {
	segs := line.Segments()
	if len(segs) == 0 {
		return ""
	}
	if len(segs) == 1 && segs[0].Kind == subloom.SegmentText {
		return segs[0].Text
	}

	var b strings.Builder
	for i := range segs {
		seg := &segs[i]
		if seg.Kind == subloom.SegmentText {
			b.WriteString(seg.Text)
			continue
		}
		writeTagSegment(&b, seg)
	}
	return b.String()
}

func writeTagSegment(b *strings.Builder, seg *subloom.Segment) {
	if seg.RawTag != "" {
		b.WriteString(seg.RawTag)
		return
	}
	switch seg.TagKind {
	case subloom.TagOpen:
		if seg.TagName != "" {
			b.WriteByte('<')
			b.WriteString(seg.TagName)
			b.WriteByte('>')
		}
	case subloom.TagClose:
		if seg.TagName != "" {
			b.WriteString("</")
			b.WriteString(seg.TagName)
			b.WriteByte('>')
		}
	case subloom.TagOverride:
	}
}

// RenderCue joins RenderLine across all non-drawing lines of cue with "\n".
func RenderCue(cue subloom.Cue) string {
	var parts []string
	for i := range cue.Lines {
		if cue.Lines[i].IsDrawing() {
			continue
		}
		parts = append(parts, RenderLine(cue.Lines[i]))
	}
	return strings.Join(parts, "\n")
}

// ParseLine tokenizes text containing numbered placeholders (<prefixN>, </prefixN>)
// and bare simple HTML tags (<i>, </i>, <b>, </b>, <u>, </u>, <s>, </s>) into segments.
func ParseLine(text, prefix string) []subloom.Segment {
	if text == "" {
		return []subloom.Segment{{Kind: subloom.SegmentText, Text: ""}}
	}
	if strings.IndexByte(text, '<') < 0 {
		return []subloom.Segment{{Kind: subloom.SegmentText, Text: text}}
	}
	prefix = normalizePrefix(prefix)

	var segs []subloom.Segment
	textStart := 0
	for i := 0; i < len(text); {
		rel := strings.IndexByte(text[i:], '<')
		if rel < 0 {
			break
		}
		openIdx := i + rel
		closeRel := strings.IndexByte(text[openIdx+1:], '>')
		if closeRel < 0 {
			break
		}
		closeIdx := openIdx + 1 + closeRel
		rawTag := text[openIdx : closeIdx+1]

		seg, ok := parseSimplifiedTag(rawTag, prefix)
		if !ok {
			i = openIdx + 1
			continue
		}
		if openIdx > textStart {
			segs = append(segs, subloom.Segment{Kind: subloom.SegmentText, Text: text[textStart:openIdx]})
		}
		segs = append(segs, seg)
		i = closeIdx + 1
		textStart = i
	}

	if textStart < len(text) {
		segs = append(segs, subloom.Segment{Kind: subloom.SegmentText, Text: text[textStart:]})
	}
	if len(segs) == 0 {
		return []subloom.Segment{{Kind: subloom.SegmentText, Text: text}}
	}
	return segs
}

func parseSimplifiedTag(rawTag, prefix string) (subloom.Segment, bool) {
	if len(rawTag) < 3 || rawTag[0] != '<' || rawTag[len(rawTag)-1] != '>' {
		return subloom.Segment{}, false
	}
	inner := rawTag[1 : len(rawTag)-1]
	kind := subloom.TagOpen
	if strings.HasPrefix(inner, "/") {
		kind = subloom.TagClose
		inner = inner[1:]
	}

	if isPlaceholderID(inner, prefix) {
		return subloom.Segment{
			Kind:    subloom.SegmentTag,
			TagKind: kind,
			TagName: inner,
			RawTag:  rawTag,
		}, true
	}

	lower := strings.ToLower(inner)
	switch lower {
	case "i", "b", "u", "s":
		return subloom.Segment{
			Kind:    subloom.SegmentTag,
			TagKind: kind,
			TagName: lower,
			RawTag:  rawTag,
		}, true
	default:
		return subloom.Segment{}, false
	}
}

// Strip returns visible plain text from text with all numbered placeholders removed.
func Strip(text, prefix string) string {
	prefix = normalizePrefix(prefix)
	var b strings.Builder
	b.Grow(len(text))
	last := 0

	for i := 0; i < len(text); {
		rel := strings.IndexByte(text[i:], '<')
		if rel < 0 {
			break
		}
		i += rel
		_, next, ok := parsePlaceholderAt(text, prefix, i)
		if !ok {
			i++
			continue
		}
		b.WriteString(text[last:i])
		last = next
		i = next
	}
	b.WriteString(text[last:])
	return b.String()
}

func normalizePrefix(prefix string) string {
	if prefix == "" {
		return "t"
	}
	return prefix
}

func isPlaceholderID(id, prefix string) bool {
	if !strings.HasPrefix(id, prefix) {
		return false
	}
	digits := id[len(prefix):]
	if digits == "" {
		return false
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	return true
}
