package e2e_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/match"
	"github.com/null3yte/subloom/preset"
	"github.com/null3yte/subloom/style"
	"github.com/null3yte/subloom/tags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func normalizeEOL(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func readGolden(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	return normalizeEOL(string(raw))
}

func TestE2E_Pipelines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		golden    string
		outName   string
		buildLoom func() *subloom.Loom
		wantCues  int
	}{
		{
			name:    "SRT SDH removal, whitespace cleanup, shouting style, and time shift",
			input:   "testdata/sample.srt",
			golden:  "testdata/sample.srt.golden",
			outName: "out.srt",
			buildLoom: func() *subloom.Loom {
				shoutRule := subloom.OnCues().
					ForLines(match.AllUpper(), match.MinLetters(3)).
					Do(
						subloom.Lower(),
						subloom.Wrap("(", ")"),
						subloom.Color(style.MustHex("#FFD700")),
					)

				return subloom.New(
					preset.RemoveBracketed(),
					preset.RemoveParenthesized(),
					preset.RemoveMusicNotes(),
					preset.RemoveSpeakerLabels(),
					preset.CleanWhitespace(),
					preset.Renumber(),
					shoutRule,
					subloom.OnCues().Do(subloom.Shift(500*time.Millisecond)),
				)
			},
			wantCues: 3,
		},
		{
			name:    "ASS preserves headers, comment, and vector drawing line",
			input:   "testdata/sample.ass",
			golden:  "testdata/sample.ass.golden",
			outName: "out.ass",
			buildLoom: func() *subloom.Loom {
				shoutRule := subloom.OnCues().
					ForLines(match.AllUpper(), match.MinLetters(3)).
					Do(
						subloom.Lower(),
						subloom.Color(style.MustHex("#FFD700")),
					)

				return subloom.New(shoutRule)
			},
			wantCues: 4,
		},
		{
			name:    "Multilingual RTL SRT applies RTL mark and removes SDH",
			input:   "testdata/multilingual_rtl.srt",
			golden:  "testdata/multilingual_rtl.srt.golden",
			outName: "out_rtl.srt",
			buildLoom: func() *subloom.Loom {
				pipeline := subloom.Chain(
					preset.RemoveBracketed(),
					preset.RemoveParenthesized(),
					preset.RemoveMusicNotes(),
					preset.RemoveSpeakerLabels(),
					preset.FixRTL(preset.RTLMark),
					preset.Renumber(),
					subloom.OnCues().
						ForLines(match.AllUpper(), match.MinLetters(3)).
						Do(
							subloom.Lower(),
							subloom.Wrap("(", ")"),
						),
				)
				return subloom.New(pipeline)
			},
			wantCues: 3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			is := assert.New(t)
			must := require.New(t)

			doc, err := format.DecodeFile(tc.input)
			must.NoError(err)

			outDoc, err := tc.buildLoom().Weave(context.Background(), doc)
			must.NoError(err)
			is.Len(outDoc.Cues, tc.wantCues)

			outPath := filepath.Join(t.TempDir(), tc.outName)
			must.NoError(format.EncodeFile(outPath, outDoc))

			gotBytes, err := os.ReadFile(filepath.Clean(outPath))
			must.NoError(err)
			is.Equal(readGolden(t, tc.golden), normalizeEOL(string(gotBytes)))

			redecoded, err := format.DecodeFile(outPath)
			must.NoError(err)
			is.Len(redecoded.Cues, tc.wantCues)
		})
	}
}

