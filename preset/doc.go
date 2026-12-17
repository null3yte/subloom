// Package preset provides ready to use subtitle transformation rules built on
// subloom and match.
//
// Presets may compose multiple rules, including via subloom.Chain. Chaining
// multiple presets together is supported, though nesting chained presets can
// produce order dependent behavior; when fine grained control is needed, chain
// individual rules directly.
package preset
