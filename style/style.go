package style

// Style describes inline text styling attributes for a subtitle span.
type Style struct {
	Color     *Color
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
}

// IsZero reports whether the style has no color and no active text flags.
func (s Style) IsZero() bool {
	return s.Color == nil && !s.Bold && !s.Italic && !s.Underline && !s.Strike
}

// Clone returns a copy of the style with a deep-copied Color pointer if non-nil.
func (s Style) Clone() Style {
	out := s
	if s.Color != nil {
		c := *s.Color
		out.Color = &c
	}
	return out
}

// Merge combines s with override, replacing Color when override.Color is non-nil
// and OR-merging boolean formatting flags.
func (s Style) Merge(override Style) Style {
	out := s
	if override.Color != nil {
		c := *override.Color
		out.Color = &c
	} else if s.Color != nil {
		c := *s.Color
		out.Color = &c
	}
	out.Bold = s.Bold || override.Bold
	out.Italic = s.Italic || override.Italic
	out.Underline = s.Underline || override.Underline
	out.Strike = s.Strike || override.Strike
	return out
}
