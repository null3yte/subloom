package subloom

import "slices"

// Format identifies a subtitle container or serialization format.
type Format string

const (
	// FormatSRT identifies SubRip (.srt) subtitles.
	FormatSRT Format = "srt"
	// FormatASS identifies Advanced SubStation Alpha (.ass) subtitles.
	FormatASS Format = "ass"
	// FormatSSA identifies SubStation Alpha (.ssa) subtitles.
	FormatSSA Format = "ssa"
	// FormatVTT identifies WebVTT (.vtt) subtitles.
	FormatVTT Format = "vtt"
)

// KeyValue stores a single key-value header entry.
type KeyValue struct {
	Key   string
	Value string
}

// HeaderBlock stores an unparsed or custom subtitle header section.
type HeaderBlock struct {
	Name    string
	Content string
}

// Header holds format-specific subtitle metadata and style definitions.
type Header struct {
	ScriptInfo []KeyValue
	Styles     []string
	RawBlocks  []HeaderBlock
}

// Document represents a parsed subtitle document and its cues.
type Document struct {
	Format Format
	Header Header
	Cues   []Cue
}

// Clone returns a deep copy of the Document, or nil if d is nil.
func (d *Document) Clone() *Document {
	if d == nil {
		return nil
	}

	out := &Document{
		Format: d.Format,
		Header: Header{
			ScriptInfo: slices.Clone(d.Header.ScriptInfo),
			Styles:     slices.Clone(d.Header.Styles),
			RawBlocks:  slices.Clone(d.Header.RawBlocks),
		},
	}

	if d.Cues != nil {
		out.Cues = make([]Cue, len(d.Cues))
		for i := range d.Cues {
			out.Cues[i] = d.Cues[i].Clone()
		}
	}

	return out
}
