package subloom

// SegmentKind distinguishes plain text segments from inline tag segments.
type SegmentKind uint8

const (
	// SegmentText represents a visible plain-text segment.
	SegmentText SegmentKind = iota
	// SegmentTag represents an inline formatting or override tag segment.
	SegmentTag
)

// TagKind classifies an inline tag segment.
type TagKind uint8

const (
	// TagOpen represents an opening inline tag such as <b>.
	TagOpen TagKind = iota
	// TagClose represents a closing inline tag such as </b>.
	TagClose
	// TagOverride represents a self-contained override tag such as {\an8}.
	TagOverride
)

// Segment represents either a plain-text span or an inline tag within a Line.
type Segment struct {
	Kind    SegmentKind
	Text    string
	TagKind TagKind
	TagName string
	RawTag  string
}
