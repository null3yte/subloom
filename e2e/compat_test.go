package e2e_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/format/ass"
	"github.com/null3yte/subloom/format/srt"
	"github.com/null3yte/subloom/format/vtt"
	"github.com/null3yte/subloom/preset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestE2E_GoParserCompat validates subloom codecs and pipelines against real-world
// fixtures and edge cases adapted from go-astisub and martinlindhe/subtitles.
func TestE2E_GoParserCompat(t *testing.T) {
	t.Parallel()

	t.Run("SRT cases from go-astisub and subtitles", func(t *testing.T) {
		t.Parallel()

		t.Run("styled multi-line, nested, unterminated tags, and no EOF newline", func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			input := "1\n00:00:17,985 --> 00:00:20,521\n<font color=\"#00ff00\"><b>[instrumental music]</b></font>\n\n" +
				"2\n00:00:47,115 --> 00:00:48,282\n<font color=\"#ff00ff\">[ticks]</font>\n\n" +
				"3\n00:00:58,192 --> 00:00:59,727\n<font color=\"#00ff00\">[instrumental music]</font>\n\n" +
				"4\n00:01:01,662 --> 00:01:03,063\n<b><u>[dog barking]</u></b>\n\n" +
				"5\n00:01:26,787 --> 00:01:29,523\n[beeping]\n\n" +
				"6\n00:01:29,590 --> 00:01:31,992\n[automated]\n<i>'The time is 7:35.'</i>\n\n" +
				"7\n00:08:00,000 --> 00:09:00,000\n<i>Test with multi line italics\nTerminated on the next line</i>\n\n" +
				"8\n00:09:00,000 --> 00:10:00,000\n<i>Unterminated styles\n\n" +
				"9\n00:10:00,000 --> 00:11:00,000\nDo no fall to the next item\n\n" +
				"10\n00:12:00,000 --> 00:13:00,000\n<i>x</i>^3 * <i>x</i> = 100"

			doc, err := format.Decode(strings.NewReader(input), subloom.FormatSRT)
			must.NoError(err)
			must.Len(doc.Cues, 10)

			is.Equal("[instrumental music]", doc.Cues[0].PlainText())
			is.Equal("[automated]\n'The time is 7:35.'", doc.Cues[5].PlainText())
			is.Equal("Test with multi line italics\nTerminated on the next line", doc.Cues[6].PlainText())
			is.Equal("Unterminated styles", doc.Cues[7].PlainText())
			is.Equal("Do no fall to the next item", doc.Cues[8].PlainText())
			is.Equal("x^3 * x = 100", doc.Cues[9].PlainText())

			// Running RemoveBracketed + Renumber strips SDH cues 1..5 and "[automated]" on cue 6.
			woven, err := subloom.New(preset.RemoveBracketed(), preset.Renumber()).Weave(t.Context(), doc)
			must.NoError(err)
			must.Len(woven.Cues, 5)
			is.Equal("'The time is 7:35.'", woven.Cues[0].PlainText())

			var buf bytes.Buffer
			must.NoError(format.Encode(&buf, doc, subloom.FormatSRT))
			is.Contains(buf.String(), "<i>x</i>^3 * <i>x</i> = 100")
		})

		t.Run("inline ASS-style braces, no-space arrows, trailing tabs, arrows in text, and CR-only", func(t *testing.T) {
			t.Parallel()

			cases := []struct {
				name      string
				input     string
				wantCues  int
				wantFirst string
			}{
				{
					name: "ASS override tags and curly braces in SRT",
					input: "1\n00:00:01,000 --> 00:00:02,000\n{\\an8}A sign at the top\n\n" +
						"2\n00:00:03,000 --> 00:00:04,000\n{\\an1}A sign at the {\\i1}bottom left\n\n" +
						"3\n00:00:07,000 --> 00:00:08,000\nCurly {braces} are not tags\n",
					wantCues:  3,
					wantFirst: "{\\an8}A sign at the top",
				},
				{
					name:      "tab-indented cues and no spaces around arrow",
					input:     "\n\t1\n\t00:00:01.876-->00:00:03.390\n\tDuration without enclosing space\n\t\t\t\n",
					wantCues:  1,
					wantFirst: "\tDuration without enclosing space",
				},
				{
					name:      "space preserved between adjacent tags",
					input:     "1\n00:00:01,000 --> 00:00:02,000\n<b>a</b> <i>b</i>\n",
					wantCues:  1,
					wantFirst: "a b",
				},
				{
					name:      "arrow inside cue text",
					input:     "1\n00:00:01,000 --> 00:00:02,000\nA --> B\n\n2\n00:00:03,000 --> 00:00:04,000\nhi\n",
					wantCues:  2,
					wantFirst: "A --> B",
				},
				{
					name:      "Mac CR-only with smart quote and dot timestamps",
					input:     "1\r00:00:00.000 --> 00:00:03.766\rDid one of the last stories\r\r2\r00:00:03.767 --> 00:00:10.732\rThat's true. You don’t often find 632\r",
					wantCues:  2,
					wantFirst: "Did one of the last stories",
				},
				{
					name:      "1-digit hours, Swedish characters, and inline dash dialogue",
					input:     "1\n0:55:40,920 --> 0:55:44,760\nJag vill ha tillbaka den här sen.\n\n2\n0:55:46,800 --> 0:55:50,800\n-God natt.\n-Kom nu. - God natt.\n",
					wantCues:  2,
					wantFirst: "Jag vill ha tillbaka den här sen.",
				},
				{
					name:      "HTML entities preserved verbatim in SRT",
					input:     "1\n00:00:00,331 --> 00:00:03,750\nThe man in black, &nbsp;\n&amp; &lt; worlds.\n",
					wantCues:  1,
					wantFirst: "The man in black, &nbsp;\n&amp; &lt; worlds.",
				},
				{
					name:      "empty cue skipped by RemoveEmptyCues",
					input:     "1\n00:00:04,630 --> 00:00:06,018\nGo ninja!\n\n2\n00:00:10,000 --> 00:00:11,000\n\n\n3\n00:01:09,630 --> 00:01:11,005\nNo ninja!\n",
					wantCues:  3,
					wantFirst: "Go ninja!",
				},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					is := assert.New(t)
					must := require.New(t)

					doc, err := format.Decode(strings.NewReader(tc.input), subloom.FormatSRT)
					must.NoError(err)
					must.Len(doc.Cues, tc.wantCues)
					is.Equal(tc.wantFirst, doc.Cues[0].PlainText())

					var buf bytes.Buffer
					must.NoError(format.Encode(&buf, doc, subloom.FormatSRT))
					redecoded, err := format.Decode(&buf, subloom.FormatSRT)
					must.NoError(err)
					is.Len(redecoded.Cues, tc.wantCues)
				})
			}
		})

		t.Run("strict SRT rejections on UTF-16 and non-standard short/blank-split cues", func(t *testing.T) {
			t.Parallel()

			cases := []struct {
				name    string
				input   []byte
				wantErr error
			}{
				{
					name:    "UTF-16 LE BOM from go-astisub example-in-non-utf8.srt",
					input:   []byte{0xff, 0xfe, '1', 0, '\n', 0, '0', 0, '0', 0, ':', 0, '0', 0, '1', 0},
					wantErr: srt.ErrInvalidCue,
				},
				{
					name:    "UTF-16 BE BOM from martinlindhe subtitles",
					input:   []byte{0xfe, 0xff, 0, '1', 0, '\r', 0, '\n'},
					wantErr: srt.ErrInvalidCue,
				},
				{
					name:    "missing milliseconds in SRT timestamp",
					input:   []byte("1\n00:01:39 --> 00:01:41,040\n(deep rumbling)\n"),
					wantErr: srt.ErrInvalidTimestamp,
				},
				{
					name:    "2-digit milliseconds in SRT timestamp",
					input:   []byte("1\n00:14:52.00 --> 00:14:57,500\nGo ninja!\n"),
					wantErr: srt.ErrInvalidTimestamp,
				},
				{
					name:    "blank line splitting cue body in SRT",
					input:   []byte("1\n00:00:01,000 --> 00:00:02,000\nA\n\nB\n"),
					wantErr: srt.ErrInvalidCue,
				},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					must := require.New(t)

					_, err := format.Decode(bytes.NewReader(tc.input), subloom.FormatSRT)
					must.ErrorIs(err, tc.wantErr)
				})
			}
		})
	})

	t.Run("WebVTT cases from go-astisub and subtitles", func(t *testing.T) {
		t.Parallel()

		t.Run("voice tags, timestamp maps, block keywords in cue text, CSS blank lines, legacy Region, and space-only cue lines", func(t *testing.T) {
			t.Parallel()

			cases := []struct {
				name     string
				input    string
				wantCues int
				check    func(t *testing.T, doc *subloom.Document)
			}{
				{
					name: "tab-indented NOTE and voice tags including mismatched close tag",
					input: "WEBVTT\n\n\tNOTE this a example with voicename\n\n" +
						"\t1\n\t00:02:34.000 --> 00:02:35.000\n\t<v.first.local Roger Bingham>I'm the first speaker\n\n" +
						"\t2\n\t00:02:34.000 --> 00:02:35.000\n\t<v Bingham>I'm the second speaker\n\n" +
						"\t3\n\t00:00:04.000 --> 00:00:08.000\n\t<v Lee>What are you doing here?</v>\n\n" +
						"\t4\n\t00:00:04.000 --> 00:00:08.000\n\t<v Bob>Incorrect tag?</vi>\n",
					wantCues: 4,
					check: func(t *testing.T, doc *subloom.Document) {
						t.Helper()
						is := assert.New(t)
						is.Len(doc.Header.RawBlocks, 1)
						is.Equal("I'm the first speaker", strings.TrimSpace(doc.Cues[0].PlainText()))
						is.Equal("Incorrect tag?", strings.TrimSpace(doc.Cues[3].PlainText()))
					},
				},
				{
					name: "X-TIMESTAMP-MAP header and MM:SS.mmm timestamps",
					input: "WEBVTT\n\tX-TIMESTAMP-MAP=MPEGTS:180000, LOCAL:00:00:00.000\n\n" +
						"\t00:00.933 --> 00:02.366\n\t♪ ♪\n\n" +
						"\t00:02.400 --> 00:03.633\n\tEvening.\n",
					wantCues: 2,
					check: func(t *testing.T, doc *subloom.Document) {
						t.Helper()
						is := assert.New(t)
						is.Equal(933*time.Millisecond, doc.Cues[0].Timing.Start)
						is.Equal(3633*time.Millisecond, doc.Cues[1].Timing.End)
					},
				},
				{
					name: "VTT inline tags, timestamp tag, custom tag, and neighbour tags",
					input: "WEBVTT\n\n" +
						"00:01:00.000 --> 00:02:00.000\n<u><i>Italic with underline text</i></u> some extra\n\n" +
						"00:02:00.000 --> 00:03:00.000\n<lang en>English here</lang> <c.yellow.bg_blue>Yellow</c>\n\n" +
						"00:04:00.000 --> 00:05:00.000\n<customed_tag.class1.class2>Text here</customed_tag>\n\n" +
						"00:06:00.000 --> 00:07:00.000\nText with a <00:06:30.000>timestamp in the middle\n\n" +
						"00:08:00.000 --> 00:09:00.000\n<c.red>a</c><c.blue>b</c>\n",
					wantCues: 5,
					check: func(t *testing.T, doc *subloom.Document) {
						t.Helper()
						is := assert.New(t)
						is.Equal("Italic with underline text some extra", doc.Cues[0].PlainText())
						is.Equal("Text with a <00:06:30.000>timestamp in the middle", doc.Cues[3].PlainText())
						is.Equal("ab", doc.Cues[4].PlainText())
					},
				},
				{
					name: "block keywords inside cue text stay literal",
					input: "WEBVTT\n\n" +
						"1\n00:01:00.000 --> 00:02:00.000\nREGION\nSpeaker: hi\n\n" +
						"2\n00:02:00.000 --> 00:03:00.000\nRegion: hi\n\n" +
						"3\n00:03:00.000 --> 00:04:00.000\nSTYLE\n\n" +
						"4\n00:04:00.000 --> 00:05:00.000\nNOTE something\n\n" +
						"5\n00:05:00.000 --> 00:06:00.000\nX-TIMESTAMP-MAP=LOCAL:00:00:00.000,MPEGTS:0\n",
					wantCues: 5,
					check: func(t *testing.T, doc *subloom.Document) {
						t.Helper()
						is := assert.New(t)
						is.Empty(doc.Header.RawBlocks)
						is.Equal("REGION\nSpeaker: hi", doc.Cues[0].PlainText())
						is.Equal("Region: hi", doc.Cues[1].PlainText())
						is.Equal("STYLE", doc.Cues[2].PlainText())
						is.Equal("NOTE something", doc.Cues[3].PlainText())
						is.Equal("X-TIMESTAMP-MAP=LOCAL:00:00:00.000,MPEGTS:0", doc.Cues[4].PlainText())
					},
				},
				{
					name: "STYLE blank line inside CSS braces, legacy Region: lines, and tab-separated REGION",
					input: "WEBVTT\n\n" +
						"STYLE\n::cue(d) {\n  color: red;\n\n  background-image: linear-gradient(to bottom, dimgray, lightgray);\n}\n\n" +
						"Region: id=fred width=40% lines=3\nRegion: id=bill width=40% lines=3\n\n" +
						"REGION\nid:top\tlines:3\n\n" +
						"00:01.000 --> 00:02.000\n \nHello\n\n" +
						"00:03.000-->00:04.000\talign:middle\nNo-space arrow\n",
					wantCues: 2,
					check: func(t *testing.T, doc *subloom.Document) {
						t.Helper()
						is := assert.New(t)
						is.Len(doc.Header.RawBlocks, 3)
						is.Equal(" \nHello", doc.Cues[0].PlainText())
						is.Equal("align:middle", doc.Cues[1].Meta.Settings)
						is.Equal("No-space arrow", doc.Cues[1].PlainText())
					},
				},
				{
					name:     "Mac CR-only VTT",
					input:    "WEBVTT\r\r1\r00:00:00.000 --> 00:00:03.766\rLine one\r\r2\r00:00:03.767 --> 00:00:10.732\rLine two\r",
					wantCues: 2,
					check: func(t *testing.T, doc *subloom.Document) {
						t.Helper()
						is := assert.New(t)
						is.Equal("Line one", doc.Cues[0].PlainText())
						is.Equal("Line two", doc.Cues[1].PlainText())
					},
				},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					must := require.New(t)

					doc, err := format.Decode(strings.NewReader(tc.input), subloom.FormatVTT)
					must.NoError(err)
					must.Len(doc.Cues, tc.wantCues)
					tc.check(t, doc)

					var buf bytes.Buffer
					must.NoError(format.Encode(&buf, doc, subloom.FormatVTT))
					redecoded, err := format.Decode(&buf, subloom.FormatVTT)
					must.NoError(err)
					must.Len(redecoded.Cues, tc.wantCues)
				})
			}
		})

		t.Run("broken VTT and UTF-16 LE VTT fail cleanly", func(t *testing.T) {
			t.Parallel()

			for _, tc := range []struct {
				name  string
				input []byte
			}{
				{name: "broken-1-in.vtt", input: []byte(" \nBROKENVTT\n")},
				{name: "UTF-16 LE BOM VTT", input: []byte{0xff, 0xfe, 'W', 0, 'E', 0, 'B', 0, 'V', 0, 'T', 0, 'T', 0}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					must := require.New(t)

					_, err := format.Decode(bytes.NewReader(tc.input), subloom.FormatVTT)
					must.ErrorIs(err, vtt.ErrInvalidHeader)
				})
			}
		})
	})

	t.Run("ASS and SSA cases from go-astisub and subtitles", func(t *testing.T) {
		t.Parallel()

		t.Run("go-astisub example-in.ssa with unknown sections, unrecognized lines, star style, and zero-padded margins", func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			input := strings.Join([]string{
				"[Script Info]",
				"; Comment 1",
				"; Comment 2",
				"Title: SSA test",
				"Original Script: asticode",
				"Not understood line",
				"ScriptType: v4.00",
				"Timer: 100,0000",
				"",
				"[Unknown]",
				"Unknown",
				"",
				"[V4 Styles]",
				"Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, TertiaryColour, BackColour, Bold, Italic, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, AlphaLevel, Encoding",
				"Style: 1,f1,4,65535,65535,65535,-2147483640,-1,0,7,1,4,7,1,4,7,0.1,0",
				"Not understood line",
				"Style: 3,f3,6,&H00B4FCFC,&H00B4FCFC,&H00000008,&H00000008,0,0,9,3,6,9,3,6,9,0.3,2",
				"",
				"[Events]",
				"Format: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
				`Dialogue: Marked=0,0:01:39.00,0:01:41.04,1,Cher,1234,2345,3456,test,{\pos(400,570)}(deep rumbling)`,
				`Dialogue: Marked=1,0:02:04.08,0:02:07.12,2,autre,0000,0000,0000,,MAN:\nHow did we end up here?`,
				`Dialogue: Marked=1,0:02:12.16,0:02:15.20,*3,autre,0000,0000,0000,,This place is horrible.`,
				`Not understood line`,
				`Dialogue: Marked=1,0:02:28.32,0:02:31.36,2,autre,0000,0000,0000,,We don't belong\Nin this shithole.`,
			}, "\n")

			doc, err := format.Decode(strings.NewReader(input), subloom.FormatSSA)
			must.NoError(err)
			is.Equal([]subloom.HeaderBlock{{Name: "Unknown", Content: "Unknown"}}, doc.Header.RawBlocks)
			must.Len(doc.Cues, 4)

			is.Equal("Cher", doc.Cues[0].Meta.Name)
			is.Equal("test", doc.Cues[0].Meta.Effect)
			is.Equal(1234, doc.Cues[0].Meta.MarginL)
			is.Equal("(deep rumbling)", doc.Cues[0].PlainText())
			is.Equal("*3", doc.Cues[2].Meta.Style)
			is.Equal("We don't belong\nin this shithole.", doc.Cues[3].PlainText())

			var buf bytes.Buffer
			must.NoError(format.Encode(&buf, doc, subloom.FormatSSA))
			redecoded, err := format.Decode(&buf, subloom.FormatSSA)
			must.NoError(err)
			must.Len(redecoded.Cues, 4)
			is.Equal("*3", redecoded.Cues[2].Meta.Style)
		})

		t.Run("mid-line SSA effect and inline style spacing preserved", func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			input := "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
				`Dialogue: 0,0:00:01.00,0:00:03.50,Default,,0,0,0,,First item{\pos(400,570)}Second item` + "\n" +
				`Dialogue: 0,0:00:04.00,0:00:06.50,Default,,0,0,0,,Hello {\i1}world{\i0}!` + "\n"

			doc, err := format.Decode(strings.NewReader(input), subloom.FormatASS)
			must.NoError(err)
			must.Len(doc.Cues, 2)
			is.Equal("First itemSecond item", doc.Cues[0].PlainText())
			is.Equal("Hello world!", doc.Cues[1].PlainText())

			var buf bytes.Buffer
			must.NoError(format.Encode(&buf, doc, subloom.FormatASS))
			is.Contains(buf.String(), `,First item{\pos(400,570)}Second item`)
			is.Contains(buf.String(), `,Hello {\i1}world{\i0}!`)
		})

		t.Run("3-digit fractional seconds in SSA rejected per ASS centisecond spec", func(t *testing.T) {
			t.Parallel()
			must := require.New(t)

			input := "[Events]\nFormat: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
				"Dialogue: Marked=0,00:00:00.00,00:00:03.766,1,Cher,0,0,0,,Three digits\n"

			_, err := format.Decode(strings.NewReader(input), subloom.FormatSSA)
			must.ErrorIs(err, ass.ErrInvalidTimestamp)
		})
	})
}
