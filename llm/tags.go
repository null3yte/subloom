package llm

import (
	"strings"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format/ass"
	"github.com/null3yte/subloom/format/srt"
	"github.com/null3yte/subloom/format/vtt"
)

// RenderLine serializes a subloom.Line into its string representation,
// preserving inline tags (placeholders in simplified mode or native tags in original mode).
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
		// Override tags without RawTag have no fallback text representation.
	}
}

// ParseEditedLine converts model-edited text back into a subloom.Line,
// preserving orig's line-level style and drawing flag.
func ParseEditedLine(text string, orig subloom.Line, format subloom.Format, mode TagMode) subloom.Line {
	var out subloom.Line
	if mode == TagModeSimplified {
		out = subloom.NewLine(text)
	} else {
		segs := tokenizeOriginalLine(text, format)
		out = subloom.NewSegmentedLine(segs, orig.IsDrawing())
	}
	out.ApplyStyle(orig.Style())
	return out
}

func tokenizeOriginalLine(text string, format subloom.Format) []subloom.Segment {
	switch format {
	case subloom.FormatSRT:
		return srt.TokenizeTags(text)
	case subloom.FormatVTT:
		return vtt.ParseTags(text)
	case subloom.FormatASS, subloom.FormatSSA:
		l := ass.ParseLine(text)
		return l.Segments()
	default:
		if strings.IndexByte(text, '{') >= 0 {
			l := ass.ParseLine(text)
			return l.Segments()
		}
		if strings.IndexByte(text, '<') >= 0 {
			return srt.TokenizeTags(text)
		}
		return []subloom.Segment{{Kind: subloom.SegmentText, Text: text}}
	}
}

// ExtractPlainText returns the visible text of a rendered line with inline tags removed.
func ExtractPlainText(text string, format subloom.Format, mode TagMode, tagPrefix string) string {
	if mode == TagModeSimplified {
		return stripPlaceholders(text, normalizePrefix(tagPrefix))
	}

	segs := tokenizeOriginalLine(text, format)
	var b strings.Builder
	for i := range segs {
		if segs[i].Kind == subloom.SegmentText {
			b.WriteString(segs[i].Text)
		}
	}
	return b.String()
}

// ExtractTags returns the ordered list of inline tags present in a rendered line.
func ExtractTags(text string, format subloom.Format, mode TagMode, tagPrefix string) []string {
	if mode == TagModeSimplified {
		return scanPlaceholders(text, normalizePrefix(tagPrefix))
	}

	segs := tokenizeOriginalLine(text, format)
	var out []string
	for i := range segs {
		if segs[i].Kind == subloom.SegmentTag {
			out = append(out, segs[i].RawTag)
		}
	}
	return out
}

func normalizePrefix(prefix string) string {
	if prefix == "" {
		return "t"
	}
	return prefix
}

func stripPlaceholders(text, prefix string) string {
	var b strings.Builder
	b.Grow(len(text))
	last := 0

	for i := 0; i < len(text); {
		rel := strings.IndexByte(text[i:], '<')
		if rel < 0 {
			break
		}
		i += rel
		_, next, ok := parsePlaceholderToken(text, prefix, i)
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

func scanPlaceholders(text, prefix string) []string {
	var out []string
	for i := 0; i < len(text); {
		rel := strings.IndexByte(text[i:], '<')
		if rel < 0 {
			break
		}
		i += rel
		tok, next, ok := parsePlaceholderToken(text, prefix, i)
		if !ok {
			i++
			continue
		}
		out = append(out, tok)
		i = next
	}
	return out
}

func parsePlaceholderToken(text, prefix string, start int) (string, int, bool) {
	if start >= len(text) || text[start] != '<' {
		return "", 0, false
	}
	pos := start + 1
	if pos < len(text) && text[pos] == '/' {
		pos++
	}
	if !strings.HasPrefix(text[pos:], prefix) {
		return "", 0, false
	}
	pos += len(prefix)

	digitEnd := scanASCII(text, pos)
	if digitEnd == pos || digitEnd >= len(text) || text[digitEnd] != '>' {
		return "", 0, false
	}

	end := digitEnd + 1
	return text[start:end], end, true
}

func scanASCII(text string, pos int) int {
	for pos < len(text) && text[pos] >= '0' && text[pos] <= '9' {
		pos++
	}
	return pos
}
