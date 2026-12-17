package vtt

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/style"
)

var reVTTColorClass = regexp.MustCompile(`(?i)\.color_[0-9a-f]{6}`)

const (
	utf8BOM           = "\xEF\xBB\xBF"
	timingSep         = "-->"
	blockStyle        = "STYLE"
	blockNote         = "NOTE"
	blockRegion       = "REGION"
	blockLegacyRegion = "Region"
)

// Codec implements subloom.Codec for WebVTT (.vtt) subtitles.
type Codec struct{}

// Format returns subloom.FormatVTT.
func (Codec) Format() subloom.Format {
	return subloom.FormatVTT
}

// Decode reads a WebVTT document from r.
func (Codec) Decode(r io.Reader) (*subloom.Document, error) {
	return Decode(r)
}

// Encode writes doc in WebVTT format to w.
func (Codec) Encode(w io.Writer, doc *subloom.Document) error {
	return Encode(w, doc)
}

// Decode parses a WebVTT stream into a subloom.Document.
func Decode(r io.Reader) (*subloom.Document, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: nil reader", ErrInvalidCue)
	}

	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read webvtt input: %w", err)
	}

	text := strings.TrimPrefix(string(raw), utf8BOM)
	header, rest := nextLine(text)
	if !isValidHeader(header) {
		return nil, ErrInvalidHeader
	}

	rest = skipHeaderMetadata(rest)

	doc := &subloom.Document{
		Format: subloom.FormatVTT,
	}

	var block []string
	for rest != "" {
		var line string
		line, rest = nextLine(rest)
		if isBlockSeparator(line, rest, block) {
			if err := flushBlock(doc, &block); err != nil {
				return nil, err
			}
			continue
		}
		block = append(block, line)
	}
	if err := flushBlock(doc, &block); err != nil {
		return nil, err
	}

	return doc, nil
}

func skipHeaderMetadata(rest string) string {
	for rest != "" {
		var line string
		line, rest = nextLine(rest)
		if strings.TrimSpace(line) == "" {
			break
		}
	}
	return rest
}

func flushBlock(doc *subloom.Document, block *[]string) error {
	if len(*block) == 0 {
		return nil
	}
	if err := processBlock(doc, *block); err != nil {
		return err
	}
	*block = (*block)[:0]
	return nil
}

// Encode serializes a subloom.Document into WebVTT format.
func Encode(w io.Writer, doc *subloom.Document) error {
	if doc == nil {
		return ErrNilDocument
	}
	if w == nil {
		return fmt.Errorf("%w: nil writer", ErrInvalidCue)
	}

	var b strings.Builder
	b.Grow(len(doc.Cues) * 64)
	b.WriteString("WEBVTT\n\n")

	writeHeaderBlocks(&b, doc.Header.RawBlocks)

	if colors := collectColors(doc.Cues); len(colors) > 0 {
		b.WriteString(blockStyle)
		b.WriteByte('\n')
		for _, c := range colors {
			b.WriteString(".color_")
			writeColorClassHex(&b, c)
			b.WriteString(" { color: ")
			b.WriteString(c.Hex())
			b.WriteString("; }\n")
		}
		b.WriteByte('\n')
	}

	wroteCue := false
	for i := range doc.Cues {
		cue := &doc.Cues[i]
		if cue.Comment {
			continue
		}
		if wroteCue {
			b.WriteByte('\n')
		}
		wroteCue = true
		writeCue(&b, cue)
	}

	_, err := io.WriteString(w, b.String())
	return err
}

func writeHeaderBlocks(b *strings.Builder, blocks []subloom.HeaderBlock) {
	for _, blk := range blocks {
		switch blk.Name {
		case blockStyle, blockNote, blockRegion:
			writeRawBlock(b, blk)
		case blockLegacyRegion:
			writeLegacyRegionBlock(b, blk)
		}
	}
}

