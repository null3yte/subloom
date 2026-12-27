package tags

import (
	"slices"
	"strings"

	"github.com/null3yte/subloom"
)

type token struct {
	isPlaceholder bool
	isClose       bool
	keep          bool
	literalIdx    int
	id            string
	raw           string
	text          string
}

// Restore clones doc and replaces simplified tag placeholders with their original native segments.
func (t *Table) Restore(doc *subloom.Document, policy RestorePolicy) (*subloom.Document, error) {
	if doc == nil {
		return nil, ErrNilDocument
	}

	prefix := t.Prefix()
	out := doc.Clone()
	for i := range out.Cues {
		if out.Cues[i].Comment {
			continue
		}
		for j := range out.Cues[i].Lines {
			if out.Cues[i].Lines[j].IsDrawing() {
				continue
			}
			restored, err := t.restoreLineAt(out.Cues[i].Lines[j], i, out.Cues[i].Index, prefix, policy)
			if err != nil {
				return nil, err
			}
			out.Cues[i].Lines[j] = restored
		}
	}

	return out, nil
}

// RestoreLine parses text as a simplified line and restores placeholders for cueIndex
// back into their original native subloom.Segment representation.
func (t *Table) RestoreLine(cueIndex int, text string, policy RestorePolicy) (subloom.Line, error) {
	cuePos := cueIndex
	if pos, ok := t.cuePosForIndex(cueIndex); ok {
		cuePos = pos
	}
	prefix := t.Prefix()
	var line subloom.Line
	if strings.IndexByte(text, '<') >= 0 {
		line = subloom.NewSegmentedLine(ParseLine(text, prefix), false)
	} else {
		line = subloom.NewLine(text)
	}
	return t.restoreLineAt(line, cuePos, cueIndex, prefix, policy)
}

// RestoreCue splits text on newlines (normalizing CRLF) and restores every line
// for cueIndex back into native subloom.Line values.
func (t *Table) RestoreCue(cueIndex int, text string, policy RestorePolicy) ([]subloom.Line, error) {
	parts := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	lines := make([]subloom.Line, len(parts))
	for i, part := range parts {
		line, err := t.RestoreLine(cueIndex, part, policy)
		if err != nil {
			return nil, err
		}
		lines[i] = line
	}
	return lines, nil
}

func (t *Table) restoreLineAt(
	line subloom.Line,
	cuePos, cueIndex int,
	prefix string,
	policy RestorePolicy,
) (subloom.Line, error) {
	origSegs := line.Segments()
	if len(origSegs) == 1 && origSegs[0].Kind == subloom.SegmentText && strings.IndexByte(origSegs[0].Text, '<') < 0 {
		return line, nil
	}

	tokens := tokenizeSegments(origSegs, prefix)
	if err := resolveTokens(tokens, t, cuePos, cueIndex, policy); err != nil {
		return subloom.Line{}, err
	}

	segs := buildRestoredSegments(tokens, origSegs, t, cuePos)
	out := subloom.NewSegmentedLine(segs, line.IsDrawing())
	out.ApplyStyle(line.Style())
	return out, nil
}

func tokenizeSegments(segs []subloom.Segment, prefix string) []token {
	tokens := make([]token, 0, len(segs))
	for i := range segs {
		seg := segs[i]
		if seg.Kind == subloom.SegmentText {
			tokens = scanTextPlaceholders(seg.Text, prefix, tokens)
			continue
		}
		if tok, next, ok := parsePlaceholderAt(seg.RawTag, prefix, 0); ok && next == len(seg.RawTag) {
			tokens = append(tokens, tok)
			continue
		}
		tokens = append(tokens, token{literalIdx: i})
	}
	return tokens
}

func scanTextPlaceholders(text, prefix string, out []token) []token {
	last := 0
	for i := 0; i < len(text); {
		rel := strings.IndexByte(text[i:], '<')
		if rel < 0 {
			break
		}
		i += rel
		tok, next, ok := parsePlaceholderAt(text, prefix, i)
		if !ok {
			i++
			continue
		}
		if i > last {
			out = append(out, token{literalIdx: -1, text: text[last:i]})
		}
		out = append(out, tok)
		last = next
		i = next
	}
	if last < len(text) {
		out = append(out, token{literalIdx: -1, text: text[last:]})
	}
	return out
}

