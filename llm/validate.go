package llm

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/null3yte/subloom"
)

// ValidationOptions controls which constraints ValidateOperations enforces.
type ValidationOptions struct {
	TagMode                TagMode
	Format                 subloom.Format
	EnforceSubtractive     bool
	EnforceTagPreservation bool
	DisallowDelete         bool
	TagPrefix              string
}

type lineKey struct {
	cueID      int
	lineNumber int
}

// ValidateOperations checks ops against chunk and active enforcement rules.
// If any issues are found, it returns a *ValidationError with human-like feedback.
func ValidateOperations(chunk Chunk, ops []LineOperation, opts ValidationOptions) error {
	cuesByID, linesByKey := indexChunk(chunk)
	seen := make(map[lineKey]struct{}, len(ops))
	var issues []ValidationIssue

	for _, op := range ops {
		key := lineKey{cueID: op.CueID, lineNumber: op.LineNumber}
		if _, dup := seen[key]; dup {
			msg := fmt.Sprintf("Cue %d, line %d received multiple operations. Emit at most one operation (either \"delete\" or \"edit\") per line.", op.CueID, op.LineNumber)
			if opts.DisallowDelete {
				msg = fmt.Sprintf("Cue %d, line %d received multiple operations. Emit at most one \"edit\" operation per line.", op.CueID, op.LineNumber)
			}
			issues = append(issues, ValidationIssue{
				CueID:      op.CueID,
				LineNumber: op.LineNumber,
				Kind:       IssueDuplicateOp,
				Message:    msg,
			})
			continue
		}
		seen[key] = struct{}{}

		cue, ok := cuesByID[op.CueID]
		if !ok {
			issues = append(issues, ValidationIssue{
				CueID:      op.CueID,
				LineNumber: op.LineNumber,
				Kind:       IssueUnknownCue,
				Message:    fmt.Sprintf("Cue %d does not exist in this chunk. Only reference cue values present in the input chunk.", op.CueID),
			})
			continue
		}

		origText, ok := linesByKey[key]
		if !ok {
			issues = append(issues, ValidationIssue{
				CueID:      op.CueID,
				LineNumber: op.LineNumber,
				Kind:       IssueUnknownLine,
				Message:    fmt.Sprintf("Cue %d does not have line %d (it has %d editable line(s)). Check the line number and try again.", op.CueID, op.LineNumber, len(cue.Lines)),
			})
			continue
		}

		issues = append(issues, validateSingleOp(op, origText, opts)...)
	}

	if len(issues) > 0 {
		return &ValidationError{
			ChunkIndex: chunk.Index,
			Issues:     issues,
			Cause:      ErrValidationFailed,
		}
	}
	return nil
}

func indexChunk(chunk Chunk) (map[int]ChunkCue, map[lineKey]string) {
	cuesByID := make(map[int]ChunkCue, len(chunk.Cues))
	linesByKey := make(map[lineKey]string)
	for _, cue := range chunk.Cues {
		cuesByID[cue.ID] = cue
		for _, line := range cue.Lines {
			linesByKey[lineKey{cueID: cue.ID, lineNumber: line.LineNumber}] = line.Text
		}
	}
	return cuesByID, linesByKey
}

func validateSingleOp(op LineOperation, origText string, opts ValidationOptions) []ValidationIssue {
	switch op.Op {
	case OpDeleteLine:
		if opts.DisallowDelete {
			return []ValidationIssue{{
				CueID:      op.CueID,
				LineNumber: op.LineNumber,
				Kind:       IssueDeleteNotAllowed,
				Message:    fmt.Sprintf("Cue %d, line %d attempted to delete a line, but line deletion is disabled. Only \"edit\" operations are allowed.", op.CueID, op.LineNumber),
			}}
		}
		return nil
	case OpEditLine:
		return validateEditOp(op, origText, opts)
	default:
		msg := fmt.Sprintf("Cue %d, line %d used unsupported op %q. Only \"delete\" and \"edit\" are allowed.", op.CueID, op.LineNumber, op.Op)
		if opts.DisallowDelete {
			msg = fmt.Sprintf("Cue %d, line %d used unsupported op %q. Only \"edit\" is allowed.", op.CueID, op.LineNumber, op.Op)
		}
		return []ValidationIssue{{
			CueID:      op.CueID,
			LineNumber: op.LineNumber,
			Kind:       IssueInvalidOp,
			Message:    msg,
		}}
	}
}

