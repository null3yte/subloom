package e2e_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/format/ass"
	"github.com/null3yte/subloom/format/srt"
	"github.com/null3yte/subloom/format/vtt"
	"github.com/null3yte/subloom/match"
	"github.com/null3yte/subloom/preset"
	"github.com/null3yte/subloom/style"
	"github.com/null3yte/subloom/tags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestE2E_CorruptedFiles(t *testing.T) {
	t.Parallel()

	t.Run("corrupted and wrong-format files fail cleanly without panicking", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name    string
			ext     string
			content []byte
			wantErr error
		}{
			{
				name:    "binary PNG payload with .srt extension",
				ext:     ".srt",
				content: []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00"),
				wantErr: srt.ErrInvalidCue,
			},
			{
				name:    "binary PNG payload with .vtt extension",
				ext:     ".vtt",
				content: []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00"),
				wantErr: vtt.ErrInvalidHeader,
			},
			{
				name:    "binary payload with .ass extension",
				ext:     ".ass",
				content: []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"),
				wantErr: ass.ErrInvalidEvent,
			},
			{
				name:    "plain text garbage with .ssa extension",
				ext:     ".ssa",
				content: []byte("just some random text\nnot a subtitle file\n"),
				wantErr: ass.ErrInvalidEvent,
			},
			{
				name:    "SRT content mistakenly saved as .vtt",
				ext:     ".vtt",
				content: []byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n"),
				wantErr: vtt.ErrInvalidHeader,
			},
			{
				name:    "SRT content mistakenly saved as .ass",
				ext:     ".ass",
				content: []byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n"),
				wantErr: ass.ErrInvalidEvent,
			},
			{
				name:    "VTT content mistakenly saved as .srt",
				ext:     ".srt",
				content: []byte("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello\n"),
				wantErr: srt.ErrInvalidCue,
			},
			{
				name:    "truncated SRT cue index only",
				ext:     ".srt",
				content: []byte("1\n00:00:01,000 --> 00:00:02,000\nOk\n\n2\n"),
				wantErr: srt.ErrInvalidCue,
			},
			{
				name:    "SRT cue missing end timestamp",
				ext:     ".srt",
				content: []byte("1\n00:00:01,000 --> \nText\n"),
				wantErr: srt.ErrInvalidTimestamp,
			},
			{
				name:    "SRT cue with out-of-range minutes",
				ext:     ".srt",
				content: []byte("1\n00:75:01,000 --> 00:76:02,000\nText\n"),
				wantErr: srt.ErrInvalidTimestamp,
			},
			{
				name:    "SRT cue with 2-digit milliseconds",
				ext:     ".srt",
				content: []byte("1\n00:00:01,50 --> 00:00:02,000\nText\n"),
				wantErr: srt.ErrInvalidTimestamp,
			},
			{
				name:    "VTT with WEBVTTX invalid magic header",
				ext:     ".vtt",
				content: []byte("WEBVTTX\n\n00:00:01.000 --> 00:00:02.000\nHello\n"),
				wantErr: vtt.ErrInvalidHeader,
			},
			{
				name:    "VTT with SRT comma timestamp",
				ext:     ".vtt",
				content: []byte("WEBVTT\n\n00:00:01,000 --> 00:00:02.000\nHello\n"),
				wantErr: vtt.ErrInvalidTimestamp,
			},
			{
				name:    "VTT with single-digit hour timestamp",
				ext:     ".vtt",
				content: []byte("WEBVTT\n\n0:00:01.000 --> 0:00:02.000\nHello\n"),
				wantErr: vtt.ErrInvalidTimestamp,
			},
			{
				name:    "VTT block with too many lines before timing",
				ext:     ".vtt",
				content: []byte("WEBVTT\n\nid-line\nextra-line\n00:00:01.000 --> 00:00:02.000\nHello\n"),
				wantErr: vtt.ErrInvalidCue,
			},
			{
				name:    "ASS truncated dialogue event",
				ext:     ".ass",
				content: []byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00\n"),
				wantErr: ass.ErrInvalidEvent,
			},
			{
				name:    "ASS non-numeric layer field",
				ext:     ".ass",
				content: []byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: abc,0:00:01.00,0:00:02.00,Default,,0,0,0,,Hi\n"),
				wantErr: ass.ErrInvalidEvent,
			},
			{
				name:    "ASS invalid timestamp centiseconds",
				ext:     ".ass",
				content: []byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.999,Default,,0,0,0,,Hi\n"),
				wantErr: ass.ErrInvalidTimestamp,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				is := assert.New(t)
				must := require.New(t)

				path := filepath.Join(t.TempDir(), "corrupt"+tc.ext)
				must.NoError(os.WriteFile(path, tc.content, 0o600))

				doc, err := format.DecodeFile(path)
				must.Error(err)
				must.ErrorIs(err, tc.wantErr)
				is.Nil(doc)
			})
		}
	})

	t.Run("file I/O, nil inputs, and pipeline error contracts", func(t *testing.T) {
		t.Parallel()

		t.Run("DecodeFile on missing file and unsupported extension", func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			missingPath := filepath.Join(t.TempDir(), "does_not_exist.srt")
			doc, err := format.DecodeFile(missingPath)
			must.ErrorIs(err, os.ErrNotExist)
			is.Nil(doc)

			unsupportedPath := filepath.Join(t.TempDir(), "notes.txt")
			must.NoError(os.WriteFile(unsupportedPath, []byte("hello"), 0o600))
			doc, err = format.DecodeFile(unsupportedPath)
			must.ErrorIs(err, format.ErrUnsupportedFormat)
			is.Nil(doc)
		})

		t.Run("EncodeFile with nil doc does not create file and unsupported extension fails", func(t *testing.T) {
			t.Parallel()
			must := require.New(t)

			nilPath := filepath.Join(t.TempDir(), "nil.srt")
			err := format.EncodeFile(nilPath, nil)
			must.ErrorIs(err, format.ErrNilDocument)
			_, statErr := os.Stat(nilPath)
			must.ErrorIs(statErr, os.ErrNotExist)

			badExtPath := filepath.Join(t.TempDir(), "out.sub")
			err = format.EncodeFile(badExtPath, &subloom.Document{})
			must.ErrorIs(err, format.ErrUnsupportedFormat)
		})

		t.Run("all codecs reject nil reader and nil writer without panicking", func(t *testing.T) {
			t.Parallel()
			must := require.New(t)

			for _, f := range []subloom.Format{subloom.FormatSRT, subloom.FormatVTT, subloom.FormatASS, subloom.FormatSSA} {
				codec, err := format.CodecFor(f)
				must.NoError(err)

				_, err = codec.Decode(nil)
				must.Error(err)

				err = codec.Encode(nil, &subloom.Document{Format: f})
				must.Error(err)
			}
		})

		t.Run("Loom Weave rejects nil doc, nil rule, and cancelled context", func(t *testing.T) {
			t.Parallel()
			must := require.New(t)

			doc := &subloom.Document{
				Format: subloom.FormatSRT,
				Cues:   []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("hi")}}},
			}

			_, err := subloom.New().Weave(t.Context(), nil)
			must.ErrorIs(err, subloom.ErrNilDocument)

			_, err = subloom.New(nil).Weave(t.Context(), doc)
			must.ErrorIs(err, subloom.ErrNilRule)

			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			_, err = subloom.New(preset.CleanWhitespace()).Weave(ctx, doc)
			must.ErrorIs(err, context.Canceled)
		})
	})
}

