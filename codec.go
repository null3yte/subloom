package subloom

import "io"

// Codec decodes and encodes subtitle documents for a specific Format.
type Codec interface {
	Format() Format
	Decode(r io.Reader) (*Document, error)
	Encode(w io.Writer, doc *Document) error
}
