# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-17

### Added
- Core `subloom` pipeline (`subloom.New`, `Weave`) for composing and executing ordered subtitle transformation rules.
- Multi-format subtitle decoding and encoding (`format` package) supporting `SRT`, `VTT`, `ASS`, and `SSA`.
- Composable cue and line matchers (`match` package) for script direction, casing, duration, letter counts, and regex patterns.
- Text, styling, and timing actions (`style` package and root actions) for case conversion, wrapping, coloring, and cue adjustments.
- Built-in presets (`preset` package) for stripping SDH/bracketed annotations and speaker labels, fixing RTL/LTR punctuation, converting Persian/English digits, wrapping long lines, and enforcing minimum timing gaps.
- Tag-safe inline editing (`tags` package) that simplifies styling tags to placeholders before text or LLM edits and restores them afterward.
- Chunked, concurrent, rate-limited LLM transformation passes (`llm` package) with support for OpenAI, Gemini, and custom client implementations.

[Unreleased]: https://github.com/null3yte/subloom/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/null3yte/subloom/releases/tag/v0.1.0
