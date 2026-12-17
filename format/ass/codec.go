package ass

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

var reASSPrimaryColor = regexp.MustCompile(`\\1?c(?:&H[0-9A-Fa-f]+&?|\b)`)

const (
	utf8BOM            = "\xEF\xBB\xBF"
	defaultEventsOrder = "Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text"
	defaultASSStyleFmt = "Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding"
	defaultASSStyleVal = "Style: Default,Arial,48,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,10,10,10,1"
	defaultSSAStyleFmt = "Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, TertiaryColour, BackColour, Bold, Italic, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, AlphaLevel, Encoding"
	defaultSSAStyleVal = "Style: Default,Arial,48,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,1,2,2,2,10,10,10,0,1"
)

var defaultColumns = []string{
	"layer", "start", "end", "style", "name",
	"marginl", "marginr", "marginv", "effect", "text",
}

// Codec implements subloom.Codec for ASS and SSA subtitle documents.
type Codec struct {
	format subloom.Format
}

// NewCodec returns a Codec configured for Advanced SubStation Alpha (ASS).
func NewCodec() Codec {
	return Codec{format: subloom.FormatASS}
}

// NewSSACodec returns a Codec configured for SubStation Alpha (SSA).
func NewSSACodec() Codec {
	return Codec{format: subloom.FormatSSA}
}

// Format returns the subtitle format handled by this codec.
func (c Codec) Format() subloom.Format {
	return c.format
}

// Decode parses an ASS or SSA subtitle stream into a subloom.Document.
func (c Codec) Decode(r io.Reader) (*subloom.Document, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: nil reader", ErrInvalidEvent)
	}

	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}

	content := strings.TrimPrefix(string(raw), utf8BOM)

	dec := decoder{
		doc: &subloom.Document{
			Format: c.format,
		},
	}

	for content != "" {
		var line string
		line, content = nextLine(content)
		if err := dec.processLine(line); err != nil {
			return nil, err
		}
	}
	dec.flushRawBlock()

	return dec.doc, nil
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

// Encode writes a subloom.Document in ASS or SSA format to w.
func (c Codec) Encode(w io.Writer, doc *subloom.Document) error {
	if doc == nil {
		return ErrNilDocument
	}
	if w == nil {
		return fmt.Errorf("%w: nil writer", ErrInvalidEvent)
	}

	var b strings.Builder
	b.Grow(len(doc.Cues)*64 + 512)
	c.writeScriptInfo(&b, doc.Header.ScriptInfo)
	b.WriteByte('\n')
	c.writeStyles(&b, doc.Header.Styles)
	b.WriteByte('\n')
	writeRawBlocks(&b, doc.Header.RawBlocks)
	writeEvents(&b, doc.Cues)

	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

// Decode parses an ASS subtitle stream using the default ASS codec.
func Decode(r io.Reader) (*subloom.Document, error) {
	return NewCodec().Decode(r)
}

// Encode writes a subloom.Document in ASS format using the default ASS codec.
func Encode(w io.Writer, doc *subloom.Document) error {
	return NewCodec().Encode(w, doc)
}

type decoder struct {
	doc      *subloom.Document
	section  string
	rawLines []string
	columns  []string
}

func (d *decoder) processLine(line string) error {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) >= 2 && trimmed[0] == '[' && trimmed[len(trimmed)-1] == ']' {
		d.switchSection(trimmed[1 : len(trimmed)-1])
		return nil
	}

	switch d.section {
	case "":
		return checkUnsectionedLine(trimmed)
	case "script info":
		d.parseScriptInfoLine(trimmed)
	case "styles":
		if trimmed != "" {
			d.doc.Header.Styles = append(d.doc.Header.Styles, trimmed)
		}
	case "events":
		return d.parseEventsLine(trimmed)
	case "raw":
		d.rawLines = append(d.rawLines, strings.TrimRight(line, "\r"))
	}

	return nil
}

func checkUnsectionedLine(trimmed string) error {
	if trimmed == "" || strings.HasPrefix(trimmed, ";") {
		return nil
	}
	return fmt.Errorf("%w: content outside section: %q", ErrInvalidEvent, trimmed)
}

