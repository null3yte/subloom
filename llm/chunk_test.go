package llm_test

import (
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChunkDocument(t *testing.T) {
	t.Parallel()

	t.Run("rejects nil document and non-positive chunk size", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		_, err := llm.ChunkDocument(nil, 10)
		must.ErrorIs(err, llm.ErrNilDocument)

		doc := &subloom.Document{Format: subloom.FormatSRT}
		_, err = llm.ChunkDocument(doc, 0)
		must.ErrorIs(err, llm.ErrInvalidChunkSize)

		_, err = llm.ChunkDocument(doc, -3)
		must.ErrorIs(err, llm.ErrInvalidChunkSize)
	})

	t.Run("returns empty slice for document with only comments and drawings", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Format: subloom.FormatASS,
			Cues: []subloom.Cue{
				{Comment: true, Lines: []subloom.Line{subloom.NewLine("comment")}},
				{Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "m 0 0"}}, true)}},
			},
		}

		chunks, err := llm.ChunkDocument(doc, 5)
		must.NoError(err)
		is.Empty(chunks)
	})

	t.Run("splits cues, skips comments and drawings, and assigns 1-based CueIDs", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Format: subloom.FormatASS,
			Cues: []subloom.Cue{
				{
					Index:   99,
					Comment: true,
					Lines:   []subloom.Line{subloom.NewLine("ignored comment")},
				},
				{
					Index:  10,
					Timing: subloom.Timing{Start: time.Second, End: 2 * time.Second},
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "m 0 0 l 1 1"}}, true),
						subloom.NewLine("First spoken"),
					},
				},
				{
					Index:  10, // duplicate subtitle index
					Timing: subloom.Timing{Start: 2 * time.Second, End: 3 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("Second spoken")},
				},
				{
					Index:  30,
					Timing: subloom.Timing{Start: 3 * time.Second, End: 4 * time.Second},
					Lines:  []subloom.Line{subloom.NewLine("Third spoken")},
				},
			},
		}

		chunks, err := llm.ChunkDocument(doc, 2)
		must.NoError(err)
		must.Len(chunks, 2)

		is.Equal(0, chunks[0].Index)
		is.Equal(subloom.FormatASS, chunks[0].Format)
		must.Len(chunks[0].Cues, 2)
		is.Equal(2, chunks[0].Cues[0].ID)
		is.Equal(10, chunks[0].Cues[0].Index)
		must.Len(chunks[0].Cues[0].Lines, 1)
		is.Equal(2, chunks[0].Cues[0].Lines[0].LineNumber)
		is.Equal("First spoken", chunks[0].Cues[0].Lines[0].Text)

		is.Equal(3, chunks[0].Cues[1].ID)
		is.Equal("Second spoken", chunks[0].Cues[1].Lines[0].Text)

		is.Equal(1, chunks[1].Index)
		must.Len(chunks[1].Cues, 1)
		is.Equal(4, chunks[1].Cues[0].ID)
		is.Equal("Third spoken", chunks[1].Cues[0].Lines[0].Text)
	})
}
