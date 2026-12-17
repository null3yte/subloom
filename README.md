# subloom

<p align="center">
  <img src="assets/banner.jpg" alt="subloom" width="100%" />
</p>

<p align="center">
  <a href="https://go.dev/"><img src="https://img.shields.io/github/go-mod/go-version/null3yte/subloom" alt="Go Version" /></a>
  <a href="https://pkg.go.dev/github.com/null3yte/subloom"><img src="https://pkg.go.dev/badge/github.com/null3yte/subloom.svg" alt="Go Reference" /></a>
  <a href="https://github.com/null3yte/subloom/actions/workflows/ci.yml"><img src="https://github.com/null3yte/subloom/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://codecov.io/gh/null3yte/subloom"><img src="https://codecov.io/gh/null3yte/subloom/graph/badge.svg" alt="Code Coverage" /></a>
  <a href="https://deepwiki.com/null3yte/subloom"><img src="https://deepwiki.com/badge.svg" alt="Ask DeepWiki" /></a>
</p>
<p align="center">
  A composable Go library for transforming subtitle files with deterministic rules, presets, and LLM passes.
</p>

## Why subloom?

Clean up, restyle, and fix subtitles programmatically, from broken RTL/LTR punctuation to multi-step rule and LLM pipelines:

| Before | After (`preset.FixRTL`) |
| :---: | :---: |
| ![Before FixRTL](assets/rtl-before.png) | ![After FixRTL](assets/rtl-after.png) |

- **Composable rules**: Match cues and lines by script direction, casing, duration, or regex, then chain text transforms, styling, and timing actions in order.
- **Built-in presets**: Strip SDH annotations and speaker labels, fix RTL/LTR punctuation, convert Persian/English digits, wrap long lines, and enforce minimum timing gaps.
- **LLM passes**: Run chunked, concurrent, rate-limited LLM transforms (`OpenAI`, `Gemini`, or custom clients) standalone or mixed into any rule pipeline.
- **Tag-safe editing**: Simplify inline styling tags to placeholders before text or LLM edits and restore them cleanly afterward.
- **Multi-format**: Supports `SRT`, `VTT`, `ASS`, and `SSA`.

## Install

Requires Go 1.26+

```sh
go get github.com/null3yte/subloom
```

## Usage

<details open>
<summary>Deterministic rules and presets</summary>

```go
package main

import (
	"context"
	"os"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/match"
	"github.com/null3yte/subloom/preset"
	"github.com/null3yte/subloom/style"
)

func main() {
	// Decode an SRT file into a document.
	//
	// Sample cue in subtitles.srt:
	//   1
	//   00:00:01,000 --> 00:00:03,000
	//   [DOOR CREAKING]
	//   WATCH OUT!
	doc, err := format.DecodeFile("subtitles.srt")
	if err != nil {
		panic(err)
	}

	// Define the cleanup rules.
	loom := subloom.New(
		preset.RemoveBracketed(), // "[DOOR CREAKING]" → removed
		subloom.OnCues().
			ForLines(match.AllUpper(), match.MinLetters(3)). // matches "WATCH OUT!"
			Do(
				subloom.Lower(),                         // → watch out!
				subloom.Wrap("(", ")"),                  // → (watch out!)
				subloom.Color(style.MustHex("#FFD700")), // → <font color="#FFD700">(watch out!)</font>
			),
	)

	// Apply the rules to the document.
	out, err := loom.Weave(context.Background(), doc)
	if err != nil {
		panic(err)
	}

	// Encode the result back to SRT and print it.
	if err := format.Encode(os.Stdout, out, subloom.FormatSRT); err != nil {
		panic(err)
	}
}
```

Output:

```srt
1
00:00:01,000 --> 00:00:03,000
<font color="#FFD700">(watch out!)</font>
```

</details>

<details>
<summary>LLM passes with deterministic presets (<code>llm</code> and <code>llm/preset</code>)</summary>