func (d *decoder) switchSection(name string) {
	d.flushRawBlock()

	switch strings.ToLower(name) {
	case "script info":
		d.section = "script info"
	case "v4+ styles", "v4 styles":
		d.section = "styles"
	case "events":
		d.section = "events"
	default:
		d.section = "raw"
		d.doc.Header.RawBlocks = append(d.doc.Header.RawBlocks, subloom.HeaderBlock{Name: name})
		d.rawLines = nil
	}
}

func (d *decoder) flushRawBlock() {
	if d.section != "raw" || len(d.doc.Header.RawBlocks) == 0 {
		return
	}
	idx := len(d.doc.Header.RawBlocks) - 1
	joined := strings.Join(d.rawLines, "\n")
	d.doc.Header.RawBlocks[idx].Content = strings.TrimRight(joined, "\n")
	d.rawLines = nil
}

func (d *decoder) parseScriptInfoLine(trimmed string) {
	if trimmed == "" {
		return
	}
	if strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "!") {
		d.doc.Header.ScriptInfo = append(d.doc.Header.ScriptInfo, subloom.KeyValue{Value: trimmed})
		return
	}
	k, v, ok := strings.Cut(trimmed, ":")
	if !ok {
		d.doc.Header.ScriptInfo = append(d.doc.Header.ScriptInfo, subloom.KeyValue{Value: trimmed})
		return
	}
	d.doc.Header.ScriptInfo = append(d.doc.Header.ScriptInfo, subloom.KeyValue{
		Key:   strings.TrimSpace(k),
		Value: strings.TrimSpace(v),
	})
}

func (d *decoder) parseEventsLine(trimmed string) error {
	if trimmed == "" || strings.HasPrefix(trimmed, ";") {
		return nil
	}

	if payload, ok := cutPrefixFold(trimmed, "format:"); ok {
		d.columns = parseFormatColumns(payload)
		return nil
	}

	isComment := false
	payload, ok := cutPrefixFold(trimmed, "dialogue:")
	if !ok {
		payload, ok = cutPrefixFold(trimmed, "comment:")
		if !ok {
			return nil
		}
		isComment = true
	}

	cols := d.columns
	if len(cols) == 0 {
		cols = defaultColumns
	}

	cue, err := parseEvent(payload, isComment, cols, len(d.doc.Cues)+1)
	if err != nil {
		return err
	}
	d.doc.Cues = append(d.doc.Cues, cue)
	return nil
}

func parseFormatColumns(payload string) []string {
	parts := strings.Split(payload, ",")
	cols := make([]string, len(parts))
	for i, part := range parts {
		cols[i] = strings.ToLower(strings.TrimSpace(part))
	}
	return cols
}

func parseEvent(payload string, isComment bool, cols []string, index int) (subloom.Cue, error) {
	cue := subloom.Cue{
		Index:   index,
		Comment: isComment,
	}

	rest := strings.TrimLeft(payload, " \t")
	for i, col := range cols {
		var field string
		if i < len(cols)-1 {
			var ok bool
			field, rest, ok = strings.Cut(rest, ",")
			if !ok {
				return subloom.Cue{}, fmt.Errorf("%w: expected %d fields, got %d", ErrInvalidEvent, len(cols), i+1)
			}
		} else {
			field = rest
		}
		if err := applyEventField(&cue, col, field); err != nil {
			return subloom.Cue{}, err
		}
	}

	return cue, nil
}

func applyEventField(cue *subloom.Cue, col, raw string) error {
	switch col {
	case "layer", "marked", "marginl", "marginr", "marginv":
		return applyIntEventField(cue, col, raw)
	case "start", "end":
		return applyTimingEventField(cue, col, raw)
	case "style":
		cue.Meta.Style = strings.TrimSpace(raw)
	case "name", "actor":
		cue.Meta.Name = strings.TrimSpace(raw)
	case "effect":
		cue.Meta.Effect = strings.TrimSpace(raw)
	case "text":
		if !strings.Contains(raw, `\N`) {
			cue.Lines = []subloom.Line{ParseLine(raw)}
			return nil
		}
		cue.Lines = make([]subloom.Line, 0, strings.Count(raw, `\N`)+1)
		rest := raw
		drawing := false
		for {
			part, next, ok := strings.Cut(rest, `\N`)
			var line subloom.Line
			line, drawing = parseLineState(part, drawing)
			cue.Lines = append(cue.Lines, line)
			if !ok {
				break
			}
			rest = next
		}
	}
	return nil
}

