package subloom_test

import (
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocumentClone(t *testing.T) {
	t.Parallel()

	t.Run("nil document returns nil", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		var doc *subloom.Document
		is.Nil(doc.Clone())
	})

	t.Run("deep copies header slices and cues", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		orig := &subloom.Document{
			Format: subloom.FormatASS,
			Header: subloom.Header{
				ScriptInfo: []subloom.KeyValue{{Key: "Title", Value: "Demo"}},
				Styles:     []string{"Default,Arial,20"},
				RawBlocks:  []subloom.HeaderBlock{{Name: "Fonts", Content: "font.ttf"}},
			},
			Cues: []subloom.Cue{
				{
					Index:  1,
					Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("hello")},
					Meta:   subloom.CueMeta{Style: "Default"},
				},
			},
		}

		cloned := orig.Clone()
		must.NotNil(cloned)
		is.Equal(orig, cloned)

		// Mutate clone and verify original is untouched.
		cloned.Format = subloom.FormatSRT
		cloned.Header.ScriptInfo[0].Value = "Changed"
		cloned.Header.Styles[0] = "Modified"
		cloned.Header.RawBlocks[0].Content = "other.ttf"
		cloned.Cues[0].Lines[0].SetText("world")
		cloned.Cues[0].Meta.Style = "Alt"

		is.Equal(subloom.FormatASS, orig.Format)
		is.Equal("Demo", orig.Header.ScriptInfo[0].Value)
		is.Equal("Default,Arial,20", orig.Header.Styles[0])
		is.Equal("font.ttf", orig.Header.RawBlocks[0].Content)
		is.Equal("hello", orig.Cues[0].Lines[0].PlainText())
		is.Equal("Default", orig.Cues[0].Meta.Style)
	})

	t.Run("formats constants", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		is.Equal(subloom.FormatSRT, subloom.Format("srt"))
		is.Equal(subloom.FormatASS, subloom.Format("ass"))
		is.Equal(subloom.FormatSSA, subloom.Format("ssa"))
		is.Equal(subloom.FormatVTT, subloom.Format("vtt"))
	})
}
