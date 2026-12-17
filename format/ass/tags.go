package ass

import (
	"strings"

	"github.com/null3yte/subloom"
)

// ParseLine tokenizes an ASS/SSA dialogue line into text and override tag segments,
// marking the line as a drawing if vector drawing mode (\p1..\p9) remains active
// or all text segments on the line were emitted inside drawing mode.
func ParseLine(raw string) subloom.Line {
	line, _ := parseLineState(raw, false)
	return line
}

func parseLineState(raw string, initialDrawing bool) (subloom.Line, bool) {
	if raw == "" {
		return subloom.NewSegmentedLine([]subloom.Segment{{
			Kind: subloom.SegmentText,
			Text: "",
		}}, initialDrawing), initialDrawing
	}
	if strings.IndexByte(raw, '{') < 0 {
		return subloom.NewSegmentedLine([]subloom.Segment{{
			Kind: subloom.SegmentText,
			Text: raw,
		}}, initialDrawing), initialDrawing
	}

	var segs []subloom.Segment
	drawing := initialDrawing
	hasDrawingText := false
	hasNormalText := false
	recordText := func(text string) {
		segs = appendText(segs, text)
		if drawing {
			hasDrawingText = true
		} else {
			hasNormalText = true
		}
	}
	pos := 0

	for pos < len(raw) {
		openRel := strings.IndexByte(raw[pos:], '{')
		if openRel < 0 {
			recordText(raw[pos:])
			break
		}

		openIdx := pos + openRel
		if openIdx > pos {
			recordText(raw[pos:openIdx])
		}

		closeRel := strings.IndexByte(raw[openIdx+1:], '}')
		if closeRel < 0 {
			recordText(raw[openIdx:])
			break
		}

		closeIdx := openIdx + 1 + closeRel
		rawTag := raw[openIdx : closeIdx+1]
		inner := raw[openIdx+1 : closeIdx]

		drawing = updateDrawingState(inner, drawing)
		segs = append(segs, subloom.Segment{
			Kind:    subloom.SegmentTag,
			TagKind: subloom.TagOverride,
			TagName: extractTagName(inner),
			RawTag:  rawTag,
		})

		pos = closeIdx + 1
	}

	return subloom.NewSegmentedLine(segs, drawing || (hasDrawingText && !hasNormalText)), drawing
}

func appendText(segs []subloom.Segment, text string) []subloom.Segment {
	if n := len(segs); n > 0 && segs[n-1].Kind == subloom.SegmentText {
		segs[n-1].Text += text
		return segs
	}
	return append(segs, subloom.Segment{
		Kind: subloom.SegmentText,
		Text: text,
	})
}

func extractTagName(inner string) string {
	slashIdx := strings.IndexByte(inner, '\\')
	if slashIdx < 0 {
		return ""
	}

	start := slashIdx + 1
	end := start
	for end < len(inner) {
		ch := inner[end]
		if ch == '(' || ch == '&' || ch == '\\' || ch == ' ' || ch == '\t' {
			break
		}
		end++
	}

	return inner[start:end]
}

func updateDrawingState(inner string, current bool) bool {
	for i := 0; i+2 < len(inner); i++ {
		if inner[i] != '\\' || inner[i+1] != 'p' {
			continue
		}
		next := inner[i+2]
		if next == '0' {
			current = false
		} else if next >= '1' && next <= '9' {
			current = true
		}
	}
	return current
}