func applyIntEventField(cue *subloom.Cue, col, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if col == "marked" {
		if rest, ok := cutPrefixFold(trimmed, "marked="); ok {
			trimmed = strings.TrimSpace(rest)
		}
	}
	v, err := parseIntField(trimmed)
	if err != nil {
		return fmt.Errorf("%w: %s %q", ErrInvalidEvent, col, raw)
	}

	switch col {
	case "layer", "marked":
		cue.Meta.Layer = v
	case "marginl":
		cue.Meta.MarginL = v
	case "marginr":
		cue.Meta.MarginR = v
	case "marginv":
		cue.Meta.MarginV = v
	}
	return nil
}

func applyTimingEventField(cue *subloom.Cue, col, raw string) error {
	d, err := parseTimestamp(raw)
	if err != nil {
		return err
	}
	if col == "start" {
		cue.Timing.Start = d
	} else {
		cue.Timing.End = d
	}
	return nil
}

func parseIntField(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	return strconv.Atoi(trimmed)
}

func parseTimestamp(raw string) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	hStr, rest, ok := strings.Cut(trimmed, ":")
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}
	mStr, sCsStr, ok := strings.Cut(rest, ":")
	if !ok || strings.IndexByte(sCsStr, ':') >= 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	h, err := strconv.Atoi(hStr)
	if err != nil || h < 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	m, err := parseBoundedTwoDigits(mStr, 59)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	secStr, csStr, ok := strings.Cut(sCsStr, ".")
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	s, err := parseBoundedTwoDigits(secStr, 59)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	cs, err := parseBoundedTwoDigits(csStr, 99)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}

	return time.Duration(h)*time.Hour +
		time.Duration(m)*time.Minute +
		time.Duration(s)*time.Second +
		time.Duration(cs)*10*time.Millisecond, nil
}

func parseBoundedTwoDigits(raw string, maxVal int) (int, error) {
	if len(raw) != 2 || raw[0] < '0' || raw[0] > '9' || raw[1] < '0' || raw[1] > '9' {
		return 0, ErrInvalidTimestamp
	}
	v := int(raw[0]-'0')*10 + int(raw[1]-'0')
	if v > maxVal {
		return 0, ErrInvalidTimestamp
	}
	return v, nil
}

func writeTimestamp(b *strings.Builder, d time.Duration) {
	if d < 0 {
		d = 0
	}
	totalCentis := int64(d+5*time.Millisecond) / int64(10*time.Millisecond)
	cs := totalCentis % 100
	seconds := totalCentis / 100
	s := seconds % 60
	m := (seconds / 60) % 60
	h := seconds / 3600

	var buf [20]byte
	b.Write(strconv.AppendInt(buf[:0], h, 10))
	b.WriteByte(':')
	b.WriteByte(byte('0' + m/10))
	b.WriteByte(byte('0' + m%10))
	b.WriteByte(':')
	b.WriteByte(byte('0' + s/10))
	b.WriteByte(byte('0' + s%10))
	b.WriteByte('.')
	b.WriteByte(byte('0' + cs/10))
	b.WriteByte(byte('0' + cs%10))
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return "", false
	}
	return s[len(prefix):], true
}

func (c Codec) writeScriptInfo(b *strings.Builder, info []subloom.KeyValue) {
	b.WriteString("[Script Info]\n")
	if len(info) == 0 {
		if c.format == subloom.FormatSSA {
			b.WriteString("ScriptType: v4.00\n")
		} else {
			b.WriteString("ScriptType: v4.00+\n")
		}
		b.WriteString("PlayResX: 1920\n")
		b.WriteString("PlayResY: 1080\n")
		return
	}

	for _, kv := range info {
		if kv.Key == "" {
			b.WriteString(kv.Value)
			b.WriteByte('\n')
			continue
		}
		b.WriteString(kv.Key)
		b.WriteString(": ")
		b.WriteString(kv.Value)
		b.WriteByte('\n')
	}
}

