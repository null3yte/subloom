package subloom_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/match"
	"github.com/null3yte/subloom/preset"
	"github.com/null3yte/subloom/style"
)

func buildBenchDoc(cueCount int) *subloom.Document {
	cues := make([]subloom.Cue, cueCount)
	for i := range cueCount {
		start := time.Duration(i*2) * time.Second
		end := start + 1500*time.Millisecond
		var lines []subloom.Line
		switch i % 3 {
		case 0:
			lines = []subloom.Line{
				subloom.NewLine("[DOOR CREAKING]"),
				subloom.NewLine("Hello,   world!"),
			}
		case 1:
			lines = []subloom.Line{
				subloom.NewLine("WATCH OUT!"),
			}
		default:
			lines = []subloom.Line{
				subloom.NewLine("Normal dialogue line."),
			}
		}

		cues[i] = subloom.Cue{
			Index:  i + 1,
			Timing: subloom.Timing{Start: start, End: end},
			Lines:  lines,
		}
	}

	return &subloom.Document{
		Format: subloom.FormatSRT,
		Cues:   cues,
	}
}

func BenchmarkLoom_Weave(b *testing.B) {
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
		subloom.OnCues().Do(subloom.Shift(250*time.Millisecond)),
	)

	ctx := context.Background()
	for _, n := range []int{10, 100, 1000} {
		doc := buildBenchDoc(n)
		b.Run(fmt.Sprintf("cues=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				out, err := loom.Weave(ctx, doc)
				if err != nil {
					b.Fatal(err)
				}
				if len(out.Cues) == 0 {
					b.Fatal("unexpected empty document")
				}
			}
		})
	}
}
