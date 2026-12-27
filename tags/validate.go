package tags

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/null3yte/subloom"
)

// ValidateCue checks edited or translated text directly against a simplified
// source cue without requiring a Table. Returns *ValidationError wrapping
// ErrValidationFailed when any tag is missing, empty, unexpected, or unbalanced.
func ValidateCue(source subloom.Cue, edited, prefix string) error {
	prefix = normalizePrefix(prefix)
	snap := buildCueSnapshot(source, prefix)
	return validateSnapshot(snap, prefix, edited, nil, -1)
}

// ValidateCue checks edited or translated cue text against the simplified source
// snapshot recorded for cueIndex. Returns *ValidationError wrapping ErrValidationFailed
// with human-readable explanations for every missing, empty, unexpected, or unbalanced tag.
func (t *Table) ValidateCue(cueIndex int, edited string) error {
	if t == nil {
		return nil
	}
	pos, ok := t.cuePosForIndex(cueIndex)
	if !ok {
		return validateSnapshot(cueSnapshot{cueIndex: cueIndex}, t.Prefix(), edited, t, -1)
	}
	return t.ValidateCuePos(pos, edited)
}

// ValidateCuePos checks edited or translated cue text against the simplified source
// snapshot recorded at cue slice position cuePos.
func (t *Table) ValidateCuePos(cuePos int, edited string) error {
	if t == nil {
		return nil
	}
	snap, ok := t.snapshots[cuePos]
	if !ok {
		return nil
	}
	return validateSnapshot(snap, t.Prefix(), edited, t, cuePos)
}

// ValidateDocument validates every non-comment cue in edited against the simplified
// source snapshots recorded in t.
func (t *Table) ValidateDocument(edited *subloom.Document) error {
	if edited == nil {
		return ErrNilDocument
	}
	if t == nil {
		return nil
	}

	var all []ValidationIssue
	for i := range edited.Cues {
		if edited.Cues[i].Comment {
			continue
		}
		err := t.ValidateCuePos(i, RenderCue(edited.Cues[i]))
		if err == nil {
			continue
		}
		ve := &ValidationError{}
		ok := errors.As(err, &ve)
		if ok {
			all = append(all, ve.Issues...)
		}
	}
	if len(all) > 0 {
		return &ValidationError{Issues: all}
	}
	return nil
}