func writeLegacyRegionBlock(b *strings.Builder, blk subloom.HeaderBlock) {
	for line := range strings.SplitSeq(blk.Content, "\n") {
		b.WriteString(blockLegacyRegion)
		b.WriteString(": ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
}

func isBlockSeparator(line, rest string, block []string) bool {
	if len(block) == 0 {
		return strings.TrimSpace(line) == ""
	}
	if isOpenStyleBlock(block) {
		return false
	}
	if line == "" {
		return true
	}
	if strings.TrimSpace(line) != "" {
		return false
	}
	if !isCueBlock(block) {
		return true
	}
	return looksLikeBlockStart(rest)
}

func isOpenStyleBlock(block []string) bool {
	if len(block) == 0 || !isBlockKind(strings.TrimSpace(block[0]), blockStyle) {
		return false
	}
	depth := 0
	for _, l := range block[1:] {
		for i := range len(l) {
			switch l[i] {
			case '{':
				depth++
			case '}':
				if depth > 0 {
					depth--
				}
			}
		}
	}
	return depth > 0
}

func isCueBlock(block []string) bool {
	return len(block) > 0 && (strings.Contains(block[0], timingSep) || (len(block) > 1 && strings.Contains(block[1], timingSep)))
}

func looksLikeBlockStart(rest string) bool {
	for i := 0; rest != ""; {
		var line string
		line, rest = nextLine(rest)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if i > 0 {
				return false
			}
			continue
		}
		if isBlockHeader(trimmed) || strings.Contains(trimmed, timingSep) {
			return true
		}
		i++
		if i >= 2 {
			return false
		}
	}
	return false
}

func isBlockHeader(trimmed string) bool {
	return isBlockKind(trimmed, blockStyle) ||
		isBlockKind(trimmed, blockRegion) ||
		isBlockKind(trimmed, blockNote) ||
		strings.HasPrefix(trimmed, blockLegacyRegion+":")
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

func processBlock(doc *subloom.Document, block []string) error {
	first := strings.TrimSpace(block[0])
	switch {
	case isBlockKind(first, blockStyle):
		doc.Header.RawBlocks = append(doc.Header.RawBlocks, subloom.HeaderBlock{
			Name:    blockStyle,
			Content: strings.Join(block[1:], "\n"),
		})
	case isBlockKind(first, blockRegion):
		doc.Header.RawBlocks = append(doc.Header.RawBlocks, subloom.HeaderBlock{
			Name:    blockRegion,
			Content: strings.Join(block[1:], "\n"),
		})
	case strings.HasPrefix(first, blockLegacyRegion+":"):
		doc.Header.RawBlocks = append(doc.Header.RawBlocks, subloom.HeaderBlock{
			Name:    blockLegacyRegion,
			Content: extractLegacyRegionContent(block),
		})
	case isBlockKind(first, blockNote):
		doc.Header.RawBlocks = append(doc.Header.RawBlocks, subloom.HeaderBlock{
			Name:    blockNote,
			Content: extractNoteContent(block),
		})
	default:
		cue, err := parseCue(block, len(doc.Cues)+1)
		if err != nil {
			return err
		}
		doc.Cues = append(doc.Cues, cue)
	}
	return nil
}

func extractLegacyRegionContent(block []string) string {
	lines := make([]string, 0, len(block))
	for _, raw := range block {
		trimmed := strings.TrimSpace(raw)
		trimmed = strings.TrimPrefix(trimmed, blockLegacyRegion+":")
		lines = append(lines, strings.TrimSpace(trimmed))
	}
	return strings.Join(lines, "\n")
}

func isValidHeader(line string) bool {
	return line == "WEBVTT" || strings.HasPrefix(line, "WEBVTT ") || strings.HasPrefix(line, "WEBVTT\t")
}

func isBlockKind(line, kind string) bool {
	return line == kind || (len(line) > len(kind) && strings.HasPrefix(line, kind) && (line[len(kind)] == ' ' || line[len(kind)] == '\t'))
}

func extractNoteContent(block []string) string {
	first := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(block[0]), blockNote))
	if len(block) == 1 {
		return first
	}
	rest := strings.Join(block[1:], "\n")
	if first == "" {
		return rest
	}
	return first + "\n" + rest
}