func TestE2E_NonStandardFiles(t *testing.T) {
	t.Parallel()

	t.Run("non-standard SRT with missing/unordered indices, dot timestamps, >99h, empty cue, and quirky tags", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		rawBytes, err := os.ReadFile("testdata/nonstandard.srt")
		must.NoError(err)

		// Prepend UTF-8 BOM and convert to CRLF, and verify CR-only produces identical parsed cues.
		plainSRT := strings.TrimPrefix(normalizeEOL(string(rawBytes)), "\uFEFF")
		bomCRLF := "\xEF\xBB\xBF" + strings.ReplaceAll(plainSRT, "\n", "\r\n")
		crOnly := strings.ReplaceAll(plainSRT, "\n", "\r")

		docCRLF, err := format.Decode(strings.NewReader(bomCRLF), subloom.FormatSRT)
		must.NoError(err)
		docCR, err := format.Decode(strings.NewReader(crOnly), subloom.FormatSRT)
		must.NoError(err)
		is.Equal(docCRLF, docCR)

		must.Len(docCRLF.Cues, 5)
		// Cue 2 had no numeric index.
		is.Equal(0, docCRLF.Cues[1].Index)
		// Cue 1 preserved trailing settings.
		is.Equal("X1:10 Y1:20", docCRLF.Cues[0].Meta.Settings)
		// Cue 2 preserved "-->" inside dialogue text.
		is.Equal("Go --> Home", docCRLF.Cues[1].PlainText())
		// Cue 3 is an empty zero-duration cue with padded index 7.
		is.Equal(7, docCRLF.Cues[2].Index)
		is.Empty(docCRLF.Cues[2].Lines)
		// Cue 4 has 102 hours and unsupported HTML + literal angle brackets.
		is.Equal(102*time.Hour+15*time.Minute+30*time.Second, docCRLF.Cues[3].Timing.Start)
		is.Equal("x < y & a > b <br> unclosed", docCRLF.Cues[3].PlainText())

		// Run real-world normalization pipeline over non-standard SRT.
		gold := style.MustHex("#FFD700")
		woven, err := subloom.New(
			preset.RemoveEmptyCues(),
			preset.CleanWhitespace(),
			preset.Renumber(),
			subloom.OnCues().ForLines(match.Contains("Go --> Home")).Do(subloom.Color(gold)),
		).Weave(t.Context(), docCRLF)
		must.NoError(err)
		must.Len(woven.Cues, 4)

		var out bytes.Buffer
		must.NoError(format.Encode(&out, woven, subloom.FormatSRT))
		encoded := normalizeEOL(out.String())

		// Font color replaced while keeping face="Arial" and original FONT tag casing.
		is.Contains(encoded, `<font color="#FFD700"><FONT face="Arial">Go --> Home</FONT></font>`)
		is.NotContains(encoded, `#00FF00`)
		is.Contains(encoded, "102:15:30,000 --> 102:15:35,500")

		redecoded, err := format.Decode(strings.NewReader(encoded), subloom.FormatSRT)
		must.NoError(err)
		must.Len(redecoded.Cues, 4)
		is.Equal(1, redecoded.Cues[0].Index)
		is.Equal(4, redecoded.Cues[3].Index)
	})

	t.Run("non-standard VTT with metadata, REGION, STYLE, NOTE, whitespace separators, and MM:SS timestamps", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		rawBytes, err := os.ReadFile("testdata/nonstandard.vtt")
		must.NoError(err)

		plainVTT := strings.TrimPrefix(normalizeEOL(string(rawBytes)), "\uFEFF")
		bomCRLF := "\xEF\xBB\xBF" + strings.ReplaceAll(plainVTT, "\n", "\r\n")
		crOnly := strings.ReplaceAll(plainVTT, "\n", "\r")

		docCRLF, err := format.Decode(strings.NewReader(bomCRLF), subloom.FormatVTT)
		must.NoError(err)
		docCR, err := format.Decode(strings.NewReader(crOnly), subloom.FormatVTT)
		must.NoError(err)
		is.Equal(docCRLF, docCR)

		must.Len(docCRLF.Header.RawBlocks, 4)
		is.Equal("REGION", docCRLF.Header.RawBlocks[0].Name)
		is.Equal("STYLE", docCRLF.Header.RawBlocks[2].Name)
		must.Len(docCRLF.Cues, 2)
		is.Equal("1", docCRLF.Cues[0].Meta.ID)
		is.Equal("align:start position:10% region:top-box", docCRLF.Cues[0].Meta.Settings)
		is.Equal(time.Minute+2*time.Second+500*time.Millisecond, docCRLF.Cues[0].Timing.Start)
		is.Equal(100*time.Hour, docCRLF.Cues[1].Timing.Start)

		woven, err := subloom.New(
			preset.FixRTL(preset.RTLMark),
			subloom.OnCues().ForLines(match.IsRTL()).Do(subloom.Color(style.MustHex("#FFD700"))),
		).Weave(t.Context(), docCRLF)
		must.NoError(err)

		var out bytes.Buffer
		must.NoError(format.Encode(&out, woven, subloom.FormatVTT))
		encoded := normalizeEOL(out.String())

		is.Contains(encoded, "REGION\nid:top-box\nwidth:40%\nlines:3\n")
		is.Contains(encoded, "NOTE\nSingle-line header note\n")
		is.Contains(encoded, "NOTE\nNote between cues\nwith two lines\n")
		is.Contains(encoded, "STYLE\n::cue(.shout) {")
		is.Contains(encoded, ".color_FFD700 { color: #FFD700; }")
		is.Contains(encoded, "100:00:00.000 --> 100:00:03.250 line:0")
		is.Contains(encoded, "<c.color_FFD700><lang fa><c.shout.urgent>\u200Fسلام دنیا!</c></lang></c>")

		redecoded, err := format.Decode(strings.NewReader(encoded), subloom.FormatVTT)
		must.NoError(err)
		must.Len(redecoded.Cues, 2)
		is.Equal("\u200Fسلام دنیا!", redecoded.Cues[1].PlainText())
	})

	t.Run("non-standard ASS with reordered columns, missing Script Info, Aegisub garbage, and multiline drawing", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		rawBytes, err := os.ReadFile("testdata/nonstandard.ass")
		must.NoError(err)

		plainASS := strings.TrimPrefix(normalizeEOL(string(rawBytes)), "\uFEFF")
		bomCR := "\xEF\xBB\xBF" + strings.ReplaceAll(plainASS, "\n", "\r")
		doc, err := format.Decode(strings.NewReader(bomCR), subloom.FormatASS)
		must.NoError(err)

		must.Len(doc.Cues, 5)
		is.True(doc.Cues[0].Comment)
		is.Equal(2, doc.Cues[1].Meta.Layer)
		is.Equal("Signs", doc.Cues[1].Meta.Style)
		is.Equal("Alice", doc.Cues[1].Meta.Name)
		is.Equal("Hello, world!", doc.Cues[1].Lines[0].PlainText())
		is.Equal(`Second\nsoft\hline`, doc.Cues[1].Lines[1].PlainText())
		is.Equal("Cost {100", doc.Cues[2].PlainText())

		// Multi-line vector drawing must mark both lines as drawings.
		must.Len(doc.Cues[3].Lines, 2)
		is.True(doc.Cues[3].Lines[0].IsDrawing())
		is.True(doc.Cues[3].Lines[1].IsDrawing())

		gold := style.MustHex("#FFD700")
		woven, err := subloom.New(
			preset.RemoveEmptyCues(),
			preset.CleanWhitespace(),
			subloom.OnCues().ForLines().Do(subloom.Upper(), subloom.Color(gold)),
		).Weave(t.Context(), doc)
		must.NoError(err)

		// Empty dialogue line (cue 5) was pruned; 4 cues remain.
		must.Len(woven.Cues, 4)

		var out bytes.Buffer
		must.NoError(format.Encode(&out, woven, subloom.FormatASS))
		encoded := normalizeEOL(out.String())

		// Aegisub Project Garbage raw section and Comment cue preserved.
		is.Contains(encoded, "[Aegisub Project Garbage]\nLast Style Storage: Default\nVideo File: episode01.mkv\n")
		is.Contains(encoded, "Comment: 0,0:00:00.00,0:00:01.00,Default,Editor,0,0,0,,Keep this comment")
		// Drawing lines must NOT be uppercased or colored.
		is.Contains(encoded, `Dialogue: 0,0:00:07.00,0:00:09.00,Default,,0,0,0,,{\p1}m 0 0 l 100 0\Nm 100 100 l 0 100{\p0}`)
		// Primary color replaced while preserving \pos and \clip.
		is.Contains(encoded, `{\c&H00D7FF&}{\pos(100,200)\clip(0,0,50,50)}HELLO, WORLD!`)
		is.NotContains(encoded, `&H00FF00&`)
	})

	t.Run("non-standard SSA with lowercase marked= and mixed-case sections", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		rawSSA := "[script info]\nScriptType: v4.00\n\n[events]\n" +
			"Format: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
			"Dialogue: marked=2,0:00:01.00,0:00:03.00,Default,,0,0,0,,SSA works\n"

		doc, err := format.Decode(strings.NewReader(rawSSA), subloom.FormatSSA)
		must.NoError(err)
		must.Len(doc.Cues, 1)
		is.Equal(2, doc.Cues[0].Meta.Layer)
		is.Equal("SSA works", doc.Cues[0].PlainText())
	})
}

