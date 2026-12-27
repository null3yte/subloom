# `tags`

Simplifies native subtitle inline tags (`SRT`, `VTT`, `ASS`/`SSA`) into minimal numbered placeholders, validates edited or translated text against the recorded source snapshot with human-readable error messages, and restores placeholders back to their exact original native `subloom.Segment`s.

This package is standalone and has no dependency on `subloom/llm`.

## Features

- **Coalesces contiguous/nested tag runs** that share the exact same span (e.g. `<font color="red"><b><i>Hello</i></b></font>` → `<t1>Hello</t1>`).
- **Preserves distinct inner scopes** (e.g. `<font color="red"><b>some<u class="x">thing</u></b></font>` → `<t1>some<t2>thing</t2></t1>`).
- **ASS/SSA override pairing**: groups adjacent override tags, pairs open override runs with reset/close runs (`\r`, `\rStyle`, `\i0`, `\b0`, `\u0`, `\s0`, `\be0`, `\blur0`, `\bord0`, `\shad0`), and collapses inline drawing spans (`{\p1}...{\p0}`) into a single standalone placeholder.
- **Optional `KeepSimpleTags()`**: keeps bare simple HTML tags (`<i>`, `<b>`, `<u>`, `<s>` and closing tags without attributes/classes) literal when not coalesced with a complex tag.
- **Standalone validation**: `ValidateCue`, `ValidateCuePos`, and `ValidateDocument` catch missing, empty, unexpected, and unbalanced tags and return human/LLM-readable messages referencing the exact source cue and wrapped span.

## Usage

```go
simplified, table := tags.Simplify(doc,
	tags.WithPrefix("tg"),
	tags.KeepSimpleTags(),
	tags.Dedupe(),
)

promptText := tags.RenderCue(simplified.Cues[0])
// e.g. "<tg1>some<tg2>thing</tg2></tg1>"

if err := table.ValidateCue(simplified.Cues[0].Index, translatedText); err != nil {
	// Send err.Error() directly back to a human or LLM for self-correction.
}

restoredLines, err := table.RestoreCue(simplified.Cues[0].Index, translatedText, tags.RestoreStrict)
```

## Public API

- **Simplification**: `Simplify(doc, opts...)`, `SimplifyCues(cues, opts...)`
- **Options**: `WithPrefix(prefix)`, `PerCue()`, `PerDocument()`, `Dedupe()`, `KeepSimpleTags()`
- **Validation**: `(*Table).ValidateCue(cueIndex, edited)`, `(*Table).ValidateCuePos(cuePos, edited)`, `(*Table).ValidateDocument(doc)`
- **Restoration**: `(*Table).Restore(doc, policy)`, `(*Table).RestoreLine(cueIndex, text, policy)`, `(*Table).RestoreCue(cueIndex, text, policy)`
- **Policies**: `RestoreStrict`, `RestoreBestEffort`
- **Helpers**: `RenderLine`, `RenderCue`, `ParseLine`, `Strip`

## Predefined Errors

| Error | When Returned |
| --- | --- |
| `ErrNilDocument` | A `nil` `*subloom.Document` is passed to `Restore` or `ValidateDocument`. |
| `ErrUnknownPlaceholder` | Wrapped inside `*RestoreError` during `RestoreStrict` when an unknown placeholder or closing tag for a standalone override is encountered. |
| `ErrUnclosedPlaceholder` | Wrapped inside `*RestoreError` during `RestoreStrict` when a paired placeholder is missing its matching open or close token. |
| `ErrValidationFailed` | Wrapped by `*ValidationError` when `ValidateCue`, `ValidateCuePos`, or `ValidateDocument` detects missing, empty, unexpected, or unbalanced tags. |
| `*RestoreError` | Structured restoration failure carrying `CueIndex`, `Placeholder`, and `Cause`. |
| `*ValidationError` | Structured validation failure carrying `Issues []ValidationIssue`; `Error()` joins all human-readable messages with newlines. |
