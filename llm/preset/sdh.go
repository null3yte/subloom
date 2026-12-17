// Package preset provides ready-to-use LLM subtitle transformation rules built on llm.Runner.
package preset

import "github.com/null3yte/subloom/llm"

const stripSDHPrompt = "Delete ONLY SDH sound descriptions (e.g., [sighs], (door creaking)) and speaker labels (e.g., JOHN:) while keeping all spoken dialogue intact. Do NOT delete or modify music cues (such as ♪ ... ♪) or image/video descriptions."

// StripSDH constructs an *llm.Rule on runner configured to remove SDH sound descriptions
// and speaker labels while preserving spoken dialogue, music cues, and inline tags.
// It enables subtractive-only editing, tag preservation, and line deletion; additional
// RuleOptions passed in opts can override any of these defaults.
func StripSDH(runner *llm.Runner, opts ...llm.RuleOption) (*llm.Rule, error) {
	allOpts := make([]llm.RuleOption, 0, len(opts)+3)
	allOpts = append(allOpts,
		llm.WithSubtractiveOnly(),
		llm.WithTagPreservation(),
		llm.WithAllowDelete(true),
	)
	allOpts = append(allOpts, opts...)
	return runner.Rule(stripSDHPrompt, allOpts...)
}