func TestE2E_CrossFormat(t *testing.T) {
	t.Parallel()

	t.Run("SRT to styled ASS uses BGR color without reset clobbering", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.srt")
		must.NoError(err)

		loom := subloom.New(
			preset.RemoveBracketed(),
			preset.RemoveParenthesized(),
			preset.RemoveMusicNotes(),
			preset.RemoveSpeakerLabels(),
			subloom.OnCues().
				ForLines(match.AllUpper(), match.MinLetters(3)).
				Do(
					subloom.Lower(),
					subloom.Color(style.MustHex("#FFD700")),
				),
		)
		woven, err := loom.Weave(context.Background(), doc)
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, woven, subloom.FormatASS))

		encoded := normalizeEOL(buf.String())
		is.Contains(encoded, "&H00D7FF&")
		is.NotContains(encoded, `{\r}`)
	})

	t.Run("ASS lossless round-trip preserves metadata, comment, and drawing", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.ass")
		must.NoError(err)

		woven, err := subloom.New(
			subloom.OnCues().ForLines().Do(subloom.Upper()),
		).Weave(context.Background(), doc)
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, woven, subloom.FormatASS))

		encoded := normalizeEOL(buf.String())
		is.Contains(encoded, "[Script Info]")
		is.Contains(encoded, "[V4+ Styles]")
		is.Contains(encoded, "Comment: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,Editor note: keep this comment")
		is.Contains(encoded, `{\p1}m 0 0 l 100 0 100 100 0 100{\p0}`)
		is.Contains(encoded, `{\an8}FIRST LINE\NSECOND LINE`)
	})

	t.Run("SRT to styled VTT generates STYLE block for color", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.srt")
		must.NoError(err)

		woven, err := subloom.New(
			preset.RemoveBracketed(),
			preset.RemoveParenthesized(),
			preset.RemoveMusicNotes(),
			preset.RemoveSpeakerLabels(),
			subloom.OnCues().
				ForLines(match.AllUpper(), match.MinLetters(3)).
				Do(subloom.Color(style.MustHex("#FFD700"))),
		).Weave(context.Background(), doc)
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, woven, subloom.FormatVTT))

		encoded := normalizeEOL(buf.String())
		is.Contains(encoded, "WEBVTT")
		is.Contains(encoded, "STYLE")
		is.Contains(encoded, ".color_FFD700 { color: #FFD700; }")
		is.Contains(encoded, "<c.color_FFD700>")
	})

	t.Run("SSA round-trip preserves V4 Styles and Dialogue lines", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.ssa")
		must.NoError(err)
		is.Equal(subloom.FormatSSA, doc.Format)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, doc, subloom.FormatSSA))

		encoded := normalizeEOL(buf.String())
		is.Contains(encoded, "[V4 Styles]")
		is.Contains(encoded, "Dialogue: 0,0:00:01.00,0:00:03.50,Default,,0,0,0,,Welcome to SSA.")
		is.Contains(encoded, `Second\Nline here.`)

		redecoded, err := format.Decode(strings.NewReader(encoded), subloom.FormatSSA)
		must.NoError(err)
		is.Len(redecoded.Cues, 2)
	})

	t.Run("VTT round-trip preserves NOTE, STYLE, cue IDs, and settings", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.vtt")
		must.NoError(err)
		is.Equal(subloom.FormatVTT, doc.Format)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, doc, subloom.FormatVTT))

		encoded := normalizeEOL(buf.String())
		is.Contains(encoded, "NOTE")
		is.Contains(encoded, "STYLE")
		is.Contains(encoded, "intro\n00:00:01.000 --> 00:00:03.500 align:center position:50%")
		is.Contains(encoded, "<c.shout>WATCH OUT!</c>")
	})
}

