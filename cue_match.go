package subloom

import (
	"strings"
	"time"
)

// AllLines returns a cue predicate that is true when the cue has at least one line
// and every line's plain text satisfies p.
func AllLines(p func(string) bool) func(*Cue) bool {
	return func(c *Cue) bool {
		if c == nil || p == nil || len(c.Lines) == 0 {
			return false
		}

		for i := range c.Lines {
			if !p(c.Lines[i].PlainText()) {
				return false
			}
		}

		return true
	}
}

// AnyLine returns a cue predicate that is true when at least one line's plain text
// satisfies p.
func AnyLine(p func(string) bool) func(*Cue) bool {
	return func(c *Cue) bool {
		if c == nil || p == nil {
			return false
		}

		for i := range c.Lines {
			if p(c.Lines[i].PlainText()) {
				return true
			}
		}

		return false
	}
}

// CueText returns a cue predicate that evaluates p on the cue's joined PlainText.
func CueText(p func(string) bool) func(*Cue) bool {
	return func(c *Cue) bool {
		if c == nil || p == nil {
			return false
		}

		return p(c.PlainText())
	}
}

// EmptyCue returns a cue predicate that matches cues with no lines or only whitespace.
func EmptyCue() func(*Cue) bool {
	return func(c *Cue) bool {
		if c == nil {
			return false
		}

		for i := range c.Lines {
			for j := range c.Lines[i].segments {
				if c.Lines[i].segments[j].Kind == SegmentText && strings.TrimSpace(c.Lines[i].segments[j].Text) != "" {
					return false
				}
			}
		}

		return true
	}
}

// LineCount returns a cue predicate that matches cues with exactly n lines.
func LineCount(n int) func(*Cue) bool {
	return func(c *Cue) bool {
		return c != nil && len(c.Lines) == n
	}
}

// MinDuration returns a cue predicate that matches cues lasting at least d.
func MinDuration(d time.Duration) func(*Cue) bool {
	return func(c *Cue) bool {
		return c != nil && c.Timing.Duration() >= d
	}
}

// MaxDuration returns a cue predicate that matches cues lasting at most d.
func MaxDuration(d time.Duration) func(*Cue) bool {
	return func(c *Cue) bool {
		return c != nil && c.Timing.Duration() <= d
	}
}
