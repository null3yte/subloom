package preset_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
)

func makeCue(index int, lines ...string) subloom.Cue {
	cueLines := make([]subloom.Line, len(lines))
	for i, text := range lines {
		cueLines[i] = subloom.NewLine(text)
	}
	return subloom.Cue{
		Index:  index,
		Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
		Lines:  cueLines,
	}
}

func makeTimedCue(index int, start, end time.Duration, text string) subloom.Cue {
	return subloom.Cue{
		Index:  index,
		Timing: subloom.Timing{Start: start, End: end},
		Lines:  []subloom.Line{subloom.NewLine(text)},
	}
}

func assertCueLines(t *testing.T, doc *subloom.Document, wantCues [][]string) {
	t.Helper()
	must := require.New(t)
	is := assert.New(t)

	must.Len(doc.Cues, len(wantCues))
	for i, wantLines := range wantCues {
		gotLines := make([]string, len(doc.Cues[i].Lines))
		for j := range doc.Cues[i].Lines {
			gotLines[j] = doc.Cues[i].Lines[j].PlainText()
		}
		is.Equal(wantLines, gotLines)
	}
}