func validateEditOp(op LineOperation, origText string, opts ValidationOptions) []ValidationIssue {
	if strings.TrimSpace(op.Text) == "" {
		msg := fmt.Sprintf("Cue %d, line %d used \"edit\" with empty text. If you want to remove the entire line, put it in \"delete\" instead.", op.CueID, op.LineNumber)
		if opts.DisallowDelete {
			msg = fmt.Sprintf("Cue %d, line %d used \"edit\" with empty text. Line deletion is disabled; provide non-empty replacement text or omit the line to leave it unchanged.", op.CueID, op.LineNumber)
		}
		return []ValidationIssue{{
			CueID:      op.CueID,
			LineNumber: op.LineNumber,
			Kind:       IssueEmptyEdit,
			Original:   origText,
			Edited:     op.Text,
			Message:    msg,
		}}
	}

	var issues []ValidationIssue
	if opts.EnforceTagPreservation {
		if issue := checkTagsPreserved(op.CueID, op.LineNumber, origText, op.Text, opts); issue != nil {
			issues = append(issues, *issue)
		}
	}
	if opts.EnforceSubtractive {
		if issue := checkSubtractive(op.CueID, op.LineNumber, origText, op.Text, opts); issue != nil {
			issues = append(issues, *issue)
		}
	}
	return issues
}

