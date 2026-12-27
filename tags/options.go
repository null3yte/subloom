package tags

// RestorePolicy controls how Restore handles unknown or unbalanced tag placeholders.
type RestorePolicy uint8

const (
	// RestoreStrict fails with a RestoreError on any unknown or unclosed placeholder.
	RestoreStrict RestorePolicy = iota
	// RestoreBestEffort restores all valid placeholders and drops unknown or dangling ones.
	RestoreBestEffort
)

// Scope controls whether placeholder numbering resets per cue or spans the document.
type Scope uint8

const (
	// ScopePerCue resets placeholder numbering at 1 for each cue.
	ScopePerCue Scope = iota
	// ScopePerDocument numbers placeholders sequentially across the entire document.
	ScopePerDocument
)

type config struct {
	prefix     string
	scope      Scope
	dedupe     bool
	keepSimple bool
}

func defaultConfig() config {
	return config{
		prefix: "t",
		scope:  ScopePerCue,
	}
}

// Option configures Simplify and SimplifyCues behavior.
type Option func(*config)

// WithPrefix sets the placeholder tag prefix (default "t"). Empty values are ignored.
func WithPrefix(prefix string) Option {
	return func(c *config) {
		if prefix != "" {
			c.prefix = prefix
		}
	}
}

// PerCue resets placeholder numbering at 1 for each cue. This is the default scope.
func PerCue() Option {
	return func(c *config) {
		c.scope = ScopePerCue
	}
}

// PerDocument numbers placeholders sequentially across the entire document.
func PerDocument() Option {
	return func(c *config) {
		c.scope = ScopePerDocument
	}
}

// Dedupe reuses the same placeholder when an identical native tag or run is seen within the scope.
func Dedupe() Option {
	return func(c *config) {
		c.dedupe = true
	}
}

// KeepSimpleTags preserves bare simple formatting tags (<i>, <b>, <u>, <s> and
// their closing counterparts, without attributes or classes) literally when not
// coalesced with a complex tag.
func KeepSimpleTags() Option {
	return func(c *config) {
		c.keepSimple = true
	}
}
