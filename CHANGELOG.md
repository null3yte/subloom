# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-28

### Added
- Standalone and table-backed tag placeholder validation (`tags.ValidateCue`, `(*tags.Table).ValidateCue`, `(*tags.Table).ValidateCuePos`, `(*tags.Table).ValidateDocument`) with structured `*tags.ValidationError`, `tags.ValidationIssue`, `tags.IssueKind`, and `tags.ErrValidationFailed` diagnostics.
- `tags.KeepSimpleTags()` option to preserve bare HTML formatting tags (`<i>`, `<b>`, `<u>`, `<s>`) literally when not coalesced with complex tags.
- `tags.SimplifyCues`, `(*tags.Table).Prefix`, `(*tags.Table).RestoreLine`, and `(*tags.Table).RestoreCue` for cue- and line-level simplification and restoration.
- Tag text helpers `tags.RenderLine`, `tags.RenderCue`, `tags.ParseLine`, and `tags.Strip`.

### Changed
- `tags.Simplify` now coalesces contiguous and nested tag runs that share the exact same span into a single placeholder while keeping distinct inner scopes separate.
- `tags.Simplify` now groups adjacent ASS/SSA overrides, pairs override runs with reset/close overrides (`\r`, `\rStyle`, `\i0`, `\b0`, `\u0`, `\s0`, `\be0`, `\blur0`, `\bord0`, `\shad0`), and collapses inline drawing spans (`{\p1}...{\p0}`) into a single standalone placeholder.

## [0.1.0] - 2026-12-17

### Added
- Core `subloom` pipeline (`subloom.New`, `Weave`) for composing and executing ordered subtitle transformation rules.
- Multi-format subtitle decoding and encoding (`format` package) supporting `SRT`, `VTT`, `ASS`, and `SSA`.
- Composable cue and line matchers (`match` package) for script direction, casing, duration, letter counts, and regex patterns.
- Text, styling, and timing actions (`style` package and root actions) for case conversion, wrapping, coloring, and cue adjustments.
- Built-in presets (`preset` package) for stripping SDH/bracketed annotations and speaker labels, fixing RTL/LTR punctuation, converting Persian/English digits, wrapping long lines, and enforcing minimum timing gaps.
- Tag-safe inline editing (`tags` package) that simplifies styling tags to placeholders before text or LLM edits and restores them afterward.
- Chunked, concurrent, rate-limited LLM transformation passes (`llm` package) with support for OpenAI, Gemini, and custom client implementations.

[Unreleased]: https://github.com/null3yte/subloom/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/null3yte/subloom/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/null3yte/subloom/releases/tag/v0.1.0
