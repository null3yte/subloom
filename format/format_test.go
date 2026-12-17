package format_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		want     subloom.Format
		wantErr  error
	}{
		{
			name:     "srt lowercase",
			filename: "movie.srt",
			want:     subloom.FormatSRT,
		},
		{
			name:     "ass lowercase",
			filename: "movie.ass",
			want:     subloom.FormatASS,
		},
		{
			name:     "ssa lowercase",
			filename: "movie.ssa",
			want:     subloom.FormatSSA,
		},
		{
			name:     "vtt lowercase",
			filename: "movie.vtt",
			want:     subloom.FormatVTT,
		},
		{
			name:     "srt uppercase",
			filename: "SUBS/MOVIE.SRT",
			want:     subloom.FormatSRT,
		},
		{
			name:     "ass mixed case",
			filename: "path/to/episode.AsS",
			want:     subloom.FormatASS,
		},
		{
			name:     "ssa mixed case",
			filename: "path/to/episode.sSa",
			want:     subloom.FormatSSA,
		},
		{
			name:     "vtt mixed case",
			filename: "captions.Vtt",
			want:     subloom.FormatVTT,
		},
		{
			name:     "unknown extension",
			filename: "movie.txt",
			wantErr:  format.ErrUnsupportedFormat,
		},
		{
			name:     "no extension",
			filename: "movie",
			wantErr:  format.ErrUnsupportedFormat,
		},
		{
			name:     "empty filename",
			filename: "",
			wantErr:  format.ErrUnsupportedFormat,
		},
		{
			name:     "double extension ending in unsupported",
			filename: "movie.srt.bak",
			wantErr:  format.ErrUnsupportedFormat,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			got, err := format.Detect(tc.filename)
			if tc.wantErr != nil {
				must.ErrorIs(err, tc.wantErr)
				must.ErrorIs(err, subloom.ErrUnsupportedFormat)
				is.Empty(got)
				return
			}

			must.NoError(err)
			is.Equal(tc.want, got)
		})
	}
}

func TestCodecFor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		format  subloom.Format
		wantErr error
	}{
		{
			name:   "srt",
			format: subloom.FormatSRT,
		},
		{
			name:   "ass",
			format: subloom.FormatASS,
		},
		{
			name:   "ssa",
			format: subloom.FormatSSA,
		},
		{
			name:   "vtt",
			format: subloom.FormatVTT,
		},
		{
			name:    "unknown format",
			format:  subloom.Format("txt"),
			wantErr: format.ErrUnsupportedFormat,
		},
		{
			name:    "empty format",
			format:  subloom.Format(""),
			wantErr: format.ErrUnsupportedFormat,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			codec, err := format.CodecFor(tc.format)
			if tc.wantErr != nil {
				must.ErrorIs(err, tc.wantErr)
				is.Nil(codec)
				return
			}

			must.NoError(err)
			must.NotNil(codec)
			is.Equal(tc.format, codec.Format())
		})
	}
}

func TestDecode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		format  subloom.Format
		input   string
		wantErr error
	}{
		{
			name:   "srt",
			format: subloom.FormatSRT,
			input:  "1\n00:00:01,000 --> 00:00:03,000\nHello world\n",
		},
		{
			name:   "vtt",
			format: subloom.FormatVTT,
			input:  "WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nHello world\n",
		},
		{
			name:   "ass",
			format: subloom.FormatASS,
			input: "[Script Info]\nScriptType: v4.00+\n\n[Events]\n" +
				"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
				"Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Hello world\n",
		},
		{
			name:   "ssa",
			format: subloom.FormatSSA,
			input: "[Script Info]\nScriptType: v4.00\n\n[Events]\n" +
				"Format: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
				"Dialogue: Marked=0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Hello world\n",
		},
		{
			name:    "unsupported format",
			format:  subloom.Format("sub"),
			input:   "anything",
			wantErr: format.ErrUnsupportedFormat,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			doc, err := format.Decode(strings.NewReader(tc.input), tc.format)
			if tc.wantErr != nil {
				must.ErrorIs(err, tc.wantErr)
				is.Nil(doc)
				return
			}

			must.NoError(err)
			must.NotNil(doc)
			is.Equal(tc.format, doc.Format)
			must.Len(doc.Cues, 1)
			is.Equal("Hello world", doc.Cues[0].PlainText())
		})
	}
}

func TestEncode(t *testing.T) {
	t.Parallel()

	sampleDoc := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Timing: subloom.Timing{Start: 1 * time.Second, End: 3 * time.Second},
				Lines:  []subloom.Line{subloom.NewLine("Hello world")},
			},
		},
	}

	tests := []struct {
		name    string
		doc     *subloom.Document
		format  subloom.Format
		wantErr error
	}{
		{
			name:   "srt",
			doc:    sampleDoc,
			format: subloom.FormatSRT,
		},
		{
			name:   "ass",
			doc:    sampleDoc,
			format: subloom.FormatASS,
		},
		{
			name:   "ssa",
			doc:    sampleDoc,
			format: subloom.FormatSSA,
		},
		{
			name:   "vtt",
			doc:    sampleDoc,
			format: subloom.FormatVTT,
		},
		{
			name:    "nil document",
			doc:     nil,
			format:  subloom.FormatSRT,
			wantErr: format.ErrNilDocument,
		},
		{
			name:    "unsupported format",
			doc:     sampleDoc,
			format:  subloom.Format("sub"),
			wantErr: format.ErrUnsupportedFormat,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			var buf bytes.Buffer
			err := format.Encode(&buf, tc.doc, tc.format)
			if tc.wantErr != nil {
				must.ErrorIs(err, tc.wantErr)
				return
			}

			must.NoError(err)
			is.NotEmpty(buf.String())

			decoded, err := format.Decode(&buf, tc.format)
			must.NoError(err)
			must.Len(decoded.Cues, 1)
			is.Equal("Hello world", decoded.Cues[0].PlainText())
		})
	}
}