func TestE2E_TagSimplifyAndRestore(t *testing.T) {
	t.Parallel()

	t.Run("simplify, simulated LLM edit, and strict restore", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.srt")
		must.NoError(err)

		simplified, table := tags.Simplify(doc, tags.PerCue(), tags.Dedupe())
		is.Positive(table.Len())

		// Cue 1 line 1 had <i>Hello,   world!</i> -> <t1>Hello,   world!</t1>
		var simpBuf bytes.Buffer
		must.NoError(format.Encode(&simpBuf, simplified, subloom.FormatSRT))
		is.Contains(normalizeEOL(simpBuf.String()), "<t1>Hello,   world!</t1>")

		// Simulate an LLM translating the text while keeping the placeholder.
		edited := simplified.Clone()
		edited.Cues[0].Lines[1] = subloom.NewLine("<t1>Hola, mundo!</t1>")

		restored, err := table.Restore(edited, tags.RestoreStrict)
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, restored, subloom.FormatSRT))
		is.Contains(normalizeEOL(buf.String()), "<i>Hola, mundo!</i>")
	})

	t.Run("mangled placeholders fail strict and recover in best-effort", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.srt")
		must.NoError(err)

		simplified, table := tags.Simplify(doc, tags.PerCue(), tags.Dedupe())

		mangled := simplified.Clone()
		mangled.Cues[0].Lines[1] = subloom.NewLine("<t99>Hola</t99> <t1>mundo")

		_, err = table.Restore(mangled, tags.RestoreStrict)
		must.Error(err)
		var restoreErr *tags.RestoreError
		must.ErrorAs(err, &restoreErr)
		is.Equal(1, restoreErr.CueIndex)

		recovered, err := table.Restore(mangled, tags.RestoreBestEffort)
		must.NoError(err)
		is.Equal("Hola mundo", recovered.Cues[0].Lines[1].PlainText())
	})
}

func TestE2E_ConcurrentWeave(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/sample.srt")
	must.NoError(err)

	loom := subloom.New(
		preset.RemoveBracketed(),
		preset.RemoveParenthesized(),
		preset.RemoveMusicNotes(),
		preset.RemoveSpeakerLabels(),
		preset.CleanWhitespace(),
		preset.Renumber(),
		subloom.OnCues().
			ForLines(match.AllUpper(), match.MinLetters(3)).
			Do(
				subloom.Lower(),
				subloom.Wrap("(", ")"),
				subloom.Color(style.MustHex("#FFD700")),
			),
	)

	const workers = 16
	results := make([]string, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()

			out, weaveErr := loom.Weave(context.Background(), doc)
			if weaveErr != nil {
				errs[idx] = weaveErr
				return
			}

			var buf bytes.Buffer
			if encErr := format.Encode(&buf, out, subloom.FormatSRT); encErr != nil {
				errs[idx] = encErr
				return
			}
			results[idx] = normalizeEOL(buf.String())
		}(i)
	}
	wg.Wait()

	for i := range workers {
		must.NoError(errs[i])
		is.Equal(results[0], results[i])
	}
}

