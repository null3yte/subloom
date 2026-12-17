package srt

import (
	"strings"

	"github.com/null3yte/subloom"
)

// TokenizeTags splits an SRT line into plain-text and inline HTML tag segments.
// Recognized SRT tags are <i>, <b>, <u>, <s>, <font ...>, and their closing counterparts.
func TokenizeTags(raw string) []subloom.Segment {
	if raw == "" {
		return nil
	}

	var segs []subloom.Segment
	textStart := 0
	pos := 0

	for pos < len(raw) {
		rel := strings.IndexByte(raw[pos:], '<')
		if rel < 0 {
			break
		}
		openIdx := pos + rel
		closeRel := strings.IndexByte(raw[openIdx+1:], '>')
		if closeRel < 0 {
			break
		}
		closeIdx := openIdx + 1 + closeRel

		seg, ok := parseSRTTag(raw[openIdx : closeIdx+1])
		if !ok {
			pos = openIdx + 1
			continue
		}

		if openIdx > textStart {
			segs = append(segs, subloom.Segment{
				Kind: subloom.SegmentText,
				Text: raw[textStart:openIdx],
			})
		}
		segs = append(segs, seg)
		pos = closeIdx + 1
		textStart = pos
	}

	if textStart < len(raw) {
		segs = append(segs, subloom.Segment{
			Kind: subloom.SegmentText,
			Text: raw[textStart:],
		})
	}

	return segs
}

// SerializeSegments renders segments back into an SRT-formatted line string.
func SerializeSegments(segs []subloom.Segment) string {
	if len(segs) == 0 {
		return ""
	}
	if len(segs) == 1 && segs[0].Kind == subloom.SegmentText {
		return segs[0].Text
	}

	var b strings.Builder
	writeSerializedSegments(&b, segs)
	return b.String()
}

func writeSerializedSegments(b *strings.Builder, segs []subloom.Segment) {
	for i := range segs {
		seg := &segs[i]
		if seg.Kind == subloom.SegmentText {
			b.WriteString(seg.Text)
			continue
		}
		if seg.RawTag != "" {
			b.WriteString(seg.RawTag)
			continue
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
			// Override tags without RawTag have no SRT representation.
		}
	}
}

func parseSRTTag(rawTag string) (subloom.Segment, bool) {
	inner := rawTag[1 : len(rawTag)-1]
	kind := subloom.TagOpen
	if strings.HasPrefix(inner, "/") {
		kind = subloom.TagClose
		inner = inner[1:]
	}

	nameEnd := 0
	for nameEnd < len(inner) && isASCIILetter(inner[nameEnd]) {
		nameEnd++
	}
	if nameEnd == 0 {
		return subloom.Segment{}, false
	}

	name := strings.ToLower(inner[:nameEnd])
	rest := inner[nameEnd:]

	if !isSupportedSRTTag(name, kind, rest) {
		return subloom.Segment{}, false
	}

	return subloom.Segment{
		Kind:    subloom.SegmentTag,
		TagKind: kind,
		TagName: name,
		RawTag:  rawTag,
	}, true
}

func isSupportedSRTTag(name string, kind subloom.TagKind, rest string) bool {
	switch name {
	case "i", "b", "u", "s":
		return strings.TrimSpace(rest) == ""
	case "font":
		if kind == subloom.TagClose {
			return strings.TrimSpace(rest) == ""
		}
		return rest == "" || rest[0] == ' ' || rest[0] == '\t'
	default:
		return false
	}
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
