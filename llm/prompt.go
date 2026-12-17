package llm

import (
	"fmt"
	"strings"
)

// BuildSystemPrompt assembles protocol, schema, tag, and validation framing together
// with the caller's prompt in pctx.Prompt.
func BuildSystemPrompt(pctx PromptContext) string {
	var b strings.Builder

	b.WriteString("You are a precise subtitle editor. You will receive a JSON chunk of subtitle cues, each with a `cue` ID and numbered `lines`.\n\n")
	switch {
	case pctx.ResponseFormat != nil:
		b.WriteString("Return ONLY valid JSON matching the configured output schema (omit unchanged lines unless your schema requires otherwise).\n")
		if pctx.DisallowDelete {
			b.WriteString("Line deletion is disabled: do NOT delete any lines.\n")
		}
		b.WriteString("\n")
	case pctx.DisallowDelete:
		b.WriteString("Return ONLY JSON matching the schema with an `edit` array (omit unchanged lines; line deletion is disabled):\n")
		b.WriteString("- `edit`: `[{\"cue\": 2, \"line\": 1, \"text\": \"...\"}]` to replace a line's text.\n\n")
	default:
		b.WriteString("Return ONLY JSON matching the schema with two arrays (omit unchanged lines):\n")
		b.WriteString("- `delete`: `[{\"cue\": 1, \"line\": 1}]` to remove a line completely.\n")
		b.WriteString("- `edit`: `[{\"cue\": 2, \"line\": 1, \"text\": \"...\"}]` to replace a line's text.\n\n")
	}

	if pctx.TagMode == TagModeOriginal {
		b.WriteString("Inline formatting tags appear in their native subtitle format (such as <i>...</i> or {\\an8}).\n")
	} else {
		prefix := pctx.TagPrefix
		if prefix == "" {
			prefix = "t"
		}
		fmt.Fprintf(&b, "Inline formatting tags are represented as numbered placeholders like <%s1>...</%s1> or <%s2>.\n", prefix, prefix, prefix)
	}

	if pctx.EnforceTagPreservation {
		b.WriteString("RULE — Preserve all tags: When using `edit`, you MUST keep every inline tag/placeholder intact and properly paired around the remaining text. Do not drop, rename, or invent tags.\n")
	}
	if pctx.EnforceSubtractive {
		b.WriteString("RULE — Strictly subtractive: When using `edit`, you may ONLY remove unwanted words or spans from the original line. Do NOT add new words, rephrase, translate, or insert characters that were not in the original text.")
		if !pctx.DisallowDelete {
			b.WriteString(" If an entire line should be removed, use `delete`.")
		}
		b.WriteString("\n")
	}

	if instruction := strings.TrimSpace(pctx.Prompt); instruction != "" {
		b.WriteString("\nTask:\n")
		b.WriteString(instruction)
	}
	return b.String()
}