func TestE2E_MultilingualAndColor(t *testing.T) {
	t.Parallel()

	t.Run("multilingual RTL and LTR and CJK and emoji with Color across SRT, ASS, and VTT", func(t *testing.T) {
		t.Parallel()

		gold := style.MustHex("#FFD700")
		lines := []struct {
			name    string
			input   string
			wantOut string
		}{
			{name: "persian", input: "سلام دنیا!", wantOut: "\u200Fسلام دنیا!"},
			{name: "arabic", input: "مرحبا بالعالم", wantOut: "\u200Fمرحبا بالعالم"},
			{name: "hebrew", input: "שלום עולם", wantOut: "\u200Fשלום עולם"},
			{name: "mixed rtl and ltr", input: "سلام Hello دنیا", wantOut: "\u200Fسلام Hello دنیا"},
			{name: "japanese", input: "こんにちは世界", wantOut: "こんにちは世界"},
			{name: "chinese", input: "你好世界", wantOut: "你好世界"},
			{name: "cyrillic", input: "Привет мир", wantOut: "Привет мир"},
			{name: "turkish and french diacritics", input: "İstanbul café crème", wantOut: "İstanbul café crème"},
			{name: "emoji", input: "🔥 Hello 👋", wantOut: "🔥 Hello 👋"},
		}

		cues := make([]subloom.Cue, len(lines))
		for i, l := range lines {
			cues[i] = subloom.Cue{
				Index: i + 1,
				Timing: subloom.Timing{
					Start: time.Duration(i+1) * time.Second,
					End:   time.Duration(i+2) * time.Second,
				},
				Lines: []subloom.Line{subloom.NewLine(l.input)},
			}
		}

		origDoc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues:   cues,
		}

		loom := subloom.New(
			preset.FixRTL(preset.RTLMark),
			subloom.OnCues().ForLines().Do(subloom.Color(gold)),
		)
		woven, err := loom.Weave(context.Background(), origDoc)
		require.NoError(t, err)

		// Input document must remain untouched.
		assert.Nil(t, origDoc.Cues[0].Lines[0].Style().Color)
		assert.Equal(t, "سلام دنیا!", origDoc.Cues[0].Lines[0].PlainText())

		formats := []struct {
			name     string
			format   subloom.Format
			colorTag string
		}{
			{name: "SRT", format: subloom.FormatSRT, colorTag: `<font color="#FFD700">`},
			{name: "ASS", format: subloom.FormatASS, colorTag: `{\c&H00D7FF&}`},
			{name: "VTT", format: subloom.FormatVTT, colorTag: `<c.color_FFD700>`},
		}

		for _, fc := range formats {
			t.Run(fc.name, func(t *testing.T) {
				t.Parallel()
				is := assert.New(t)
				must := require.New(t)

				var buf bytes.Buffer
				must.NoError(format.Encode(&buf, woven, fc.format))
				encoded := normalizeEOL(buf.String())
				is.Contains(encoded, fc.colorTag)

				redecoded, err := format.Decode(strings.NewReader(encoded), fc.format)
				must.NoError(err)
				must.Len(redecoded.Cues, len(lines))

				for i, l := range lines {
					is.Equal(l.wantOut, redecoded.Cues[i].PlainText(), "mismatch on %s", l.name)
				}
			})
		}
	})

	t.Run("re-coloring already colored cues replaces old color cleanly across formats", func(t *testing.T) {
		t.Parallel()

		gold := style.MustHex("#FFD700")
		green := style.MustHex("#00FF00")

		cases := []struct {
			name         string
			format       subloom.Format
			input        string
			wantContains []string
			wantAbsent   []string
		}{
			{
				name:   "SRT replaces existing font color and preserves italic",
				format: subloom.FormatSRT,
				input: "1\n00:00:01,000 --> 00:00:02,000\n" +
					`<font color="#00FF00"><i>سلام دنیا</i></font>` + "\n",
				wantContains: []string{`<font color="#FFD700"><i>سلام دنیا</i></font>`},
				wantAbsent:   []string{`#00FF00`},
			},
			{
				name:   "ASS replaces existing primary color and preserves clip",
				format: subloom.FormatASS,
				input: "[Script Info]\nScriptType: v4.00+\n\n[Events]\n" +
					"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
					`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\c&H00FF00&\clip(0,0,100,100)}سلام دنیا` + "\n",
				wantContains: []string{`{\c&H00D7FF&}{\clip(0,0,100,100)}سلام دنیا`},
				wantAbsent:   []string{`&H00FF00&`, `{lip(`},
			},
			{
				name:   "VTT replaces existing color class and preserves shout class",
				format: subloom.FormatVTT,
				input: "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n" +
					`<c.color_00FF00><c.shout>سلام دنیا</c></c>` + "\n",
				wantContains: []string{".color_FFD700 { color: #FFD700; }", `<c.color_FFD700><c.shout>سلام دنیا</c></c>`},
				wantAbsent:   []string{`color_00FF00`},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				is := assert.New(t)
				must := require.New(t)

				doc, err := format.Decode(strings.NewReader(tc.input), tc.format)
				must.NoError(err)

				// Apply green first, then override with gold in the same pipeline.
				woven, err := subloom.New(
					subloom.OnCues().ForLines().Do(
						subloom.Color(green),
						subloom.Color(gold),
					),
				).Weave(context.Background(), doc)
				must.NoError(err)

				var buf bytes.Buffer
				must.NoError(format.Encode(&buf, woven, tc.format))
				out := normalizeEOL(buf.String())

				for _, want := range tc.wantContains {
					is.Contains(out, want)
				}
				for _, absent := range tc.wantAbsent {
					is.NotContains(out, absent)
				}
			})
		}
	})

	t.Run("tags Simplify and Restore preserve multilingual colored tags", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			format subloom.Format
			input  string
			edited string
			want   string
		}{
			{
				name:   "SRT font color with Persian text",
				format: subloom.FormatSRT,
				input:  "1\n00:00:01,000 --> 00:00:02,000\n<font color=\"#FF0000\">Hello</font>\n",
				edited: "<t1>سلام دنیا</t1>",
				want:   `<font color="#FF0000">سلام دنیا</font>`,
			},
			{
				name:   "ASS color override with Japanese text",
				format: subloom.FormatASS,
				input: "[Script Info]\nScriptType: v4.00+\n\n[Events]\n" +
					"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
					`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\c&H0000FF&}Hello` + "\n",
				edited: "<t1>こんにちは",
				want:   `{\c&H0000FF&}こんにちは`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				is := assert.New(t)
				must := require.New(t)

				doc, err := format.Decode(strings.NewReader(tc.input), tc.format)
				must.NoError(err)

				simplified, table := tags.Simplify(doc, tags.PerCue())
				edited := simplified.Clone()
				edited.Cues[0].Lines[0] = subloom.NewLine(tc.edited)

				restored, err := table.Restore(edited, tags.RestoreStrict)
				must.NoError(err)

				var buf bytes.Buffer
				must.NoError(format.Encode(&buf, restored, tc.format))
				is.Contains(normalizeEOL(buf.String()), tc.want)
			})
		}
	})
}