func TestE2E_ValidContentEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("invalid UTF-8 bytes inside valid SRT structure run through full pipeline without panic", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		// Valid SRT structure containing raw invalid UTF-8 sequences (e.g. legacy Windows-1256 / truncated bytes).
		raw := "1\n00:00:01,000 --> 00:00:03,000\n" +
			"<i>\xff\xfe\xd3\xe1\xc7\xe3   world</i>\n\n" +
			"2\n00:00:04,000 --> 00:00:06,000\n" +
			"Normal \x80\x81 line.\n"

		doc, err := format.Decode(strings.NewReader(raw), subloom.FormatSRT)
		must.NoError(err)
		must.Len(doc.Cues, 2)

		woven, err := subloom.New(
			preset.StripControlChars(),
			preset.CleanWhitespace(),
			preset.FixPunctuationSpacing(),
			preset.WrapLongLines(preset.DefaultMaxLineLength),
			preset.FixRTL(preset.RTLMark),
			preset.Renumber(),
		).Weave(t.Context(), doc)
		must.NoError(err)

		simplified, table := tags.Simplify(woven, tags.PerCue())
		restored, err := table.Restore(simplified, tags.RestoreBestEffort)
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, restored, subloom.FormatSRT))
		is.NotEmpty(buf.String())
	})

	t.Run("empty, comment-only, and drawing-only documents survive all presets and encodings", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			format subloom.Format
			input  string
		}{
			{
				name:   "empty SRT with BOM and blanks",
				format: subloom.FormatSRT,
				input:  "\xEF\xBB\xBF\n\n\r\n",
			},
			{
				name:   "empty VTT header only",
				format: subloom.FormatVTT,
				input:  "WEBVTT\n",
			},
			{
				name:   "ASS with only comments and drawings",
				format: subloom.FormatASS,
				input: "[Script Info]\nScriptType: v4.00+\n\n[Events]\n" +
					"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
					"Comment: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,Note only\n" +
					"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\\p1}m 0 0 l 10 10{\\p0}\n",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				is := assert.New(t)
				must := require.New(t)

				doc, err := format.Decode(strings.NewReader(tc.input), tc.format)
				must.NoError(err)

				woven, err := subloom.New(
					preset.RemoveBracketed(),
					preset.CleanWhitespace(),
					preset.EnsureMinGap(preset.DefaultMinGap),
					preset.RemoveEmptyCues(),
					preset.Renumber(),
					subloom.OnCues().ForLines().Do(subloom.Upper()),
				).Weave(t.Context(), doc)
				must.NoError(err)

				simplified, table := tags.Simplify(woven)
				restored, err := table.Restore(simplified, tags.RestoreStrict)
				must.NoError(err)

				var buf bytes.Buffer
				must.NoError(format.Encode(&buf, restored, tc.format))
				if tc.format == subloom.FormatASS {
					is.Contains(buf.String(), "Comment: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,Note only")
					is.Contains(buf.String(), `{\p1}m 0 0 l 10 10{\p0}`)
				}
			})
		}
	})

	t.Run("timing edge cases: negative shift clamp, zero/inverted duration, 1ms clamp, overlaps, and comments", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues: []subloom.Cue{
				{
					Index:  1,
					Timing: subloom.Timing{Start: 2 * time.Second, End: 2*time.Second + 10*time.Millisecond},
					Lines:  []subloom.Line{subloom.NewLine("Ultra short cue")},
				},
				{
					Index:   2,
					Comment: true,
					Timing:  subloom.Timing{Start: 2*time.Second + 12*time.Millisecond, End: 2*time.Second + 15*time.Millisecond},
					Lines:   []subloom.Line{subloom.NewLine("Comment in between")},
				},
				{
					Index:  3,
					Timing: subloom.Timing{Start: 2*time.Second + 20*time.Millisecond, End: 5 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("Too close to cue 1")},
				},
				{
					Index:  4,
					Timing: subloom.Timing{Start: 4 * time.Second, End: 6 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("Overlapping cue")},
				},
				{
					Index:  5,
					Timing: subloom.Timing{Start: 8 * time.Second, End: 7 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("Inverted duration")},
				},
			},
		}

		// EnsureMinGap ignores comment cue 2, clamps cue 1 to Start+1ms (since 2.020-50ms < 2.000),
		// leaves overlapping cue 3/4 untouched, and skips inverted cue 5.
		gapped, err := subloom.New(preset.EnsureMinGap(50*time.Millisecond)).Weave(t.Context(), doc)
		must.NoError(err)
		is.Equal(2*time.Second+time.Millisecond, gapped.Cues[0].Timing.End)
		is.Equal(5*time.Second, gapped.Cues[2].Timing.End)
		is.Equal(7*time.Second, gapped.Cues[4].Timing.End)

		// ClampMinDuration fixes inverted/short cues; Shift(-10s) clamps Start/End cleanly to 0.
		shifted, err := subloom.New(
			subloom.OnCues().Do(subloom.ClampMinDuration(time.Second), subloom.Shift(-10*time.Second)),
		).Weave(t.Context(), doc)
		must.NoError(err)
		is.Equal(time.Duration(0), shifted.Cues[0].Timing.Start)
		is.Equal(time.Duration(0), shifted.Cues[0].Timing.End)
		is.Equal(time.Duration(0), shifted.Cues[4].Timing.Start)
		is.Equal(time.Duration(0), shifted.Cues[4].Timing.End)
	})

	t.Run("typography, Unicode wrapping, nested brackets, and RTL idempotency edge cases", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		longURL := "https://example.com/extremely/long/path/with/no/whitespace/that/cannot/wrap/cleanly"
		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{subloom.NewLine(longURL)},
				},
				{
					Index: 2,
					Lines: []subloom.Line{subloom.NewLine("سلام به همه دوستان عزیز امروز هوا خیلی خوب است")},
				},
				{
					Index: 3,
					Lines: []subloom.Line{subloom.NewLine("[outer [inner] bracket] Kept ]dangling [unclosed")},
				},
				{
					Index: 4,
					Lines: []subloom.Line{
						subloom.NewLine("- [sighs]"),
						subloom.NewLine("- Still here."),
					},
				},
				{
					Index: 5,
					Lines: []subloom.Line{subloom.NewLine("3.14, What?... Wait....")},
				},
				{
					Index: 6,
					Lines: []subloom.Line{subloom.NewLine("سلام Hello دنیا.")},
				},
			},
		}

		loom := subloom.New(
			preset.RemoveBracketed(),
			preset.FixUnneededPeriods(),
			preset.FixPunctuationSpacing(),
			preset.RemoveTrailingEllipses(),
			preset.RemoveTrailingPeriod(),
			preset.FixRTL(preset.RTLMark),
			preset.WrapLongLines(24),
			// Apply FixRTL twice to verify idempotency across wrapped RTL lines.
			preset.FixRTL(preset.RTLMark),
		)

		out, err := loom.Weave(t.Context(), doc)
		must.NoError(err)

		// Input document must remain completely unmodified.
		is.Equal("سلام Hello دنیا.", doc.Cues[5].PlainText())
		is.Len(doc.Cues[3].Lines, 2)

		// Unbreakable URL left intact without panic or mid-word split.
		is.Equal(longURL, out.Cues[0].PlainText())

		// Persian line wrapped cleanly into valid UTF-8 lines <= 24 runes.
		must.Len(out.Cues[1].Lines, 2)
		for _, l := range out.Cues[1].Lines {
			txt := l.PlainText()
			is.True(utf8.ValidString(txt))
			is.LessOrEqual(utf8.RuneCountInString(txt), 24)
		}
		is.True(strings.HasPrefix(out.Cues[1].Lines[0].PlainText(), "\u200F"))

		// Nested bracket stripped; unmatched ']' and unclosed '[' preserved safely.
		is.Equal("Kept ]dangling [unclosed", out.Cues[2].PlainText())

		// Bare hyphen line pruned, run-on hyphen cleaned, trailing single period stripped.
		is.Equal("Still here", out.Cues[3].PlainText())

		// Decimal, ellipsis after '?', and 4-dot run preserved.
		is.Equal("3.14, What?... Wait....", out.Cues[4].PlainText())

		// Idempotent single RLM prefix with trailing single period stripped.
		is.Equal("\u200Fسلام Hello دنیا", out.Cues[5].PlainText())
	})
}