func parseCue(block []string, index int) (subloom.Cue, error) {
	timingIdx := -1
	for i, line := range block {
		if strings.Contains(line, timingSep) {
			timingIdx = i
			break
		}
	}
	if timingIdx < 0 || timingIdx > 1 {
		return subloom.Cue{}, ErrInvalidCue
	}

	timing, settings, err := parseTimingLine(block[timingIdx])
	if err != nil {
		return subloom.Cue{}, err
	}

	cue := subloom.Cue{
		Index:  index,
		Timing: timing,
		Meta: subloom.CueMeta{
			Settings: settings,
		},
	}
	if timingIdx == 1 {
		cue.Meta.ID = block[0]
	}

	if timingIdx+1 < len(block) {
		cue.Lines = make([]subloom.Line, 0, len(block)-timingIdx-1)
		for _, lineText := range block[timingIdx+1:] {
			cue.Lines = append(cue.Lines, subloom.NewSegmentedLine(ParseTags(lineText), false))
		}
	}

	return cue, nil
}

func parseTimingLine(line string) (subloom.Timing, string, error) {
	left, right, ok := strings.Cut(line, timingSep)
	if !ok {
		return subloom.Timing{}, "", ErrInvalidCue
	}

	start, err := parseTimestamp(strings.TrimSpace(left))
	if err != nil {
		return subloom.Timing{}, "", err
	}

	rest := strings.TrimSpace(right)
	endRaw := rest
	settings := ""
	if sep := strings.IndexAny(rest, " \t"); sep >= 0 {
		endRaw = rest[:sep]
		settings = strings.TrimSpace(rest[sep+1:])
	}

	end, err := parseTimestamp(endRaw)
	if err != nil {
		return subloom.Timing{}, "", err
	}

	return subloom.Timing{Start: start, End: end}, settings, nil
}