func TestE2E_FullCleanupPipeline(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/messy_episode.srt")
	must.NoError(err)
	must.Len(doc.Cues, 10)

	loom := subloom.New(
		subloom.OnCues().Where(subloom.CueText(match.ContainsFold("downloaded from"))).Delete(),
		preset.StripControlChars(),
		preset.RemoveBracketed(),
		preset.RemoveParenthesized(),
		preset.RemoveMusicNotes(),
		preset.RemoveSpeakerLabels(),
		preset.RemoveDoubleGreaterThan(),
		preset.SplitInlineDialogue(),
		preset.FixRunOnHyphens(),
		preset.NormalizeMusicSymbols(),
		preset.RemoveLeadingEllipses(),
		preset.RemoveTrailingEllipses(),
		preset.FixDoubleDash(),
		preset.FixDuplicateCommas(),
		preset.FixUnneededPeriods(),
		preset.FixPunctuationSpacing(),
		preset.CleanWhitespace(),
		preset.WrapLongLines(preset.DefaultMaxLineLength),
		preset.FixRTL(preset.RTLIsolate),
		subloom.OnCues().Where(subloom.AnyLine(match.IsRTL())).ForLines(match.IsRTL()).Do(
			subloom.Replace("123", "۱۲۳"),
		),
		subloom.OnCues().Do(subloom.ClampMinDuration(1500*time.Millisecond)),
		preset.EnsureMinGap(preset.DefaultMinGap),
		preset.RemoveEmptyCues(),
		preset.Renumber(),
	)

	woven, err := loom.Weave(t.Context(), doc)
	must.NoError(err)

	outPath := filepath.Join(t.TempDir(), "cleaned.srt")
	must.NoError(format.EncodeFile(outPath, woven))

	redecoded, err := format.DecodeFile(outPath)
	must.NoError(err)

	// Cue 1 (watermark) and Cue 9 (multiline parenthesized) were removed -> 8 cues remain.
	must.Len(redecoded.Cues, 8)

	is.Equal(1, redecoded.Cues[0].Index)
	is.Equal("Hello there, friend!", redecoded.Cues[0].PlainText())
	// Tight 10ms gap between cue 1 (end 4.5s) and cue 2 (start 4.51s) widened to 50ms.
	is.Equal(4460*time.Millisecond, redecoded.Cues[0].Timing.End)

	is.Equal(2, redecoded.Cues[1].Index)
	is.Equal("- Are you okay?\n- I'm fine\n- Let's go.", redecoded.Cues[1].PlainText())

	is.Equal(3, redecoded.Cues[2].Index)
	is.Equal("She told me\nto wait at the well-known store at -5 degrees.", redecoded.Cues[2].PlainText())

	is.Equal(4, redecoded.Cues[3].Index)
	is.Equal("Wait?! What happened, really...", redecoded.Cues[3].PlainText())

	is.Equal(5, redecoded.Cues[4].Index)
	is.Equal("♪ Singing in the rain ♪\nCheck C# and #music in 2026.", redecoded.Cues[4].PlainText())

	is.Equal(6, redecoded.Cues[5].Index)
	is.Equal("\u2067سلام به همه ۱۲۳ نفر!\u2069", redecoded.Cues[5].PlainText())

	is.Equal(7, redecoded.Cues[6].Index)
	must.Len(redecoded.Cues[6].Lines, 2)
	is.LessOrEqual(len([]rune(redecoded.Cues[6].Lines[0].PlainText())), preset.DefaultMaxLineLength)
	is.LessOrEqual(len([]rune(redecoded.Cues[6].Lines[1].PlainText())), preset.DefaultMaxLineLength)
	// Clamped to at least 1500ms duration.
	is.Equal(1500*time.Millisecond, redecoded.Cues[6].Timing.Duration())

	is.Equal(8, redecoded.Cues[7].Index)
	is.Equal("- Look over there!\nU.S.A. is fine. Next sentence here.", redecoded.Cues[7].PlainText())
}

