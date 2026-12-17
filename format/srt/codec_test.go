package srt_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format/srt"
	"github.com/null3yte/subloom/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCodecFormat(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	var c subloom.Codec = srt.Codec{}
	is.Equal(subloom.FormatSRT, c.Format())
}

func TestDecode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    *subloom.Document
		wantErr error
	}{
		{
			name:  "empty input",
			input: "",
			want: &subloom.Document{
				Format: subloom.FormatSRT,
			},
		},
		{
			name:  "only BOM and blank lines",
			input: "\uFEFF\r\n\r\n\n",
			want: &subloom.Document{
				Format: subloom.FormatSRT,
			},
		},
		{
			name: "standard SRT with BOM CRLF and multiple blank lines",
			input: "\uFEFF1\r\n" +
				"00:00:01,250 --> 00:00:04,500\r\n" +
				"First line\r\n" +
				"<i>Second line</i>\r\n" +
				"\r\n\r\n" +
				"2\r\n" +
				"00:01:02.345   -->   00:01:05.000\r\n" +
				"Third line\r\n\r\n",
			want: &subloom.Document{
				Format: subloom.FormatSRT,
				Cues: []subloom.Cue{
					{
						Index: 1,
						Timing: subloom.Timing{
							Start: time.Second + 250*time.Millisecond,
							End:   4*time.Second + 500*time.Millisecond,
						},
						Lines: []subloom.Line{
							subloom.NewLine("First line"),
							subloom.NewSegmentedLine([]subloom.Segment{
								{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
								{Kind: subloom.SegmentText, Text: "Second line"},
								{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
							}, false),
						},
					},
					{
						Index: 2,
						Timing: subloom.Timing{
							Start: time.Minute + 2*time.Second + 345*time.Millisecond,
							End:   time.Minute + 5*time.Second,
						},
						Lines: []subloom.Line{
							subloom.NewLine("Third line"),
						},
					},
				},
			},
		},
		{
			name:  "classic CR-only line endings",
			input: "1\r00:00:01,000 --> 00:00:02,000\rHello CR\r\r2\r00:00:03,000 --> 00:00:04,000\rSecond CR\r",
			want: &subloom.Document{
				Format: subloom.FormatSRT,
				Cues: []subloom.Cue{
					{
						Index:  1,
						Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
						Lines:  []subloom.Line{subloom.NewLine("Hello CR")},
					},
					{
						Index:  2,
						Timing: subloom.Timing{Start: 3 * time.Second, End: 4 * time.Second},
						Lines:  []subloom.Line{subloom.NewLine("Second CR")},
					},
				},
			},
		},
		{
			name: "optional numeric cue index omitted",
			input: "00:00:00,500 --> 00:00:02,000\n" +
				"No index line\n",
			want: &subloom.Document{
				Format: subloom.FormatSRT,
				Cues: []subloom.Cue{
					{
						Index: 0,
						Timing: subloom.Timing{
							Start: 500 * time.Millisecond,
							End:   2 * time.Second,
						},
						Lines: []subloom.Line{
							subloom.NewLine("No index line"),
						},
					},
				},
			},
		},
		{
			name:    "invalid cue missing timing",
			input:   "1\njust text\n",
			wantErr: srt.ErrInvalidCue,
		},
		{
			name:    "invalid cue index only",
			input:   "1\n",
			wantErr: srt.ErrInvalidCue,
		},
		{
			name:    "invalid timestamp format",
			input:   "1\n00:00:01 --> 00:00:02,000\nHello\n",
			wantErr: srt.ErrInvalidTimestamp,
		},
		{
			name:    "invalid timestamp minutes out of range",
			input:   "1\n00:60:01,000 --> 00:61:02,000\nHello\n",
			wantErr: srt.ErrInvalidTimestamp,
		},
		{
			name:    "invalid timestamp missing end",
			input:   "1\n00:00:01,000 --> \nHello\n",
			wantErr: srt.ErrInvalidTimestamp,
		},
		{
			name:    "invalid timestamp non-numeric hours",
			input:   "1\naa:00:01,000 --> 00:00:02,000\nHello\n",
			wantErr: srt.ErrInvalidTimestamp,
		},
		{
			name:    "invalid timestamp short milliseconds",
			input:   "1\n00:00:01,00 --> 00:00:02,000\nHello\n",
			wantErr: srt.ErrInvalidTimestamp,
		},
		{
			name:    "invalid timestamp missing separator",
			input:   "1\n00:00:01000 --> 00:00:02,000\nHello\n",
			wantErr: srt.ErrInvalidTimestamp,
		},
		{
			name: "timing line with trailing settings",
			input: "1\n" +
				"00:00:01,000 --> 00:00:02,000 X1:10 Y1:20\n" +
				"Positioned\n",
			want: &subloom.Document{
				Format: subloom.FormatSRT,
				Cues: []subloom.Cue{
					{
						Index: 1,
						Timing: subloom.Timing{
							Start: time.Second,
							End:   2 * time.Second,
						},
						Lines: []subloom.Line{subloom.NewLine("Positioned")},
						Meta:  subloom.CueMeta{Settings: "X1:10 Y1:20"},
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			got, err := srt.Decode(strings.NewReader(tc.input))
			if tc.wantErr != nil {
				must.ErrorIs(err, tc.wantErr)
				return
			}

			must.NoError(err)
			is.Equal(tc.want, got)

			gotCodec, err := (srt.Codec{}).Decode(strings.NewReader(tc.input))
			must.NoError(err)
			is.Equal(tc.want, gotCodec)
		})
	}

	t.Run("nil reader", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		_, err := srt.Decode(nil)
		must.ErrorIs(err, srt.ErrInvalidCue)
	})
}

func TestEncode(t *testing.T) {
	t.Parallel()

	red := style.MustHex("#FF0000")

	styledLine := func(text string, s style.Style) subloom.Line {
		l := subloom.NewLine(text)
		l.ApplyStyle(s)
		return l
	}

	tests := []struct {
		name    string
		doc     *subloom.Document
		want    string
		wantErr error
	}{
		{
			name:    "nil document",
			doc:     nil,
			wantErr: srt.ErrNilDocument,
		},
		{
			name: "empty document",
			doc:  &subloom.Document{Format: subloom.FormatSRT},
			want: "",
		},
		{
			name: "sequential numbering, comment skipping, and line styles",
			doc: &subloom.Document{
				Format: subloom.FormatSRT,
				Cues: []subloom.Cue{
					{
						Index:   0,
						Comment: true,
						Timing: subloom.Timing{
							Start: time.Second,
							End:   2 * time.Second,
						},
						Lines: []subloom.Line{subloom.NewLine("Ignored comment")},
					},
					{
						Index: 0,
						Timing: subloom.Timing{
							Start: time.Second + 50*time.Millisecond,
							End:   4*time.Second + 200*time.Millisecond,
						},
						Lines: []subloom.Line{
							styledLine("Styled", style.Style{
								Color:     &red,
								Bold:      true,
								Italic:    true,
								Underline: true,
								Strike:    true,
							}),
						},
					},
					{
						Index: 42,
						Timing: subloom.Timing{
							Start: time.Hour + 2*time.Minute + 3*time.Second + 4*time.Millisecond,
							End:   time.Hour + 2*time.Minute + 5*time.Second,
						},
						Lines: []subloom.Line{
							subloom.NewLine("Preserved index"),
							subloom.NewSegmentedLine([]subloom.Segment{
								{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
								{Kind: subloom.SegmentText, Text: "Second line"},
								{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
							}, false),
						},
					},
				},
			},
			want: "1\n" +
				"00:00:01,050 --> 00:00:04,200\n" +
				`<font color="#FF0000"><b><i><u><s>Styled</s></u></i></b></font>` + "\n\n" +
				"42\n" +
				"01:02:03,004 --> 01:02:05,000\n" +
				"Preserved index\n" +
				"<i>Second line</i>\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			var buf bytes.Buffer
			err := srt.Encode(&buf, tc.doc)
			if tc.wantErr != nil {
				must.ErrorIs(err, tc.wantErr)
				return
			}

			must.NoError(err)
			is.Equal(tc.want, buf.String())

			// Verify Codec method matches package-level helper.
			var buf2 bytes.Buffer
			must.NoError((srt.Codec{}).Encode(&buf2, tc.doc))
			is.Equal(tc.want, buf2.String())
		})
	}

	t.Run("nil writer", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		err := srt.Encode(nil, &subloom.Document{Format: subloom.FormatSRT})
		must.ErrorIs(err, srt.ErrInvalidCue)
	})

	t.Run("replaces existing inline font color when line style has Color", func(t *testing.T) {
		t.Parallel()

		yellow := style.MustHex("#FFD700")
		cases := []struct {
			name  string
			raw   string
			style style.Style
			want  string
		}{
			{
				name:  "simple font color replaced",
				raw:   `<font color="#00FF00">text</font>`,
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700">text</font>`,
			},
			{
				name:  "nested italic preserved when font color stripped",
				raw:   `<font color="#00FF00"><i>text</i></font>`,
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700"><i>text</i></font>`,
			},
			{
				name:  "non-color font attribute preserved",
				raw:   `<font face="Arial" color="#00FF00">text</font>`,
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700"><font face="Arial">text</font></font>`,
			},
			{
				name:  "bold without color preserves inline font color",
				raw:   `<font color="#00FF00">text</font>`,
				style: style.Style{Bold: true},
				want:  `<b><font color="#00FF00">text</font></b>`,
			},
			{
				name:  "uppercase FONT tag with single quotes replaced",
				raw:   `<FONT COLOR='#00FF00'>text</FONT>`,
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700">text</font>`,
			},
			{
				name:  "unquoted font color replaced",
				raw:   `<font color=green>text</font>`,
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700">text</font>`,
			},
			{
				name:  "multiple font color spans stripped",
				raw:   `<font color="#00FF00">first</font> <font color="#0000FF">second</font>`,
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700">first second</font>`,
			},
			{
				name:  "unclosed font color tag stripped safely",
				raw:   `<font color="#00FF00">text`,
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700">text</font>`,
			},
			{
				name:  "multilingual RTL and CJK and emoji with existing color",
				raw:   `<font color="#00FF00">` + "\u200Fسلام こんにちは 🔥</font>",
				style: style.Style{Color: &yellow},
				want:  `<font color="#FFD700">` + "\u200Fسلام こんにちは 🔥</font>",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				is := assert.New(t)
				must := require.New(t)

				line := subloom.NewSegmentedLine(srt.TokenizeTags(tc.raw), false)
				line.ApplyStyle(tc.style)
				doc := &subloom.Document{
					Format: subloom.FormatSRT,
					Cues: []subloom.Cue{{
						Index:  1,
						Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
						Lines:  []subloom.Line{line},
					}},
				}

				var buf bytes.Buffer
				must.NoError(srt.Encode(&buf, doc))
				is.Equal("1\n00:00:01,000 --> 00:00:02,000\n"+tc.want+"\n", buf.String())
			})
		}
	})
}
