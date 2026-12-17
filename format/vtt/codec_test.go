package vtt

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCodecFormat(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	var c Codec
	is.Equal(subloom.FormatVTT, c.Format())
}

func TestDecode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr error
		check   func(t *testing.T, doc *subloom.Document)
	}{
		{
			name: "basic vtt with BOM and CRLF",
			input: "\xEF\xBB\xBFWEBVTT - Sample Title\r\n\r\n" +
				"00:00:01.000 --> 00:00:04.500\r\n" +
				"Hello world\r\n",
			check: func(t *testing.T, doc *subloom.Document) {
				t.Helper()
				is := assert.New(t)
				must := require.New(t)

				is.Equal(subloom.FormatVTT, doc.Format)
				must.Len(doc.Cues, 1)
				is.Equal(1, doc.Cues[0].Index)
				is.Equal(time.Second, doc.Cues[0].Timing.Start)
				is.Equal(4500*time.Millisecond, doc.Cues[0].Timing.End)
				is.Equal("Hello world", doc.Cues[0].PlainText())
			},
		},
		{
			name: "MM:SS.mmm timestamps, cue ID, settings, and multi-line",
			input: "WEBVTT\n\n" +
				"cue-1\n" +
				"01:02.345 --> 02:03.456 align:start position:10%\n" +
				"Line one\n" +
				"<b>Line two</b>\n",
			check: func(t *testing.T, doc *subloom.Document) {
				t.Helper()
				is := assert.New(t)
				must := require.New(t)

				must.Len(doc.Cues, 1)
				cue := doc.Cues[0]
				is.Equal("cue-1", cue.Meta.ID)
				is.Equal("align:start position:10%", cue.Meta.Settings)
				is.Equal(time.Minute+2*time.Second+345*time.Millisecond, cue.Timing.Start)
				is.Equal(2*time.Minute+3*time.Second+456*time.Millisecond, cue.Timing.End)
				must.Len(cue.Lines, 2)
				is.Equal("Line one", cue.Lines[0].PlainText())
				is.Equal("Line two", cue.Lines[1].PlainText())
				is.Len(cue.Lines[1].Segments(), 3)
			},
		},
		{
			name: "STYLE and NOTE blocks preserved in RawBlocks",
			input: "WEBVTT\n\n" +
				"STYLE\n" +
				"::cue { color: white; }\n\n" +
				"NOTE This is a note\n\n" +
				"NOTE\n" +
				"Multiline\nnote\n\n" +
				"00:00:00.000 --> 00:00:01.000\n" +
				"Text\n",
			check: func(t *testing.T, doc *subloom.Document) {
				t.Helper()
				is := assert.New(t)
				must := require.New(t)

				must.Len(doc.Header.RawBlocks, 3)
				is.Equal(subloom.HeaderBlock{Name: "STYLE", Content: "::cue { color: white; }"}, doc.Header.RawBlocks[0])
				is.Equal(subloom.HeaderBlock{Name: "NOTE", Content: "This is a note"}, doc.Header.RawBlocks[1])
				is.Equal(subloom.HeaderBlock{Name: "NOTE", Content: "Multiline\nnote"}, doc.Header.RawBlocks[2])
				must.Len(doc.Cues, 1)
			},
		},
		{
			name:    "missing WEBVTT header",
			input:   "00:00:01.000 --> 00:00:02.000\nHello\n",
			wantErr: ErrInvalidHeader,
		},
		{
			name:    "invalid WEBVTT header prefix",
			input:   "WEBVTTX\n\n00:00:01.000 --> 00:00:02.000\nHello\n",
			wantErr: ErrInvalidHeader,
		},
		{
			name:    "invalid timestamp format",
			input:   "WEBVTT\n\n00:00:01,000 --> 00:00:02.000\nHello\n",
			wantErr: ErrInvalidTimestamp,
		},
		{
			name:    "invalid cue without timing arrow",
			input:   "WEBVTT\n\ncue-1\nno timing here\n",
			wantErr: ErrInvalidCue,
		},
		{
			name:    "invalid cue with too many lines before timing",
			input:   "WEBVTT\n\nline1\nline2\n00:00:01.000 --> 00:00:02.000\nHello\n",
			wantErr: ErrInvalidCue,
		},
		{
			name:    "invalid timestamp minutes out of range",
			input:   "WEBVTT\n\n00:60:01.000 --> 00:61:02.000\nHello\n",
			wantErr: ErrInvalidTimestamp,
		},
		{
			name:    "invalid timestamp too few colon parts",
			input:   "WEBVTT\n\n01.000 --> 02.000\nHello\n",
			wantErr: ErrInvalidTimestamp,
		},
		{
			name: "header metadata lines before first blank line",
			input: "WEBVTT\nKind: captions\nLanguage: en\n\n" +
				"00:00:01.000 --> 00:00:02.000\nHello\n",
			check: func(t *testing.T, doc *subloom.Document) {
				t.Helper()
				is := assert.New(t)
				must := require.New(t)

				must.Len(doc.Cues, 1)
				is.Equal("Hello", doc.Cues[0].PlainText())
			},
		},
		{
			name: "REGION blocks and whitespace-only separator lines",
			input: "WEBVTT\n   \n" +
				"REGION\n" +
				"id:fred\n" +
				"width:40%\n" +
				"  \t  \n" +
				"00:00:01.000 --> 00:00:02.000 region:fred\n" +
				"Inside region\n",
			check: func(t *testing.T, doc *subloom.Document) {
				t.Helper()
				is := assert.New(t)
				must := require.New(t)

				must.Len(doc.Header.RawBlocks, 1)
				is.Equal(subloom.HeaderBlock{Name: "REGION", Content: "id:fred\nwidth:40%"}, doc.Header.RawBlocks[0])
				must.Len(doc.Cues, 1)
				is.Equal("region:fred", doc.Cues[0].Meta.Settings)
				is.Equal("Inside region", doc.Cues[0].PlainText())
			},
		},
		{
			name: "indented NOTE, legacy Region:, blank line inside STYLE CSS, and space-only line inside cue",
			input: "WEBVTT\n\n" +
				"\tNOTE indented comment\n\n" +
				"STYLE\n::cue(d) {\n  color: red;\n\n  background: black;\n}\n\n" +
				"Region: id=fred width=40% lines=3\n\n" +
				"\t00:01.000 --> 00:02.000\n \nHello\n\n" +
				"00:03.000 --> 00:04.000\nC\n",
			check: func(t *testing.T, doc *subloom.Document) {
				t.Helper()
				is := assert.New(t)
				must := require.New(t)

				must.Len(doc.Header.RawBlocks, 3)
				is.Equal("NOTE", doc.Header.RawBlocks[0].Name)
				is.Equal("indented comment", doc.Header.RawBlocks[0].Content)
				is.Equal("STYLE", doc.Header.RawBlocks[1].Name)
				is.Contains(doc.Header.RawBlocks[1].Content, "background: black;")
				is.Equal("Region", doc.Header.RawBlocks[2].Name)
				is.Equal("id=fred width=40% lines=3", doc.Header.RawBlocks[2].Content)
				must.Len(doc.Cues, 2)
				is.Equal(" \nHello", doc.Cues[0].PlainText())
				is.Equal("C", doc.Cues[1].PlainText())
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			doc, err := Decode(strings.NewReader(tc.input))
			if tc.wantErr != nil {
				must.Error(err)
				is.ErrorIs(err, tc.wantErr)
				return
			}

			must.NoError(err)
			must.NotNil(doc)
			tc.check(t, doc)
		})
	}

	t.Run("nil reader returns error without panicking", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		_, err := Decode(nil)
		must.ErrorIs(err, ErrInvalidCue)
	})
}

