package subloom

import (
	"strings"
	"time"
)

// Timing represents the start and end timestamps of a subtitle cue.
type Timing struct {
	Start time.Duration
	End   time.Duration
}

// Duration returns the elapsed duration between Start and End.
func (t Timing) Duration() time.Duration {
	return t.End - t.Start
}

// Shift returns a new Timing shifted by delta, clamping Start and End to >= 0.
func (t Timing) Shift(delta time.Duration) Timing {
	return Timing{
		Start: max(0, t.Start+delta),
		End:   max(0, t.End+delta),
	}
}

// CueMeta stores optional format-specific metadata for a subtitle cue.
type CueMeta struct {
	Layer    int
	Style    string
	Name     string
	MarginL  int
	MarginR  int
	MarginV  int
	Effect   string
	Settings string
	ID       string
}

// Cue represents a single timed subtitle entry with one or more lines.
type Cue struct {
	Index   int
	Timing  Timing
	Lines   []Line
	Meta    CueMeta
	Comment bool
}

// PlainText joins the plain text of all lines in the cue with newlines.
func (c *Cue) PlainText() string {
	if c == nil || len(c.Lines) == 0 {
		return ""
	}
	if len(c.Lines) == 1 {
		return c.Lines[0].PlainText()
	}

	totalLen := len(c.Lines) - 1
	for i := range c.Lines {
		for j := range c.Lines[i].segments {
			if c.Lines[i].segments[j].Kind == SegmentText {
				totalLen += len(c.Lines[i].segments[j].Text)
			}
		}
	}

	var b strings.Builder
	b.Grow(totalLen)
	for i := range c.Lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		c.Lines[i].writePlainText(&b)
	}

	return b.String()
}

// Clone returns a deep copy of the Cue, including all lines.
func (c Cue) Clone() Cue {
	out := c
	if c.Lines != nil {
		out.Lines = make([]Line, len(c.Lines))
		for i := range c.Lines {
			out.Lines[i] = c.Lines[i].Clone()
		}
	}

	return out
}
