package preset

import (
	"regexp"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/match"
)

var reMultiSpaceOrTab = regexp.MustCompile(`[ \t]+`)

// CleanWhitespace returns a Rule that collapses runs of spaces and tabs into a
// single space, trims leading and trailing whitespace on each line, and deletes
// blank lines.
func CleanWhitespace() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(
		subloom.ReplaceRegexp(reMultiSpaceOrTab, " "),
		subloom.TrimSpace(),
	).
		ForLines(match.Blank()).Delete()
}

// StripControlChars returns a Rule that removes invisible Unicode directional
// formatting characters (LRM, RLM, LRE, RLE, PDF, LRO, RLO, LRI, RLI, FSI, PDI)
// and converts non-breaking spaces to regular spaces.
func StripControlChars() subloom.Rule {
	return subloom.OnCues().
		ForLines().Do(
		subloom.Replace("\u200E", ""),
		subloom.Replace("\u200F", ""),
		subloom.Replace("\u202A", ""),
		subloom.Replace("\u202B", ""),
		subloom.Replace("\u202C", ""),
		subloom.Replace("\u202D", ""),
		subloom.Replace("\u202E", ""),
		subloom.Replace("\u2066", ""),
		subloom.Replace("\u2067", ""),
		subloom.Replace("\u2068", ""),
		subloom.Replace("\u2069", ""),
		subloom.Replace("\u00A0", " "),
	)
}
