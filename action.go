package subloom

import (
	"regexp"
	"strings"
	"time"

	"github.com/null3yte/subloom/style"
)

// CueAction transforms a Cue in place and returns an optional error.
type CueAction func(*Cue) error

// LineAction transforms a Line in place and returns an optional error.
type LineAction func(*Line) error

// Shift offsets cue timestamps by delta, clamping to >= 0.
func Shift(delta time.Duration) CueAction {
	return func(c *Cue) error {
		if c == nil {
			return nil
		}
		c.Timing = c.Timing.Shift(delta)
		return nil
	}
}

// ClampMinDuration ensures a cue lasts at least minDur.
func ClampMinDuration(minDur time.Duration) CueAction {
	return func(c *Cue) error {
		if c == nil {
			return nil
		}
		if c.Timing.Duration() < minDur {
			c.Timing.End = c.Timing.Start + minDur
		}
		return nil
	}
}

// Lower converts line text to lowercase.
func Lower() LineAction {
	return textTransformAction(strings.ToLower)
}

// Upper converts line text to uppercase.
func Upper() LineAction {
	return textTransformAction(strings.ToUpper)
}

// TrimSpace trims leading and trailing whitespace from line text.
func TrimSpace() LineAction {
	return textTransformAction(strings.TrimSpace)
}

// Prepend inserts prefix at the beginning of a line.
func Prepend(prefix string) LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.Prepend(prefix)
		return nil
	}
}

// Append appends suffix to the end of a line.
func Append(suffix string) LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.Append(suffix)
		return nil
	}
}

// Wrap prepends prefix and appends suffix to a line.
func Wrap(prefix, suffix string) LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.Wrap(prefix, suffix)
		return nil
	}
}

// Unwrap removes prefix and suffix from a line when present.
func Unwrap(prefix, suffix string) LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.Unwrap(prefix, suffix)
		return nil
	}
}

// Replace replaces occurrences of old with repl on a line.
func Replace(old, repl string) LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.Replace(old, repl)
		return nil
	}
}

// ReplaceRegexp replaces matches of re with repl on a line.
func ReplaceRegexp(re *regexp.Regexp, repl string) LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.ReplaceRegexp(re, repl)
		return nil
	}
}

// StripTags removes inline tags from a line, keeping plain text.
func StripTags() LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.StripTags()
		return nil
	}
}

// Color applies a foreground color to a line.
func Color(c style.Color) LineAction {
	col := c
	return Style(style.Style{Color: &col})
}

// Bold enables bold styling on a line.
func Bold() LineAction {
	return Style(style.Style{Bold: true})
}

// Italic enables italic styling on a line.
func Italic() LineAction {
	return Style(style.Style{Italic: true})
}

// Underline enables underline styling on a line.
func Underline() LineAction {
	return Style(style.Style{Underline: true})
}

// Strike enables strikethrough styling on a line.
func Strike() LineAction {
	return Style(style.Style{Strike: true})
}

// Style merges s into the style of a line.
func Style(s style.Style) LineAction {
	cloned := s.Clone()
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.ApplyStyle(cloned)
		return nil
	}
}

func textTransformAction(fn func(string) string) LineAction {
	return func(l *Line) error {
		if l == nil {
			return nil
		}
		l.TransformText(fn)
		return nil
	}
}