func parseTimestamp(raw string) (time.Duration, error) {
	hms, msStr, ok := strings.Cut(raw, ".")
	if !ok || len(msStr) != 3 || !isAllDigits(msStr) {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	hours, minutes, seconds, ok := parseHMS(hms)
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	ms := int(msStr[0]-'0')*100 + int(msStr[1]-'0')*10 + int(msStr[2]-'0')
	return time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second +
		time.Duration(ms)*time.Millisecond, nil
}

func parseHMS(hms string) (hours, minutes, seconds int, ok bool) {
	first, rest, hasColon := strings.Cut(hms, ":")
	if !hasColon {
		return 0, 0, 0, false
	}
	second, third, hasSecondColon := strings.Cut(rest, ":")
	if !hasSecondColon {
		minutes, ok1 := parseBoundedTwoDigits(first, 60)
		seconds, ok2 := parseBoundedTwoDigits(second, 60)
		return 0, minutes, seconds, ok1 && ok2
	}
	if strings.IndexByte(third, ':') >= 0 || len(first) < 2 || !isAllDigits(first) {
		return 0, 0, 0, false
	}
	hours, _ = strconv.Atoi(first)
	minutes, ok1 := parseBoundedTwoDigits(second, 60)
	seconds, ok2 := parseBoundedTwoDigits(third, 60)
	return hours, minutes, seconds, ok1 && ok2
}

func parseBoundedTwoDigits(s string, limit int) (int, bool) {
	if len(s) != 2 || !isAllDigits(s) {
		return 0, false
	}
	v := int(s[0]-'0')*10 + int(s[1]-'0')
	return v, v < limit
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func writeTimestamp(b *strings.Builder, d time.Duration) {
	d = max(0, d)
	totalMs := d.Milliseconds()
	ms := totalMs % 1000
	totalSec := totalMs / 1000
	sec := totalSec % 60
	totalMin := totalSec / 60
	minVal := totalMin % 60
	hours := totalMin / 60

	var buf [20]byte
	if hours < 10 {
		b.WriteByte('0')
	}
	b.Write(strconv.AppendInt(buf[:0], hours, 10))
	b.WriteByte(':')
	b.WriteByte(byte('0' + minVal/10))
	b.WriteByte(byte('0' + minVal%10))
	b.WriteByte(':')
	b.WriteByte(byte('0' + sec/10))
	b.WriteByte(byte('0' + sec%10))
	b.WriteByte('.')
	b.WriteByte(byte('0' + ms/100))
	b.WriteByte(byte('0' + (ms/10)%10))
	b.WriteByte(byte('0' + ms%10))
}

func writeRawBlock(b *strings.Builder, blk subloom.HeaderBlock) {
	b.WriteString(blk.Name)
	b.WriteByte('\n')
	content := strings.TrimRight(blk.Content, "\n")
	if content != "" {
		b.WriteString(content)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
}

func collectColors(cues []subloom.Cue) []style.Color {
	var colors []style.Color
	seen := make(map[style.Color]struct{})

	for i := range cues {
		if cues[i].Comment {
			continue
		}
		for j := range cues[i].Lines {
			st := cues[i].Lines[j].Style()
			if st.Color == nil {
				continue
			}
			c := *st.Color
			if _, ok := seen[c]; !ok {
				seen[c] = struct{}{}
				colors = append(colors, c)
			}
		}
	}

	return colors
}

const hexDigits = "0123456789ABCDEF"

func writeColorClassHex(b *strings.Builder, c style.Color) {
	var buf [6]byte
	buf[0] = hexDigits[c.R>>4]
	buf[1] = hexDigits[c.R&0x0F]
	buf[2] = hexDigits[c.G>>4]
	buf[3] = hexDigits[c.G&0x0F]
	buf[4] = hexDigits[c.B>>4]
	buf[5] = hexDigits[c.B&0x0F]
	b.Write(buf[:])
}

func writeCue(b *strings.Builder, cue *subloom.Cue) {
	if cue.Meta.ID != "" {
		b.WriteString(cue.Meta.ID)
		b.WriteByte('\n')
	}

	writeTimestamp(b, cue.Timing.Start)
	b.WriteString(" --> ")
	writeTimestamp(b, cue.Timing.End)
	if cue.Meta.Settings != "" {
		b.WriteByte(' ')
		b.WriteString(cue.Meta.Settings)
	}
	b.WriteByte('\n')

	for i := range cue.Lines {
		writeLine(b, &cue.Lines[i])
		b.WriteByte('\n')
	}
}

func writeLine(b *strings.Builder, line *subloom.Line) {
	st := line.Style()
	segs := line.Segments()
	if st.Color != nil {
		segs = stripColorClassTags(segs)
	}

	writeLineStyleOpen(b, st)
	writeLineSegments(b, segs)
	writeLineStyleClose(b, st)
}

func writeLineStyleOpen(b *strings.Builder, st style.Style) {
	if st.Color != nil {
		b.WriteString("<c.color_")
		writeColorClassHex(b, *st.Color)
		b.WriteByte('>')
	}
	if st.Bold {
		b.WriteString("<b>")
	}
	if st.Italic {
		b.WriteString("<i>")
	}
	if st.Underline {
		b.WriteString("<u>")
	}
}

func writeLineSegments(b *strings.Builder, segs []subloom.Segment) {
	for _, seg := range segs {
		if seg.Kind == subloom.SegmentTag {
			b.WriteString(seg.RawTag)
		} else {
			b.WriteString(seg.Text)
		}
	}
}

func writeLineStyleClose(b *strings.Builder, st style.Style) {
	if st.Underline {
		b.WriteString("</u>")
	}
	if st.Italic {
		b.WriteString("</i>")
	}
	if st.Bold {
		b.WriteString("</b>")
	}
	if st.Color != nil {
		b.WriteString("</c>")
	}
}

func stripColorClassTags(segs []subloom.Segment) []subloom.Segment {
	out := make([]subloom.Segment, 0, len(segs))
	var droppedClass []bool

	for _, seg := range segs {
		if seg.Kind != subloom.SegmentTag || seg.TagName != "c" {
			out = append(out, seg)
			continue
		}

		switch seg.TagKind {
		case subloom.TagOpen:
			kept, keep := cleanOpenClassTag(seg)
			droppedClass = append(droppedClass, !keep)
			if keep {
				out = append(out, kept)
			}
		case subloom.TagClose:
			if len(droppedClass) > 0 {
				dropped := droppedClass[len(droppedClass)-1]
				droppedClass = droppedClass[:len(droppedClass)-1]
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

func cleanOpenClassTag(seg subloom.Segment) (subloom.Segment, bool) {
	cleaned := reVTTColorClass.ReplaceAllString(seg.RawTag, "")
	if cleaned == seg.RawTag {
		return seg, true
	}
	if len(cleaned) >= 2 && strings.EqualFold(strings.TrimSpace(cleaned[1:len(cleaned)-1]), "c") {
		return subloom.Segment{}, false
	}

	seg.RawTag = cleaned
	return seg, true
}
