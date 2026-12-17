package srt

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/null3yte/subloom"
)

var reFontColorAttr = regexp.MustCompile(`(?i)\s+color\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)

// Codec implements subloom.Codec for SubRip (.srt) subtitles.
type Codec struct{}

// Format returns subloom.FormatSRT.
func (Codec) Format() subloom.Format {
	return subloom.FormatSRT
}

// Decode parses SRT subtitles from r into a subloom.Document.
func (Codec) Decode(r io.Reader) (*subloom.Document, error) {
	return Decode(r)
}

// Encode writes doc as SRT subtitles to w.
func (Codec) Encode(w io.Writer, doc *subloom.Document) error {
	return Encode(w, doc)
}

// Decode parses SRT subtitles from r into a subloom.Document.
func Decode(r io.Reader) (*subloom.Document, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: nil reader", ErrInvalidCue)
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	content := strings.TrimPrefix(string(data), "\uFEFF")

	doc := &subloom.Document{Format: subloom.FormatSRT}
	var block []string

	for content != "" {
		var line string
		line, content = nextLine(content)
		if strings.TrimSpace(line) == "" {
			if len(block) > 0 {
				cue, parseErr := parseCueBlock(block)
				if parseErr != nil {
					return nil, parseErr
				}
				doc.Cues = append(doc.Cues, cue)
				block = block[:0]
			}
			continue
		}
		block = append(block, line)
	}

	if len(block) > 0 {
		cue, parseErr := parseCueBlock(block)
		if parseErr != nil {
			return nil, parseErr
		}
		doc.Cues = append(doc.Cues, cue)
	}

	return doc, nil
}

func nextLine(s string) (line, rest string) {
	idx := strings.IndexAny(s, "\r\n")
	if idx < 0 {
		return s, ""
	}
	line = s[:idx]
	if s[idx] == '\r' && idx+1 < len(s) && s[idx+1] == '\n' {
		return line, s[idx+2:]
	}
	return line, s[idx+1:]
}

// Encode writes doc as SRT subtitles to w, skipping cues marked as Comment.
func Encode(w io.Writer, doc *subloom.Document) error {
	if doc == nil {
		return ErrNilDocument
	}
	if w == nil {
		return fmt.Errorf("%w: nil writer", ErrInvalidCue)
	}

	var b strings.Builder
	b.Grow(len(doc.Cues) * 64)
	var numBuf [20]byte
	seq := 0

	for i := range doc.Cues {
		cue := &doc.Cues[i]
		if cue.Comment {
			continue
		}

		seq++
		if seq > 1 {
			b.WriteByte('\n')
		}

		idx := cue.Index
		if idx <= 0 {
			idx = seq
		}

		b.Write(strconv.AppendInt(numBuf[:0], int64(idx), 10))
		b.WriteByte('\n')
		writeTimestamp(&b, cue.Timing.Start)
		b.WriteString(" --> ")
		writeTimestamp(&b, cue.Timing.End)
		b.WriteByte('\n')
		for j := range cue.Lines {
			writeStyledLine(&b, &cue.Lines[j])
			b.WriteByte('\n')
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

func parseCueBlock(lines []string) (subloom.Cue, error) {
	var cue subloom.Cue
	pos := 0

	if !strings.Contains(lines[0], "-->") {
		idx, err := strconv.Atoi(strings.TrimSpace(lines[0]))
		if err != nil {
			return subloom.Cue{}, fmt.Errorf("%w: %q", ErrInvalidCue, lines[0])
		}
		cue.Index = idx
		pos = 1
	}

	if pos >= len(lines) {
		return subloom.Cue{}, fmt.Errorf("%w: missing timing line", ErrInvalidCue)
	}

	timing, settings, err := parseTimingLine(lines[pos])
	if err != nil {
		return subloom.Cue{}, err
	}
	cue.Timing = timing
	cue.Meta.Settings = settings
	pos++

	if pos < len(lines) {
		cue.Lines = make([]subloom.Line, 0, len(lines)-pos)
		for _, text := range lines[pos:] {
			cue.Lines = append(cue.Lines, subloom.NewSegmentedLine(TokenizeTags(text), false))
		}
	}

	return cue, nil
}

func parseTimingLine(line string) (subloom.Timing, string, error) {
	left, right, ok := strings.Cut(line, "-->")
	if !ok {
		return subloom.Timing{}, "", fmt.Errorf("%w: %q", ErrInvalidCue, line)
	}

	start, err := parseTimestamp(strings.TrimSpace(left))
	if err != nil {
		return subloom.Timing{}, "", err
	}

	var endRaw string
	var settings strings.Builder
	fieldIdx := 0
	for field := range strings.FieldsSeq(right) {
		if fieldIdx == 0 {
			endRaw = field
		} else {
			if fieldIdx > 1 {
				settings.WriteByte(' ')
			}
			settings.WriteString(field)
		}
		fieldIdx++
	}
	if fieldIdx == 0 {
		return subloom.Timing{}, "", fmt.Errorf("%w: missing end timestamp", ErrInvalidTimestamp)
	}

	end, err := parseTimestamp(endRaw)
	if err != nil {
		return subloom.Timing{}, "", err
	}

	return subloom.Timing{Start: start, End: end}, settings.String(), nil
}

func parseTimestamp(raw string) (time.Duration, error) {
	hStr, rest, ok := strings.Cut(raw, ":")
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}
	mStr, sMsStr, ok := strings.Cut(rest, ":")
	if !ok || strings.IndexByte(sMsStr, ':') >= 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	hours, err := parseDigits(hStr, 1, false, 0)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}
	mins, err := parseDigits(mStr, 2, true, 59)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	sepIdx := strings.IndexAny(sMsStr, ",.")
	if sepIdx < 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	secs, err := parseDigits(sMsStr[:sepIdx], 2, true, 59)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}
	ms, err := parseDigits(sMsStr[sepIdx+1:], 3, true, 999)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	return time.Duration(hours)*time.Hour +
		time.Duration(mins)*time.Minute +
		time.Duration(secs)*time.Second +
		time.Duration(ms)*time.Millisecond, nil
}

func parseDigits(raw string, minLen int, exactLen bool, maxVal int) (int, error) {
	if len(raw) < minLen || (exactLen && len(raw) != minLen) {
		return 0, ErrInvalidTimestamp
	}

	val := 0
	for i := range len(raw) {
		c := raw[i]
		if c < '0' || c > '9' {
			return 0, ErrInvalidTimestamp
		}
		val = val*10 + int(c-'0')
	}

	if exactLen {
		if val > maxVal {
			return 0, ErrInvalidTimestamp
		}
		return val, nil
	}

	if len(raw) > 9 {
		return strconv.Atoi(raw)
	}
	return val, nil
}

func writeTimestamp(b *strings.Builder, d time.Duration) {
	if d < 0 {
		d = 0
	}

	totalMillis := d.Milliseconds()
	hours := totalMillis / 3_600_000
	totalMillis %= 3_600_000
	mins := totalMillis / 60_000
	totalMillis %= 60_000
	secs := totalMillis / 1_000
	millis := totalMillis % 1_000

	var buf [20]byte
	if hours < 10 {
		b.WriteByte('0')
	}
	b.Write(strconv.AppendInt(buf[:0], hours, 10))
	b.WriteByte(':')
	b.WriteByte(byte('0' + mins/10))
	b.WriteByte(byte('0' + mins%10))
	b.WriteByte(':')
	b.WriteByte(byte('0' + secs/10))
	b.WriteByte(byte('0' + secs%10))
	b.WriteByte(',')
	b.WriteByte(byte('0' + millis/100))
	b.WriteByte(byte('0' + (millis/10)%10))
	b.WriteByte(byte('0' + millis%10))
}

func writeStyledLine(b *strings.Builder, l *subloom.Line) {
	segs := l.Segments()
	s := l.Style()
	if s.IsZero() {
		writeSerializedSegments(b, segs)
		return
	}
	if s.Color != nil {
		segs = stripColorFontTags(segs)
	}

	tags := [...]struct {
		enabled bool
		tag     string
	}{
		{s.Bold, "b"},
		{s.Italic, "i"},
		{s.Underline, "u"},
		{s.Strike, "s"},
	}

	if s.Color != nil {
		b.WriteString(`<font color="`)
		b.WriteString(s.Color.Hex())
		b.WriteString(`">`)
	}
	for _, entry := range tags {
		if entry.enabled {
			b.WriteByte('<')
			b.WriteString(entry.tag)
			b.WriteByte('>')
		}
	}

	writeSerializedSegments(b, segs)

	for i := len(tags) - 1; i >= 0; i-- {
		if tags[i].enabled {
			b.WriteString("</")
			b.WriteString(tags[i].tag)
			b.WriteByte('>')
		}
	}
	if s.Color != nil {
		b.WriteString("</font>")
	}
}