func checkTagsPreserved(cueID, lineNum int, origText, editedText string, opts ValidationOptions) *ValidationIssue {
	origTags := ExtractTags(origText, opts.Format, opts.TagMode, opts.TagPrefix)
	editedTags := ExtractTags(editedText, opts.Format, opts.TagMode, opts.TagPrefix)

	missing, extra := diffTagMultisets(origTags, editedTags)
	unbalanced := opts.TagMode == TagModeSimplified && !arePlaceholdersBalanced(origTags, editedTags)

	if len(missing) == 0 && len(extra) == 0 && !unbalanced {
		return nil
	}

	var details []string
	if len(missing) > 0 {
		details = append(details, "missing tags: "+strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		details = append(details, "unexpected/unknown tags: "+strings.Join(extra, ", "))
	}
	if unbalanced {
		details = append(details, "unbalanced or improperly nested tag placeholders")
	}

	return &ValidationIssue{
		CueID:      cueID,
		LineNumber: lineNum,
		Kind:       IssueTagsChanged,
		Original:   origText,
		Edited:     editedText,
		Message: fmt.Sprintf(
			"Cue %d, line %d did not preserve all inline tags (%s). Original: %q. Your edit: %q. Keep every original tag intact around the remaining text.",
			cueID, lineNum, strings.Join(details, "; "), origText, editedText,
		),
	}
}

func diffTagMultisets(origTags, editedTags []string) (missing, extra []string) {
	origCounts := make(map[string]int, len(origTags))
	for _, t := range origTags {
		origCounts[t]++
	}
	editedCounts := make(map[string]int, len(editedTags))
	for _, t := range editedTags {
		editedCounts[t]++
	}

	for _, t := range origTags {
		if editedCounts[t] > 0 {
			editedCounts[t]--
			continue
		}
		missing = append(missing, t)
	}
	for _, t := range editedTags {
		if origCounts[t] > 0 {
			origCounts[t]--
			continue
		}
		extra = append(extra, t)
	}
	return missing, extra
}

func arePlaceholdersBalanced(origTags, editedTags []string) bool {
	pairedIDs := make(map[string]struct{})
	for _, tok := range origTags {
		if strings.HasPrefix(tok, "</") && len(tok) > 3 {
			pairedIDs[tok[2:len(tok)-1]] = struct{}{}
		}
	}

	var stack []string
	for _, tok := range editedTags {
		if strings.HasPrefix(tok, "</") {
			id := tok[2 : len(tok)-1]
			if len(stack) == 0 || stack[len(stack)-1] != id {
				return false
			}
			stack = stack[:len(stack)-1]
			continue
		}
		id := tok[1 : len(tok)-1]
		if _, isPaired := pairedIDs[id]; isPaired {
			stack = append(stack, id)
		}
	}
	return len(stack) == 0
}

func checkSubtractive(cueID, lineNum int, origText, editedText string, opts ValidationOptions) *ValidationIssue {
	origPlain := ExtractPlainText(origText, opts.Format, opts.TagMode, opts.TagPrefix)
	editedPlain := ExtractPlainText(editedText, opts.Format, opts.TagMode, opts.TagPrefix)

	addedWords := findNonSubsequenceWords(editedPlain, origPlain)
	if len(addedWords) > 0 {
		deleteHint := " (or use \"delete\" for the whole line)"
		if opts.DisallowDelete {
			deleteHint = ""
		}
		return &ValidationIssue{
			CueID:      cueID,
			LineNumber: lineNum,
			Kind:       IssueAdditiveEdit,
			Original:   origPlain,
			Edited:     editedPlain,
			Message: fmt.Sprintf(
				"Cue %d, line %d violated the strictly-subtractive rule: you added or changed word(s) (%s) that were not in the original line. Original text: %q. Your edit: %q. Only remove unwanted text%s; do not add or reword anything.",
				cueID, lineNum, formatQuotedList(addedWords), origPlain, editedPlain, deleteHint,
			),
		}
	}

	if addedChars := findNonSubsequenceChars(editedPlain, origPlain); len(addedChars) > 0 {
		return &ValidationIssue{
			CueID:      cueID,
			LineNumber: lineNum,
			Kind:       IssueAdditiveEdit,
			Original:   origPlain,
			Edited:     editedPlain,
			Message: fmt.Sprintf(
				"Cue %d, line %d violated the strictly-subtractive rule: you inserted character(s) (%q) that were not present in the original text in that order. Original text: %q. Your edit: %q. Only remove unwanted text; do not insert new characters.",
				cueID, lineNum, string(addedChars), origPlain, editedPlain,
			),
		}
	}

	return nil
}

func findNonSubsequenceWords(edited, orig string) []string {
	editedWords := extractWords(edited)
	origWords := extractWords(orig)

	var added []string
	j := 0
	for _, w := range editedWords {
		matched := false
		for k := j; k < len(origWords); k++ {
			if origWords[k] == w {
				j = k + 1
				matched = true
				break
			}
		}
		if !matched {
			added = append(added, w)
		}
	}
	return added
}

func extractWords(s string) []string {
	var words []string
	var cur strings.Builder

	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
			continue
		}
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		words = append(words, cur.String())
	}
	return words
}

func findNonSubsequenceChars(edited, orig string) []rune {
	origRunes := nonSpaceRunes(orig)
	var extra []rune
	j := 0

	for _, r := range edited {
		if unicode.IsSpace(r) {
			continue
		}
		matched := false
		for k := j; k < len(origRunes); k++ {
			if origRunes[k] == r {
				j = k + 1
				matched = true
				break
			}
		}
		if !matched {
			extra = append(extra, r)
		}
	}
	return extra
}

func nonSpaceRunes(s string) []rune {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if !unicode.IsSpace(r) {
			out = append(out, r)
		}
	}
	return out
}

func formatQuotedList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = fmt.Sprintf("%q", item)
	}
	return strings.Join(quoted, ", ")
}

// FormatCorrectionPrompt formats a ValidationError into a clear, human-like
// explanation suitable for sending back to the LLM as a follow-up user turn.
func FormatCorrectionPrompt(err *ValidationError) string {
	return err.ModelMessage()
}