func (c Codec) writeStyles(b *strings.Builder, styles []string) {
	if c.format == subloom.FormatSSA {
		b.WriteString("[V4 Styles]\n")
	} else {
		b.WriteString("[V4+ Styles]\n")
	}

	if len(styles) == 0 {
		if c.format == subloom.FormatSSA {
			b.WriteString(defaultSSAStyleFmt + "\n")
			b.WriteString(defaultSSAStyleVal + "\n")
		} else {
			b.WriteString(defaultASSStyleFmt + "\n")
			b.WriteString(defaultASSStyleVal + "\n")
		}
		return
	}

	for _, line := range styles {
		b.WriteString(line)
		b.WriteByte('\n')
	}
}

func writeRawBlocks(b *strings.Builder, blocks []subloom.HeaderBlock) {
	for _, block := range blocks {
		b.WriteByte('[')
		b.WriteString(block.Name)
		b.WriteString("]\n")
		if block.Content != "" {
			b.WriteString(block.Content)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
}

func writeEvents(b *strings.Builder, cues []subloom.Cue) {
	b.WriteString("[Events]\n")
	b.WriteString(defaultEventsOrder)
	b.WriteByte('\n')

	var numBuf [20]byte
	for i := range cues {
		cue := &cues[i]
		if cue.Comment {
			b.WriteString("Comment: ")
		} else {
			b.WriteString("Dialogue: ")
		}

		styleName := cue.Meta.Style
		if styleName == "" {
			styleName = "Default"
		}

		b.Write(strconv.AppendInt(numBuf[:0], int64(cue.Meta.Layer), 10))
		b.WriteByte(',')
		writeTimestamp(b, cue.Timing.Start)
		b.WriteByte(',')
		writeTimestamp(b, cue.Timing.End)
		b.WriteByte(',')
		b.WriteString(styleName)
		b.WriteByte(',')
		b.WriteString(cue.Meta.Name)
		b.WriteByte(',')
		b.Write(strconv.AppendInt(numBuf[:0], int64(cue.Meta.MarginL), 10))
		b.WriteByte(',')
		b.Write(strconv.AppendInt(numBuf[:0], int64(cue.Meta.MarginR), 10))
		b.WriteByte(',')
		b.Write(strconv.AppendInt(numBuf[:0], int64(cue.Meta.MarginV), 10))
		b.WriteByte(',')
		b.WriteString(cue.Meta.Effect)
		b.WriteByte(',')

		for j := range cue.Lines {
			if j > 0 {
				b.WriteString(`\N`)
			}
			writeLine(b, &cue.Lines[j])
		}
		b.WriteByte('\n')
	}
}

func writeLine(b *strings.Builder, line *subloom.Line) {
	s := line.Style()
	writeStyleTag(b, s)

	for _, seg := range line.Segments() {
		if seg.Kind == subloom.SegmentText {
			b.WriteString(seg.Text)
			continue
		}
		if seg.Kind == subloom.SegmentTag && seg.TagKind == subloom.TagOverride {
			raw := seg.RawTag
			if s.Color != nil {
				raw = reASSPrimaryColor.ReplaceAllString(raw, "")
				if raw == "{}" {
					continue
				}
			}
			b.WriteString(raw)
		}
	}
}

func writeStyleTag(b *strings.Builder, s style.Style) {
	if s.IsZero() {
		return
	}

	b.WriteByte('{')
	if s.Color != nil {
		b.WriteString(`\c`)
		b.WriteString(s.Color.ASSBGR())
	}
	if s.Bold {
		b.WriteString(`\b1`)
	}
	if s.Italic {
		b.WriteString(`\i1`)
	}
	if s.Underline {
		b.WriteString(`\u1`)
	}
	if s.Strike {
		b.WriteString(`\s1`)
	}
	b.WriteByte('}')
}