func validateSnapshot(snap cueSnapshot, prefix, edited string, t *Table, cuePos int) error {
	actualCounts := make(map[string]int, len(snap.spans))
	var issues []ValidationIssue

	for part := range strings.SplitSeq(strings.ReplaceAll(edited, "\r\n", "\n"), "\n") {
		tokens := tokenizeTextPlaceholders(part, prefix)
		lineIssues := validateLineTokens(snap, tokens, t, cuePos, actualCounts)
		issues = append(issues, lineIssues...)
	}

	issues = append(issues, checkMissingSpans(snap, actualCounts)...)
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

type openValToken struct {
	id     string
	raw    string
	tokIdx int
}

func validateLineTokens(
	snap cueSnapshot,
	tokens []token,
	t *Table,
	cuePos int,
	actualCounts map[string]int,
) []ValidationIssue {
	var issues []ValidationIssue
	var stack []openValToken

	for i, tok := range tokens {
		if !tok.isPlaceholder {
			continue
		}
		var stepIssues []ValidationIssue
		stack, stepIssues = checkValidationToken(snap, tokens, i, tok, t, cuePos, actualCounts, stack)
		issues = append(issues, stepIssues...)
	}

	for _, unclosed := range stack {
		issues = append(issues, ValidationIssue{
			CueIndex:  snap.cueIndex,
			Kind:      IssueUnbalancedTag,
			Tag:       unclosed.raw,
			SourceCue: snap.source,
			Message:   fmt.Sprintf("cue %d: unbalanced or unclosed tag %q (source cue: %q)", snap.cueIndex, unclosed.raw, snap.source),
		})
	}
	return issues
}

func checkValidationToken(
	snap cueSnapshot,
	tokens []token,
	tokIdx int,
	tok token,
	t *Table,
	cuePos int,
	actualCounts map[string]int,
	stack []openValToken,
) ([]openValToken, []ValidationIssue) {
	spans, inSnap := snap.spans[tok.id]
	var isPaired, valid bool
	if t != nil {
		var m mapping
		m, valid = t.lookup(cuePos, tok.id)
		isPaired = m.paired
	} else if inSnap && len(spans) > 0 {
		valid = true
		isPaired = spans[0].paired
	}
	if !inSnap || !valid || (!isPaired && tok.isClose) {
		return stack, []ValidationIssue{{
			CueIndex:  snap.cueIndex,
			Kind:      IssueUnexpectedTag,
			Tag:       tok.raw,
			SourceCue: snap.source,
			Message:   fmt.Sprintf("cue %d: unexpected tag %q does not exist in source cue %q", snap.cueIndex, tok.raw, snap.source),
		}}
	}

	if !isPaired {
		actualCounts[tok.id]++
		return stack, nil
	}
	if !tok.isClose {
		return append(stack, openValToken{id: tok.id, raw: tok.raw, tokIdx: tokIdx}), nil
	}
	return matchValidationClose(snap, tokens, tokIdx, tok, spans, actualCounts, stack)
}

func matchValidationClose(
	snap cueSnapshot,
	tokens []token,
	closeIdx int,
	tok token,
	spans []tagSpan,
	actualCounts map[string]int,
	stack []openValToken,
) ([]openValToken, []ValidationIssue) {
	matchIdx := -1
	for k, s := range slices.Backward(stack) {
		if s.id == tok.id {
			matchIdx = k
			break
		}
	}
	if matchIdx < 0 {
		return stack, []ValidationIssue{{
			CueIndex:  snap.cueIndex,
			Kind:      IssueUnbalancedTag,
			Tag:       tok.raw,
			SourceCue: snap.source,
			Message:   fmt.Sprintf("cue %d: unbalanced or unclosed tag %q (source cue: %q)", snap.cueIndex, tok.raw, snap.source),
		}}
	}

	var issues []ValidationIssue
	for _, unclosed := range stack[matchIdx+1:] {
		issues = append(issues, ValidationIssue{
			CueIndex:  snap.cueIndex,
			Kind:      IssueUnbalancedTag,
			Tag:       unclosed.raw,
			SourceCue: snap.source,
			Message:   fmt.Sprintf("cue %d: unbalanced or unclosed tag %q (source cue: %q)", snap.cueIndex, unclosed.raw, snap.source),
		})
	}

	openTok := stack[matchIdx]
	occIdx := actualCounts[tok.id]
	actualCounts[tok.id]++
	if iss := checkEmptySpan(snap, openTok.tokIdx, closeIdx, tok.id, tokens, spans, occIdx); iss != nil {
		issues = append(issues, *iss)
	}
	return stack[:matchIdx], issues
}

func checkEmptySpan(
	snap cueSnapshot,
	openIdx, closeIdx int,
	id string,
	tokens []token,
	spans []tagSpan,
	occIdx int,
) *ValidationIssue {
	srcSpan := pickSourceSpan(spans, occIdx)
	if !srcSpan.paired || strings.TrimSpace(srcSpan.innerText) == "" {
		return nil
	}
	_, actualInner := collectTokenSpan(tokens, openIdx, closeIdx)
	if strings.TrimSpace(actualInner) != "" {
		return nil
	}

	tagLabel := fmt.Sprintf("<%s>...</%s>", id, id)
	return &ValidationIssue{
		CueIndex:   snap.cueIndex,
		Kind:       IssueEmptyTag,
		Tag:        tagLabel,
		SourceCue:  snap.source,
		SourceSpan: srcSpan.rawSpan,
		SourceText: srcSpan.innerText,
		Message:    fmt.Sprintf("cue %d: tag %q is empty; in source cue %q, it contained %q", snap.cueIndex, tagLabel, snap.source, srcSpan.innerText),
	}
}

func checkMissingSpans(snap cueSnapshot, actualCounts map[string]int) []ValidationIssue {
	ids := make([]string, 0, len(snap.spans))
	for id := range snap.spans {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	var issues []ValidationIssue
	for _, id := range ids {
		spans := snap.spans[id]
		expected := len(spans)
		actual := actualCounts[id]
		if actual >= expected {
			continue
		}
		srcSpan := spans[0]
		tagLabel := "<" + id + ">"
		if srcSpan.paired {
			tagLabel = fmt.Sprintf("<%s>...</%s>", id, id)
		}
		issues = append(issues, buildMissingIssue(snap, tagLabel, srcSpan, actual, expected))
	}
	return issues
}

func buildMissingIssue(snap cueSnapshot, tagLabel string, srcSpan tagSpan, actual, expected int) ValidationIssue {
	var msg string
	switch {
	case actual == 0 && srcSpan.paired:
		msg = fmt.Sprintf("cue %d: missing tag %q; in source cue %q, it wrapped %q", snap.cueIndex, tagLabel, snap.source, srcSpan.rawSpan)
	case actual == 0:
		msg = fmt.Sprintf("cue %d: missing tag %q (source cue: %q)", snap.cueIndex, tagLabel, snap.source)
	default:
		msg = fmt.Sprintf("cue %d: tag %q appeared %d time(s), expected %d (source cue: %q)", snap.cueIndex, tagLabel, actual, expected, snap.source)
	}
	return ValidationIssue{
		CueIndex:   snap.cueIndex,
		Kind:       IssueMissingTag,
		Tag:        tagLabel,
		SourceCue:  snap.source,
		SourceSpan: srcSpan.rawSpan,
		SourceText: srcSpan.innerText,
		Message:    msg,
	}
}

func pickSourceSpan(spans []tagSpan, idx int) tagSpan {
	if len(spans) == 0 {
		return tagSpan{}
	}
	if idx < len(spans) {
		return spans[idx]
	}
	return spans[0]
}
