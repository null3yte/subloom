package format

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format/ass"
	"github.com/null3yte/subloom/format/srt"
	"github.com/null3yte/subloom/format/vtt"
)

// Detect determines the subtitle format from a filename's extension.
func Detect(filename string) (subloom.Format, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".srt":
		return subloom.FormatSRT, nil
	case ".ass":
		return subloom.FormatASS, nil
	case ".ssa":
		return subloom.FormatSSA, nil
	case ".vtt":
		return subloom.FormatVTT, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedFormat, ext)
	}
}

// CodecFor returns the subloom.Codec implementation for the given Format.
func CodecFor(f subloom.Format) (subloom.Codec, error) {
	switch f {
	case subloom.FormatSRT:
		return srt.Codec{}, nil
	case subloom.FormatASS:
		return ass.NewCodec(), nil
	case subloom.FormatSSA:
		return ass.NewSSACodec(), nil
	case subloom.FormatVTT:
		return vtt.Codec{}, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedFormat, f)
	}
}

// Decode parses subtitles of format f from r into a subloom.Document.
func Decode(r io.Reader, f subloom.Format) (*subloom.Document, error) {
	codec, err := CodecFor(f)
	if err != nil {
		return nil, err
	}

	return codec.Decode(r)
}

// Encode writes doc to w using the codec for format f.
func Encode(w io.Writer, doc *subloom.Document, f subloom.Format) error {
	if doc == nil {
		return ErrNilDocument
	}

	codec, err := CodecFor(f)
	if err != nil {
		return err
	}

	return codec.Encode(w, doc)
}

// DecodeFile detects the subtitle format from path and decodes the file into a subloom.Document.
func DecodeFile(path string) (*subloom.Document, error) {
	f, err := Detect(path)
	if err != nil {
		return nil, err
	}

	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	return Decode(file, f)
}

// EncodeFile detects the subtitle format from path and writes doc to that file.
func EncodeFile(path string, doc *subloom.Document) error {
	if doc == nil {
		return ErrNilDocument
	}

	f, err := Detect(path)
	if err != nil {
		return err
	}

	file, err := os.Create(filepath.Clean(path))
	if err != nil {
		return err
	}

	if err := Encode(file, doc, f); err != nil {
		_ = file.Close()
		return err
	}

	return file.Close()
}
