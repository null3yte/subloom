package vtt

import (
	"strings"

	"github.com/null3yte/subloom"
)

// ParseTags tokenizes WebVTT inline cue text into plain-text and tag segments.
func ParseTags(raw string) []subloom.Segment {
	if raw == "" {
		return nil
	}
	if strings.IndexByte(raw, '<') < 0 {
		return []subloom.Segment{{
			Kind: subloom.SegmentText,
			Text: raw,
		}}
	}

	var segs []subloom.Segment
	var textBuf strings.Builder

	flushText := func() {
		if textBuf.Len() == 0 {
			return
		}
		segs = append(segs, subloom.Segment{
			Kind: subloom.SegmentText,
			Text: textBuf.String(),
		})
		textBuf.Reset()
	}

	i := 0
	for i < len(raw) {
		lt := strings.IndexByte(raw[i:], '<')
		if lt < 0 {
			textBuf.WriteString(raw[i:])
			break
		}

		textBuf.WriteString(raw[i : i+lt])
		tagStart := i + lt
		gtRel := strings.IndexByte(raw[tagStart+1:], '>')
		if gtRel < 0 {
			textBuf.WriteString(raw[tagStart:])
			break
		}

		tagEnd := tagStart + 1 + gtRel
		kind, name, ok := parseTagInner(raw[tagStart+1 : tagEnd])
		if !ok {
			textBuf.WriteByte('<')
			i = tagStart + 1
			continue
		}

		flushText()
		segs = append(segs, subloom.Segment{
			Kind:    subloom.SegmentTag,
			TagKind: kind,
			TagName: name,
			RawTag:  raw[tagStart : tagEnd+1],
		})
		i = tagEnd + 1
	}

	flushText()
	return segs
}

func parseTagInner(inner string) (subloom.TagKind, string, bool) {
	if inner == "" {
		return 0, "", false
	}

	if inner[0] == '/' {
		name := strings.ToLower(strings.TrimSpace(inner[1:]))
		if !isValidTagName(name) {
			return 0, "", false
		}
		return subloom.TagClose, name, true
	}

	end := strings.IndexAny(inner, ". \t")
	rawName := inner
	if end >= 0 {
		rawName = inner[:end]
	}

	name := strings.ToLower(rawName)
	if !isValidTagName(name) {
		return 0, "", false
	}

	return subloom.TagOpen, name, true
}

func isValidTagName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		if name[i] < 'a' || name[i] > 'z' {
			return false
		}
	}
	return true
}
