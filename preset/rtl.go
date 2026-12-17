package preset

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/match"
)

// RTLStrategy selects how FixRTL marks right to left subtitle lines.
type RTLStrategy uint8

const (
	// RTLMark prepends the Unicode right to left mark (\u200F) to RTL lines.
	RTLMark RTLStrategy = iota
	// RTLIsolate wraps RTL lines with right to left isolate (\u2067) and pop directional isolate (\u2069).
	RTLIsolate
)

const (
	rlmChar = "\u200F"
	rliChar = "\u2067"
	pdiChar = "\u2069"
)

// FixRTL returns a Rule that applies strategy to right to left lines
// idempotently. Unrecognized strategies fail with ErrInvalidRTLStrategy when
// applied.
func FixRTL(strategy RTLStrategy) subloom.Rule {
	switch strategy {
	case RTLMark:
		return subloom.OnCues().
			ForLines(match.IsRTL(), match.Not(hasLeadingRLM)).
			Do(subloom.Prepend(rlmChar))
	case RTLIsolate:
		return subloom.OnCues().
			ForLines(match.IsRTL(), match.WrappedIn(rliChar, pdiChar).Not()).
			Do(subloom.Wrap(rliChar, pdiChar))
	default:
		return subloom.RuleFunc(func(context.Context, *subloom.Document) error {
			return fmt.Errorf("%w: %d", ErrInvalidRTLStrategy, strategy)
		})
	}
}

func hasLeadingRLM(text string) bool {
	return strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), rlmChar)
}
