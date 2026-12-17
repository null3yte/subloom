package preset_test

import (
	"context"
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/llm"
	llmpreset "github.com/null3yte/subloom/llm/preset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStripSDH(t *testing.T) {
	t.Parallel()

	t.Run("nil runner returns ErrNilClient", func(t *testing.T) {
		t.Parallel()
		_, err := llmpreset.StripSDH(nil)
		require.ErrorIs(t, err, llm.ErrNilClient)
	})

	t.Run("configures SDH prompt and strict defaults", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var gotPrompt string
		var gotProps map[string]any
		client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			gotPrompt = req.SystemPrompt
			must.NotNil(req.ResponseFormat)
			gotProps, _ = req.ResponseFormat.Schema["properties"].(map[string]any)
			return &llm.CompletionResponse{
				Content: `{"delete":[{"cue":2,"line":1}],"edit":[{"cue":1,"line":1,"text":"<t1>Hello!</t1>"}]}`,
			}, nil
		})

		runner, err := llm.NewRunner(client)
		must.NoError(err)

		rule, err := llmpreset.StripSDH(runner)
		must.NoError(err)

		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
							{Kind: subloom.SegmentText, Text: "[sighs] Hello!"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
						}, false),
					},
				},
				{Index: 2, Lines: []subloom.Line{subloom.NewLine("[DOOR SLAMS]")}},
			},
		}

		out, err := subloom.New(rule).Weave(t.Context(), doc)
		must.NoError(err)

		is.Contains(gotPrompt, "SDH sound descriptions")
		is.Contains(gotPrompt, "speaker labels")
		is.Contains(gotPrompt, "Preserve all tags")
		is.Contains(gotPrompt, "Strictly subtractive")
		is.Contains(gotProps, "delete")
		is.Contains(gotProps, "edit")
		must.Len(out.Cues, 1)
		is.Equal("Hello!", out.Cues[0].Lines[0].PlainText())
	})

	t.Run("allows overriding defaults via RuleOptions", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var gotPrompt string
		var gotProps map[string]any
		client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			gotPrompt = req.SystemPrompt
			gotProps, _ = req.ResponseFormat.Schema["properties"].(map[string]any)
			return &llm.CompletionResponse{
				Content: `{"edit":[{"cue":1,"line":1,"text":"<i>Hello!</i>"}]}`,
			}, nil
		})

		runner, err := llm.NewRunner(client)
		must.NoError(err)

		rule, err := llmpreset.StripSDH(runner,
			llm.WithAllowDelete(false),
			llm.WithTagMode(llm.TagModeOriginal),
		)
		must.NoError(err)

		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues: []subloom.Cue{
				{
					Index: 1,
					Lines: []subloom.Line{
						subloom.NewSegmentedLine([]subloom.Segment{
							{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
							{Kind: subloom.SegmentText, Text: "[sighs] Hello!"},
							{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
						}, false),
					},
				},
			},
		}

		out, err := rule.Run(t.Context(), doc)
		must.NoError(err)
		is.Contains(gotProps, "edit")
		is.NotContains(gotProps, "delete")
		is.Contains(gotPrompt, "native subtitle format")
		is.Equal("Hello!", out.Cues[0].Lines[0].PlainText())
	})
}