```go
package main

import (
	"context"
	"os"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/llm"
	llmpreset "github.com/null3yte/subloom/llm/preset"
	"github.com/null3yte/subloom/preset"
)

func main() {
	doc, err := format.DecodeFile("subtitles.srt")
	if err != nil {
		panic(err)
	}

	// Configure shared provider & runtime limits once.
	runner, err := llm.NewFromSDK(llm.SDKConfig{
		SDK:    llm.SDKGemini, // or SDKOpenAI
		APIKey: os.Getenv("GEMINI_API_KEY"),
		Model:  "gemini-3.5-flash-lite",
	},
		llm.WithConcurrency(4),
		llm.WithRPM(60),
		llm.WithTPM(250000),
	)
	if err != nil {
		panic(err)
	}

	// Author rules sharing that runner (preset or custom prompt).
	sdhRule, err := llmpreset.StripSDH(runner, llm.WithChunkSize(100))
	if err != nil {
		panic(err)
	}

	adRule, err := runner.Rule(
		"Remove translator ads, promos, and watermarks. Delete cues that are purely ads. Edit out only the ad portion when mixed with dialogue. Leave everything else untouched.",
		llm.WithChunkSize(100),
		llm.WithTagPreservation(),
	)
	if err != nil {
		panic(err)
	}

	// Compose deterministic presets and LLM rules in one Loom pipeline.
	out, err := subloom.New(
		preset.RemoveBracketed(),
		sdhRule,
		adRule,
		preset.CleanWhitespace(),
		preset.Renumber(),
	).Weave(context.Background(), doc)
	if err != nil {
		panic(err)
	}

	if err := format.EncodeFile("cleaned.srt", out); err != nil {
		panic(err)
	}
}
```

</details>

## Packages

| Package | Purpose |
| --- | --- |
| `subloom` | Core `Document`, `Cue`, `Line`, `Loom` pipeline, `OnCues` rule builder, and line/cue actions |
| `format` | `Decode`, `Encode`, `DecodeFile`, `EncodeFile`, `Detect`, and `CodecFor` (`srt`, `vtt`, `ass`, `ssa`) |
| `match` | Composable string predicates (`All`, `Any`, `Not`, `AllUpper`, `IsRTL`, `Regexp`, etc.) |
| `preset` | Ready-to-use `subloom.Rule` transformations for cleanup, punctuation, dialogue, RTL, and timing |
| `style` | `Color` (`ParseHex`, `MustHex`, `RGB`) and `Style` definitions |
| `tags` | `Simplify` and `Table.Restore` for replacing native inline tags with indexed placeholders |
| `llm` | Concurrent chunked LLM runner (`OpenAI`, `Gemini`), struct-based JSON schemas, rate limiting, and validation |

`Loom.Weave` clones the input `Document` before applying rules sequentially.

## Reference

<details>
<summary>Rules, predicates, and actions</summary>

Build cue-level or line-level rules with `subloom.OnCues()`, and combine multiple rules sequentially with `subloom.Chain(rules...)`:

- **Cue filters (`Where`)**: `EmptyCue()`, `LineCount(n)`, `MinDuration(d)`, `MaxDuration(d)`, `AllLines(p)`, `AnyLine(p)`, `CueText(p)`
- **Cue actions (`Do`, `Delete`)**: `Shift(delta)`, `ClampMinDuration(minDur)`, or `Delete()` to drop matched cues
- **Line scope (`ForLines(preds...)`)**:
  - Text transforms: `Upper()`, `Lower()`, `TrimSpace()`, `Replace(old, repl)`, `ReplaceRegexp(re, repl)`, `Wrap(prefix, suffix)`, `Unwrap(prefix, suffix)`, `Prepend(prefix)`, `Append(suffix)`
  - Styling & tags: `Bold()`, `Italic()`, `Underline()`, `Strike()`, `Color(c)`, `Style(s)`, `StripTags()`
- **Line predicates (`match`)**:
  - Combinators: `All(preds...)`, `Any(preds...)`, `Not(p)`
  - Content & casing: `Blank()`, `AllUpper()`, `AllLower()`, `Contains(s)`, `ContainsFold(s)`, `Prefix(s)`, `Suffix(s)`, `Regexp(re)`, `WrappedIn(open, close)`
  - Length & script: `MinLetters(n)`, `MaxRunes(n)`, `IsRTL()`, `IsLTR()`, `HasScript(rt)`