func TestCrossFormatConversion(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	srtInput := "1\n00:00:01,500 --> 00:00:04,250\nFirst line\nSecond line\n\n" +
		"2\n00:00:05,000 --> 00:00:07,500\nThird line\n"

	// SRT -> Document
	docSRT, err := format.Decode(strings.NewReader(srtInput), subloom.FormatSRT)
	must.NoError(err)
	must.Len(docSRT.Cues, 2)

	// Document -> ASS -> Document
	var assBuf bytes.Buffer
	must.NoError(format.Encode(&assBuf, docSRT, subloom.FormatASS))
	docASS, err := format.Decode(&assBuf, subloom.FormatASS)
	must.NoError(err)
	is.Equal(subloom.FormatASS, docASS.Format)
	must.Len(docASS.Cues, 2)

	// Document -> VTT -> Document
	var vttBuf bytes.Buffer
	must.NoError(format.Encode(&vttBuf, docASS, subloom.FormatVTT))
	docVTT, err := format.Decode(&vttBuf, subloom.FormatVTT)
	must.NoError(err)
	is.Equal(subloom.FormatVTT, docVTT.Format)
	must.Len(docVTT.Cues, 2)

	// Document -> SRT -> Document
	var srtOut bytes.Buffer
	must.NoError(format.Encode(&srtOut, docVTT, subloom.FormatSRT))
	docFinal, err := format.Decode(&srtOut, subloom.FormatSRT)
	must.NoError(err)
	is.Equal(subloom.FormatSRT, docFinal.Format)
	must.Len(docFinal.Cues, 2)

	is.Equal(1500*time.Millisecond, docFinal.Cues[0].Timing.Start)
	is.Equal(4250*time.Millisecond, docFinal.Cues[0].Timing.End)
	is.Equal("First line\nSecond line", docFinal.Cues[0].PlainText())

	is.Equal(5000*time.Millisecond, docFinal.Cues[1].Timing.Start)
	is.Equal(7500*time.Millisecond, docFinal.Cues[1].Timing.End)
	is.Equal("Third line", docFinal.Cues[1].PlainText())
}

func TestEncodeAndDecodeFile(t *testing.T) {
	t.Parallel()

	sampleDoc := &subloom.Document{
		Cues: []subloom.Cue{
			{
				Timing: subloom.Timing{Start: 2 * time.Second, End: 5 * time.Second},
				Lines:  []subloom.Line{subloom.NewLine("File round-trip")},
			},
		},
	}

	tests := []struct {
		name     string
		filename string
		wantFmt  subloom.Format
	}{
		{name: "srt", filename: "test.srt", wantFmt: subloom.FormatSRT},
		{name: "ass", filename: "test.ass", wantFmt: subloom.FormatASS},
		{name: "ssa", filename: "test.ssa", wantFmt: subloom.FormatSSA},
		{name: "vtt", filename: "test.vtt", wantFmt: subloom.FormatVTT},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			path := filepath.Join(t.TempDir(), tc.filename)
			must.NoError(format.EncodeFile(path, sampleDoc))

			got, err := format.DecodeFile(path)
			must.NoError(err)
			must.NotNil(got)
			is.Equal(tc.wantFmt, got.Format)
			must.Len(got.Cues, 1)
			is.Equal("File round-trip", got.Cues[0].PlainText())
		})
	}
}

func TestFileErrors(t *testing.T) {
	t.Parallel()

	t.Run("DecodeFile missing file", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		path := filepath.Join(t.TempDir(), "missing.srt")
		doc, err := format.DecodeFile(path)
		must.ErrorIs(err, os.ErrNotExist)
		is.Nil(doc)
	})

	t.Run("DecodeFile unsupported extension", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		path := filepath.Join(t.TempDir(), "notes.txt")
		doc, err := format.DecodeFile(path)
		must.ErrorIs(err, format.ErrUnsupportedFormat)
		is.Nil(doc)
	})

	t.Run("EncodeFile unsupported extension", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		path := filepath.Join(t.TempDir(), "notes.txt")
		doc := &subloom.Document{}
		err := format.EncodeFile(path, doc)
		must.ErrorIs(err, format.ErrUnsupportedFormat)
	})

	t.Run("EncodeFile nil document", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		path := filepath.Join(t.TempDir(), "nil.srt")
		err := format.EncodeFile(path, nil)
		must.ErrorIs(err, format.ErrNilDocument)

		_, statErr := os.Stat(path)
		is.ErrorIs(statErr, os.ErrNotExist)
	})
}