func TestE2E_AllFormatConversionsAndFileIO(t *testing.T) {
	t.Parallel()

	t.Run("4-format chain SRT -> ASS -> VTT -> SSA -> SRT preserves cues and timing", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.srt")
		must.NoError(err)

		cleaned, err := subloom.New(
			preset.RemoveBracketed(),
			preset.RemoveMusicNotes(),
			preset.CleanWhitespace(),
			preset.Renumber(),
		).Weave(t.Context(), doc)
		must.NoError(err)

		dir := t.TempDir()
		assPath := filepath.Join(dir, "step.ASS")
		vttPath := filepath.Join(dir, "step.Vtt")
		ssaPath := filepath.Join(dir, "step.sSa")
		srtPath := filepath.Join(dir, "step.SRT")

		must.NoError(format.EncodeFile(assPath, cleaned))
		dASS, err := format.DecodeFile(assPath)
		must.NoError(err)
		is.Equal(subloom.FormatASS, dASS.Format)

		must.NoError(format.EncodeFile(vttPath, dASS))
		dVTT, err := format.DecodeFile(vttPath)
		must.NoError(err)
		is.Equal(subloom.FormatVTT, dVTT.Format)

		must.NoError(format.EncodeFile(ssaPath, dVTT))
		dSSA, err := format.DecodeFile(ssaPath)
		must.NoError(err)
		is.Equal(subloom.FormatSSA, dSSA.Format)

		must.NoError(format.EncodeFile(srtPath, dSSA))
		dFinal, err := format.DecodeFile(srtPath)
		must.NoError(err)
		is.Equal(subloom.FormatSRT, dFinal.Format)

		must.Len(dFinal.Cues, len(cleaned.Cues))
		for i := range cleaned.Cues {
			is.Equal(cleaned.Cues[i].PlainText(), dFinal.Cues[i].PlainText())
			// ASS/SSA stores centiseconds (10ms precision).
			is.InDelta(cleaned.Cues[i].Timing.Start.Milliseconds(), dFinal.Cues[i].Timing.Start.Milliseconds(), 10)
			is.InDelta(cleaned.Cues[i].Timing.End.Milliseconds(), dFinal.Cues[i].Timing.End.Milliseconds(), 10)
		}
	})

	t.Run("ASS -> SRT and ASS -> VTT drop comments and preserve styled dialogue", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.ass")
		must.NoError(err)

		gold := style.MustHex("#FFD700")
		woven, err := subloom.New(
			subloom.OnCues().
				Where(subloom.LineCount(1), subloom.MinDuration(2*time.Second), subloom.MaxDuration(3*time.Second)).
				ForLines(match.AllUpper()).
				Do(subloom.Color(gold), subloom.Bold(), subloom.Italic()),
		).Weave(t.Context(), doc)
		must.NoError(err)

		var srtBuf bytes.Buffer
		must.NoError(format.Encode(&srtBuf, woven, subloom.FormatSRT))
		srtOut := normalizeEOL(srtBuf.String())
		is.NotContains(srtOut, "Editor note")
		is.Contains(srtOut, `<font color="#FFD700"><b><i>WATCH OUT!</i></b></font>`)

		var vttBuf bytes.Buffer
		must.NoError(format.Encode(&vttBuf, woven, subloom.FormatVTT))
		vttOut := normalizeEOL(vttBuf.String())
		is.NotContains(vttOut, "Editor note")
		is.Contains(vttOut, ".color_FFD700 { color: #FFD700; }")
		is.Contains(vttOut, `<c.color_FFD700><b><i>WATCH OUT!</i></b></c>`)
	})

	t.Run("VTT -> SRT and VTT -> ASS preserve dialogue and apply line actions", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.vtt")
		must.NoError(err)

		reShout := regexp.MustCompile(`!+$`)
		woven, err := subloom.New(
			subloom.OnCues().
				Where(subloom.AllLines(match.Not(match.Blank()))).
				ForLines(match.Contains("WATCH")).
				Do(
					subloom.ReplaceRegexp(reShout, "."),
					subloom.StripTags(),
					subloom.Underline(),
					subloom.Strike(),
				),
		).Weave(t.Context(), doc)
		must.NoError(err)

		var srtBuf bytes.Buffer
		must.NoError(format.Encode(&srtBuf, woven, subloom.FormatSRT))
		srtOut := normalizeEOL(srtBuf.String())
		is.Contains(srtOut, "<i>Welcome aboard.</i>")
		is.Contains(srtOut, "<u><s>WATCH OUT.</s></u>")

		var assBuf bytes.Buffer
		must.NoError(format.Encode(&assBuf, woven, subloom.FormatASS))
		assOut := normalizeEOL(assBuf.String())
		is.Contains(assOut, `Dialogue: 0,0:00:01.00,0:00:03.50,Default,,0,0,0,,Welcome aboard.`)
		is.Contains(assOut, `{\u1\s1}WATCH OUT.`)
	})

	t.Run("Loom Use immutability, Unwrap, and Digit conversion E2E", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		rawSRT := "1\n00:00:01,000 --> 00:00:03,000\n[سال ۱۴۰۴]\n"
		doc, err := format.Decode(strings.NewReader(rawSRT), subloom.FormatSRT)
		must.NoError(err)

		base := subloom.New(subloom.OnCues().ForLines().Do(subloom.Unwrap("[", "]")))
		extended := base.Use(preset.ConvertDigits(preset.DigitsEnglish))

		outBase, err := base.Weave(t.Context(), doc)
		must.NoError(err)
		is.Equal("سال ۱۴۰۴", outBase.Cues[0].PlainText())

		outExt, err := extended.Weave(t.Context(), doc)
		must.NoError(err)
		is.Equal("سال 1404", outExt.Cues[0].PlainText())
	})
}