func TestEncode(t *testing.T) {
	t.Parallel()

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		var buf bytes.Buffer
		err := Encode(&buf, nil)
		is.ErrorIs(err, ErrNilDocument)
	})

	t.Run("nil writer returns error without panicking", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		err := Encode(nil, &subloom.Document{Format: subloom.FormatVTT})
		must.ErrorIs(err, ErrInvalidCue)
	})

	t.Run("round-trips REGION raw block", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		input := "WEBVTT\n\nREGION\nid:top\nwidth:50%\n\n00:00:01.000 --> 00:00:02.000 region:top\nHello\n"
		doc, err := Decode(strings.NewReader(input))
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(Encode(&buf, doc))
		is.Equal(input, buf.String())
	})

	t.Run("encodes header, raw blocks, styles, inline styles, settings, and skips comments", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		red := style.MustHex("#FF0000")
		blue := style.MustHex("#0000FF")

		l1 := subloom.NewLine("Hello")
		l1.ApplyStyle(style.Style{Color: &red, Bold: true})

		l2 := subloom.NewLine("World")
		l2.ApplyStyle(style.Style{Color: &red, Italic: true, Underline: true})

		l3 := subloom.NewLine("Blue")
		l3.ApplyStyle(style.Style{Color: &blue})

		commentLine := subloom.NewLine("Ignored")
		green := style.MustHex("#00FF00")
		commentLine.ApplyStyle(style.Style{Color: &green})

		doc := &subloom.Document{
			Format: subloom.FormatVTT,
			Header: subloom.Header{
				RawBlocks: []subloom.HeaderBlock{
					{Name: "NOTE", Content: "Generated subtitle"},
				},
			},
			Cues: []subloom.Cue{
				{
					Index:   1,
					Timing:  subloom.Timing{Start: time.Second, End: 2500 * time.Millisecond},
					Lines:   []subloom.Line{l1, l2},
					Meta:    subloom.CueMeta{ID: "c1", Settings: "align:start position:10%"},
					Comment: false,
				},
				{
					Index:   2,
					Timing:  subloom.Timing{Start: 3 * time.Second, End: 4 * time.Second},
					Lines:   []subloom.Line{commentLine},
					Comment: true,
				},
				{
					Index:  3,
					Timing: subloom.Timing{Start: 5 * time.Second, End: 6 * time.Second},
					Lines:  []subloom.Line{l3},
				},
			},
		}

		var buf bytes.Buffer
		must.NoError(Encode(&buf, doc))

		want := "WEBVTT\n\n" +
			"NOTE\nGenerated subtitle\n\n" +
			"STYLE\n.color_FF0000 { color: #FF0000; }\n.color_0000FF { color: #0000FF; }\n\n" +
			"c1\n00:00:01.000 --> 00:00:02.500 align:start position:10%\n" +
			"<c.color_FF0000><b>Hello</b></c>\n" +
			"<c.color_FF0000><i><u>World</u></i></c>\n\n" +
			"00:00:05.000 --> 00:00:06.000\n" +
			"<c.color_0000FF>Blue</c>\n"

		is.Equal(want, buf.String())
	})

	t.Run("Codec interface round-trip preserves inline tags", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var codec subloom.Codec = Codec{}
		input := "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n<v Alice><i>Hello</i></v>\n"

		doc, err := codec.Decode(strings.NewReader(input))
		must.NoError(err)

		var out bytes.Buffer
		must.NoError(codec.Encode(&out, doc))
		is.Equal(input, out.String())
	})

	t.Run("replaces existing inline color class when line style has Color", func(t *testing.T) {
		t.Parallel()

		yellow := style.MustHex("#FFD700")
		cases := []struct {
			name  string
			raw   string
			style style.Style
			want  string
		}{
			{
				name:  "simple color class replaced",
				raw:   `<c.color_00FF00>text</c>`,
				style: style.Style{Color: &yellow},
				want:  `<c.color_FFD700>text</c>`,
			},
			{
				name:  "nested italic preserved when color class stripped",
				raw:   `<c.color_00FF00><i>text</i></c>`,
				style: style.Style{Color: &yellow},
				want:  `<c.color_FFD700><i>text</i></c>`,
			},
			{
				name:  "non-color class preserved",
				raw:   `<c.shout>text</c>`,
				style: style.Style{Color: &yellow},
				want:  `<c.color_FFD700><c.shout>text</c></c>`,
			},
			{
				name:  "combined classes keep non-color class",
				raw:   `<c.bold.color_00FF00>text</c>`,
				style: style.Style{Color: &yellow},
				want:  `<c.color_FFD700><c.bold>text</c></c>`,
			},
			{
				name:  "bold without color preserves inline color class",
				raw:   `<c.color_00FF00>text</c>`,
				style: style.Style{Bold: true},
				want:  `<b><c.color_00FF00>text</c></b>`,
			},
			{
				name:  "multilingual RTL and CJK and emoji with existing color class",
				raw:   `<c.color_00FF00>` + "\u200Fسلام こんにちは 🔥</c>",
				style: style.Style{Color: &yellow},
				want:  `<c.color_FFD700>` + "\u200Fسلام こんにちは 🔥</c>",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				is := assert.New(t)
				must := require.New(t)

				line := subloom.NewSegmentedLine(ParseTags(tc.raw), false)
				line.ApplyStyle(tc.style)
				doc := &subloom.Document{
					Format: subloom.FormatVTT,
					Cues: []subloom.Cue{{
						Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
						Lines:  []subloom.Line{line},
					}},
				}

				var buf bytes.Buffer
				must.NoError(Encode(&buf, doc))
				is.Contains(buf.String(), tc.want+"\n")
			})
		}
	})
}