func parsePlaceholderAt(text, prefix string, start int) (token, int, bool) {
	if start >= len(text) || text[start] != '<' {
		return token{}, 0, false
	}

	pos := start + 1
	isClose := pos < len(text) && text[pos] == '/'
	if isClose {
		pos++
	}

	if !strings.HasPrefix(text[pos:], prefix) {
		return token{}, 0, false
	}
	pos += len(prefix)

	digitEnd := scanDigits(text, pos)
	if digitEnd == pos || digitEnd >= len(text) || text[digitEnd] != '>' {
		return token{}, 0, false
	}

	end := digitEnd + 1
	return token{
		isPlaceholder: true,
		isClose:       isClose,
		literalIdx:    -1,
		id:            text[pos-len(prefix) : digitEnd],
		raw:           text[start:end],
	}, end, true
}

func scanDigits(text string, pos int) int {
	for pos < len(text) && text[pos] >= '0' && text[pos] <= '9' {
		pos++
	}
	return pos
}

type openPlaceholder struct {
	idx int
	id  string
}

func resolveTokens(
	tokens []token,
	t *Table,
	cuePos, cueIndex int,
	policy RestorePolicy,
) error {
	var stack []openPlaceholder

	for i := range tokens {
		tok := tokens[i]
		if !tok.isPlaceholder {
			tokens[i].keep = true
			continue
		}

		var err error
		stack, err = resolvePlaceholder(tokens, stack, i, tok, t, cuePos, cueIndex, policy)
		if err != nil {
			return err
		}
	}

	if len(stack) > 0 && policy == RestoreStrict {
		return &RestoreError{
			CueIndex:    cueIndex,
			Placeholder: tokens[stack[0].idx].raw,
			Cause:       ErrUnclosedPlaceholder,
		}
	}

	return nil
}

func resolvePlaceholder(
	tokens []token,
	stack []openPlaceholder,
	idx int,
	tok token,
	t *Table,
	cuePos, cueIndex int,
	policy RestorePolicy,
) ([]openPlaceholder, error) {
	m, ok := t.lookup(cuePos, tok.id)
	if !ok || (!m.paired && tok.isClose) {
		if policy == RestoreStrict {
			return nil, &RestoreError{
				CueIndex:    cueIndex,
				Placeholder: tok.raw,
				Cause:       ErrUnknownPlaceholder,
			}
		}
		return stack, nil
	}

	if !m.paired {
		tokens[idx].keep = true
		return stack, nil
	}

	return matchPairedToken(tokens, stack, idx, tok, cueIndex, policy)
}

func matchPairedToken(
	tokens []token,
	stack []openPlaceholder,
	idx int,
	tok token,
	cueIndex int,
	policy RestorePolicy,
) ([]openPlaceholder, error) {
	if !tok.isClose {
		return append(stack, openPlaceholder{idx: idx, id: tok.id}), nil
	}

	for k := range slices.Backward(stack) {
		if stack[k].id != tok.id {
			continue
		}
		if k < len(stack)-1 && policy == RestoreStrict {
			return nil, &RestoreError{
				CueIndex:    cueIndex,
				Placeholder: tokens[stack[k+1].idx].raw,
				Cause:       ErrUnclosedPlaceholder,
			}
		}
		tokens[stack[k].idx].keep = true
		tokens[idx].keep = true
		return stack[:k], nil
	}

	if policy == RestoreStrict {
		return nil, &RestoreError{
			CueIndex:    cueIndex,
			Placeholder: tok.raw,
			Cause:       ErrUnclosedPlaceholder,
		}
	}
	return stack, nil
}

func buildRestoredSegments(
	tokens []token,
	origSegs []subloom.Segment,
	t *Table,
	cuePos int,
) []subloom.Segment {
	segs := make([]subloom.Segment, 0, len(tokens))
	for i := range tokens {
		tok := tokens[i]
		if !tok.keep {
			continue
		}
		if tok.literalIdx >= 0 {
			appendMergedSegment(&segs, origSegs[tok.literalIdx])
			continue
		}
		if !tok.isPlaceholder {
			appendMergedSegment(&segs, subloom.Segment{Kind: subloom.SegmentText, Text: tok.text})
			continue
		}

		m, _ := t.lookup(cuePos, tok.id)
		expanded := m.open
		if tok.isClose {
			expanded = m.close
		}
		for j := range expanded {
			appendMergedSegment(&segs, expanded[j])
		}
	}
	if len(segs) == 0 {
		return []subloom.Segment{{Kind: subloom.SegmentText, Text: ""}}
	}
	return segs
}

func appendMergedSegment(out *[]subloom.Segment, seg subloom.Segment) {
	if seg.Kind == subloom.SegmentText {
		if n := len(*out); n > 0 && (*out)[n-1].Kind == subloom.SegmentText {
			(*out)[n-1].Text += seg.Text
			return
		}
	}
	*out = append(*out, seg)
}