func stripColorFontTags(segs []subloom.Segment) []subloom.Segment {
	out := make([]subloom.Segment, 0, len(segs))
	var droppedFont []bool

	for _, seg := range segs {
		if seg.Kind != subloom.SegmentTag || seg.TagName != "font" {
			out = append(out, seg)
			continue
		}

		switch seg.TagKind {
		case subloom.TagOpen:
			kept, keep := cleanOpenFontTag(seg)
			droppedFont = append(droppedFont, !keep)
			if keep {
				out = append(out, kept)
			}
		case subloom.TagClose:
			if len(droppedFont) > 0 {
				dropped := droppedFont[len(droppedFont)-1]
				droppedFont = droppedFont[:len(droppedFont)-1]
				if dropped {
					continue
				}
			}
			out = append(out, seg)
		case subloom.TagOverride:
			out = append(out, seg)
		}
	}

	return out
}

func cleanOpenFontTag(seg subloom.Segment) (subloom.Segment, bool) {
	cleaned := reFontColorAttr.ReplaceAllString(seg.RawTag, "")
	if cleaned == seg.RawTag {
		return seg, true
	}
	if len(cleaned) >= 2 && strings.EqualFold(strings.TrimSpace(cleaned[1:len(cleaned)-1]), "font") {
		return subloom.Segment{}, false
	}

	seg.RawTag = cleaned
	return seg, true
}