func TestE2E_TagSimplifyAndRestore_MultiFormat(t *testing.T) {
	t.Parallel()

	t.Run("PerDocument with Dedupe and custom prefix across SRT cues", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		raw := strings.Join([]string{
			"1",
			"00:00:01,000 --> 00:00:03,000",
			"<i>Hello</i> <t1>literal</t1>",
			"",
			"2",
			"00:00:04,000 --> 00:00:06,000",
			"<i>World</i> and <b>bold</b>",
			"",
			"3",
			"00:00:07,000 --> 00:00:09,000",
			"<i>Line one",
			"Line two</i>",
		}, "\n")

		doc, err := format.Decode(strings.NewReader(raw), subloom.FormatSRT)
		must.NoError(err)

		simplified, table := tags.Simplify(doc, tags.PerDocument(), tags.Dedupe(), tags.WithPrefix("subtag"))
		// <i>..</i>, <b>..</b>, unpaired <i>, unpaired </i> -> 4 entries.
		is.Equal(4, table.Len())

		var simpBuf bytes.Buffer
		must.NoError(format.Encode(&simpBuf, simplified, subloom.FormatSRT))
		simpText := normalizeEOL(simpBuf.String())
		is.Contains(simpText, "<subtag1>Hello</subtag1> <t1>literal</t1>")
		is.Contains(simpText, "<subtag1>World</subtag1> and <subtag2>bold</subtag2>")

		edited := simplified.Clone()
		edited.Cues[0].Lines[0] = subloom.NewLine("<subtag1>سلام</subtag1> <t1>متن</t1>")
		edited.Cues[1].Lines[0] = subloom.NewLine("<subtag1>دنیا</subtag1> و <subtag2>درشت</subtag2>")

		restored, err := table.Restore(edited, tags.RestoreStrict)
		must.NoError(err)

		var outBuf bytes.Buffer
		must.NoError(format.Encode(&outBuf, restored, subloom.FormatSRT))
		outText := normalizeEOL(outBuf.String())
		is.Contains(outText, "<i>سلام</i> <t1>متن</t1>")
		is.Contains(outText, "<i>دنیا</i> و <b>درشت</b>")
		is.Contains(outText, "<i>Line one\nLine two</i>")
	})

	t.Run("VTT voice, class, and lang tags round-trip through Simplify and Restore", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.vtt")
		must.NoError(err)

		simplified, table := tags.Simplify(doc, tags.PerCue())
		edited := simplified.Clone()
		edited.Cues[1].Lines[0] = subloom.NewLine("<t1>مراقب باش!</t1>")

		restored, err := table.Restore(edited, tags.RestoreStrict)
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, restored, subloom.FormatVTT))
		encoded := normalizeEOL(buf.String())
		is.Contains(encoded, "<i>Welcome aboard.</i>")
		is.Contains(encoded, "<c.shout>مراقب باش!</c>")
	})

	t.Run("ASS Simplify and Restore leaves comment cues and drawing lines untouched", func(t *testing.T) {
		t.Parallel()

		is := assert.New(t)
		must := require.New(t)

		doc, err := format.DecodeFile("testdata/sample.ass")
		must.NoError(err)

		simplified, table := tags.Simplify(doc, tags.PerCue())
		restored, err := table.Restore(simplified, tags.RestoreStrict)
		must.NoError(err)

		var buf bytes.Buffer
		must.NoError(format.Encode(&buf, restored, subloom.FormatASS))
		encoded := normalizeEOL(buf.String())
		is.Contains(encoded, "Comment: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,Editor note: keep this comment")
		is.Contains(encoded, `Dialogue: 0,0:00:08.00,0:00:10.00,Default,,0,0,0,,{\p1}m 0 0 l 100 0 100 100 0 100{\p0}`)
		is.Contains(encoded, `{\an8}First line\NSecond line`)
	})
}
