package preset_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/preset"
)

func TestRenumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		cues        []subloom.Cue
		wantIndices []int
	}{
		{
			name:        "re-indexes non-comment cues sequentially from 1",
			cues:        []subloom.Cue{makeCue(10, "a"), makeCue(25, "b"), makeCue(99, "c")},
			wantIndices: []int{1, 2, 3},
		},
		{
			name: "skips comment cues without incrementing counter",
			cues: []subloom.Cue{
				makeCue(5, "first"),
				{Index: 42, Comment: true, Lines: []subloom.Line{subloom.NewLine("comment")}},
				makeCue(8, "second"),
			},
			wantIndices: []int{1, 42, 2},
		},
		{
			name:        "handles empty document",
			cues:        nil,
			wantIndices: []int{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			doc := &subloom.Document{Cues: tc.cues}
			rule := preset.Renumber()
			must.NoError(rule.Apply(context.Background(), doc))

			gotIndices := make([]int, len(doc.Cues))
			for i := range doc.Cues {
				gotIndices[i] = doc.Cues[i].Index
			}
			is.Equal(tc.wantIndices, gotIndices)
		})
	}

	t.Run("reusable rule resets numbering to 1 per Apply", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		rule := preset.Renumber()
		doc1 := &subloom.Document{Cues: []subloom.Cue{makeCue(5, "a"), makeCue(6, "b")}}
		doc2 := &subloom.Document{Cues: []subloom.Cue{makeCue(9, "c")}}

		must.NoError(rule.Apply(context.Background(), doc1))
		must.NoError(rule.Apply(context.Background(), doc2))

		is.Equal(1, doc1.Cues[0].Index)
		is.Equal(2, doc1.Cues[1].Index)
		is.Equal(1, doc2.Cues[0].Index)
	})

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		err := preset.Renumber().Apply(context.Background(), nil)
		is.ErrorIs(err, subloom.ErrNilDocument)
	})

	t.Run("cancelled context returns context error", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		doc := &subloom.Document{Cues: []subloom.Cue{makeCue(1, "a")}}
		err := preset.Renumber().Apply(ctx, doc)
		is.ErrorIs(err, context.Canceled)
	})
}

func TestRemoveEmptyCues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cues     []subloom.Cue
		wantText []string
	}{
		{
			name: "removes cues with no lines or whitespace-only lines",
			cues: []subloom.Cue{
				makeCue(1),
				makeCue(2, ""),
				makeCue(3, "   \t  "),
				makeCue(4, "Hello"),
				makeCue(5, "", "  "),
				makeCue(6, "World"),
			},
			wantText: []string{"Hello", "World"},
		},
		{
			name:     "keeps all non-empty cues",
			cues:     []subloom.Cue{makeCue(1, "One"), makeCue(2, "Two")},
			wantText: []string{"One", "Two"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			must := require.New(t)

			doc := &subloom.Document{Cues: tc.cues}
			err := preset.RemoveEmptyCues().Apply(context.Background(), doc)
			must.NoError(err)

			must.Len(doc.Cues, len(tc.wantText))
			for i, want := range tc.wantText {
				is.Equal(want, doc.Cues[i].PlainText())
			}
		})
	}

	t.Run("nil document returns ErrNilDocument", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		err := preset.RemoveEmptyCues().Apply(context.Background(), nil)
		is.ErrorIs(err, subloom.ErrNilDocument)
	})
}
