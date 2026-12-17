package subloom_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/match"
	"github.com/null3yte/subloom/preset"
	"github.com/null3yte/subloom/style"
	"github.com/null3yte/subloom/tags"
)

func ExampleLoom_Weave() {
	input := "1\n00:00:01,000 --> 00:00:03,000\n[DOOR CREAKING]\nWATCH OUT!\n"

	doc, err := format.Decode(strings.NewReader(input), subloom.FormatSRT)
	if err != nil {
		panic(err)
	}

	loom := subloom.New(
		preset.RemoveBracketed(),
		subloom.OnCues().
			ForLines(match.AllUpper(), match.MinLetters(3)).
			Do(
				subloom.Lower(),
				subloom.Wrap("(", ")"),
				subloom.Color(style.MustHex("#FFD700")),
			),
	)

	out, err := loom.Weave(context.Background(), doc)
	if err != nil {
		panic(err)
	}

	var buf bytes.Buffer
	if err := format.Encode(&buf, out, subloom.FormatSRT); err != nil {
		panic(err)
	}

	fmt.Print(buf.String())
	// Output:
	// 1
	// 00:00:01,000 --> 00:00:03,000
	// <font color="#FFD700">(watch out!)</font>
}

func ExampleChain() {
	doc := &subloom.Document{
		Format: subloom.FormatSRT,
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewLine("  Hello   world  "),
				},
			},
		},
	}

	cleanAndUpper := subloom.Chain(
		preset.CleanWhitespace(),
		subloom.OnCues().ForLines().Do(subloom.Upper()),
	)

	out, err := subloom.New(cleanAndUpper).Weave(context.Background(), doc)
	if err != nil {
		panic(err)
	}

	fmt.Println(out.Cues[0].Lines[0].PlainText())
	// Output:
	// HELLO WORLD
}

func Example_tagSimplifyAndRestore() {
	input := "1\n00:00:01,000 --> 00:00:03,000\n<i>Hello</i> world\n"
	doc, err := format.Decode(strings.NewReader(input), subloom.FormatSRT)
	if err != nil {
		panic(err)
	}

	simplified, table := tags.Simplify(doc, tags.PerCue(), tags.Dedupe())
	var simpBuf bytes.Buffer
	if err := format.Encode(&simpBuf, simplified, subloom.FormatSRT); err != nil {
		panic(err)
	}
	fmt.Print(simpBuf.String())

	edited := simplified.Clone()
	edited.Cues[0].Lines[0] = subloom.NewLine("<t1>Hola</t1> mundo")

	restored, err := table.Restore(edited, tags.RestoreStrict)
	if err != nil {
		panic(err)
	}

	var buf bytes.Buffer
	if err := format.Encode(&buf, restored, subloom.FormatSRT); err != nil {
		panic(err)
	}

	fmt.Print(buf.String())
	// Output:
	// 1
	// 00:00:01,000 --> 00:00:03,000
	// <t1>Hello</t1> world
	// 1
	// 00:00:01,000 --> 00:00:03,000
	// <i>Hola</i> mundo
}

func ExampleCueRule_ForLines() {
	input := "1\n00:00:01,000 --> 00:00:03,000\nDOOR SOUND\nhey! I'm back!\n"

	doc, err := format.Decode(strings.NewReader(input), subloom.FormatSRT)
	if err != nil {
		panic(err)
	}

	loom := subloom.New(
		subloom.OnCues().
			ForLines(match.AllUpper()).
			Do(subloom.Color(style.MustHex("#FFD700"))),
	)

	out, err := loom.Weave(context.Background(), doc)
	if err != nil {
		panic(err)
	}

	var buf bytes.Buffer
	if err := format.Encode(&buf, out, subloom.FormatSRT); err != nil {
		panic(err)
	}

	fmt.Print(buf.String())
	// Output:
	// 1
	// 00:00:01,000 --> 00:00:03,000
	// <font color="#FFD700">DOOR SOUND</font>
	// hey! I'm back!
}