</details>

<details>
<summary>Built-in presets (<code>preset</code>)</summary>

- **Whitespace & wrapping**: `CleanWhitespace()`, `StripControlChars()`, `WrapLongLines(maxLength)` (default `DefaultMaxLineLength = 43`)
- **Punctuation**: `FixPunctuationSpacing()`, `FixDuplicateCommas()`, `FixDoubleDash()`, `FixRunOnHyphens()`, `FixUnneededPeriods()`, `RemoveTrailingPeriod()`, `RemoveLeadingEllipses()`, `RemoveTrailingEllipses()`
- **Dialogue & annotations**: `SplitInlineDialogue()`, `RemoveBracketed()`, `RemoveParenthesized()`, `RemoveDoubleGreaterThan()`, `RemoveSpeakerLabels()`
- **Symbols & numerals**: `RemoveMusicNotes()`, `NormalizeMusicSymbols()`, `ConvertDigits(target)` (`DigitsEnglish`, `DigitsPersian`)
- **RTL**: `FixRTL(strategy)` (`RTLMark`, `RTLIsolate`)
- **Timing & cues**: `RemoveEmptyCues()`, `EnsureMinGap(minGap)` (default `DefaultMinGap = 50ms`), `Renumber()`

</details>

<details>
<summary>Tag simplification and restoration (<code>tags</code>)</summary>

`tags.Simplify` replaces format-native inline tags with indexed placeholders (`<t1>`, `<t2>`, ...) and returns a `*tags.Table` for restoring them after text edits:

```go
simplified, table := tags.Simplify(doc, tags.PerCue(), tags.Dedupe())
// edit simplified.Cues[...].Lines[...] while keeping <t1>...</t1> intact
restored, err := table.Restore(edited, tags.RestoreStrict)
```

- **Options**: `PerCue()` (default), `PerDocument()`, `WithPrefix(prefix)`, `Dedupe()`
- **Restore policies**: `RestoreStrict` (returns `*tags.RestoreError` on unknown or unbalanced placeholders), `RestoreBestEffort` (restores valid placeholders and drops unknown or dangling ones)

</details>

<details>
<summary>Formats and codecs (<code>format</code>)</summary>

Supported `subloom.Format` values: `FormatSRT` (`.srt`), `FormatVTT` (`.vtt`), `FormatASS` (`.ass`), and `FormatSSA` (`.ssa`).

- `format.Detect(filename)` infers `subloom.Format` from a file extension
- `format.Decode(r, f)` / `format.Encode(w, doc, f)` read from and write to `io.Reader` / `io.Writer`
- `format.DecodeFile(path)` / `format.EncodeFile(path, doc)` detect the format from the path and handle file I/O
- `format.CodecFor(f)` returns the underlying `subloom.Codec` (`format/srt`, `format/vtt`, `format/ass`)

</details>

<details>
<summary>LLM transformation (<code>llm</code> and <code>llm/preset</code>)</summary>

Configure a shared `llm.Runner` once (provider SDK, concurrency, rate limits, API retries), then author one or more `llm.Rule`s or `llm/preset` rules that share it and compose them with deterministic presets in `subloom.New(...)`.

- **SDKs & clients**: `SDKOpenAI` (plus OpenAI-compatible `BaseURL`s), `SDKGemini`, or any custom `llm.Client` / `llm.ClientFunc`
- **Runner options (shared runtime)**: `WithModel`, `WithConcurrency`, `WithRPM`, `WithTPM`, `WithAPIMaxRetries`, `WithClientMiddleware`
- **Rule options (`runner.Rule(prompt, ...)` / `llmpreset.StripSDH(runner, ...)`)**: `WithRuleModel`, `WithChunkSize`, `WithMaxRetries`, `WithTagMode` (`TagModeSimplified` / `TagModeOriginal`), `WithTagOptions`, `WithTagPreservation()`, `WithSubtractiveOnly()`, `WithAllowDelete(false)`, `WithOutput` / `WithSchema`, `WithResponseFormat`, `WithRequestBuilder`, `WithResponseParser`, `WithMiddleware`

</details>
