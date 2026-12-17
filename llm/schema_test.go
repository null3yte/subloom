package llm_test

import (
	"testing"

	"github.com/null3yte/subloom/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sampleCustomOutput struct {
	Items []struct {
		CueID int    `json:"cue_id" jsonschema:"description=Cue ID"`
		Text  string `json:"text,omitempty"`
	} `json:"items"`
}

func TestSchemaGeneration(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	def := llm.DefaultResponseFormat()
	must.NotNil(def)
	is.Equal("subtitle_changes", def.Name)
	is.True(def.Strict)
	is.NotContains(def.Schema, "$defs")
	is.NotContains(def.Schema, "$schema")
	props, ok := def.Schema["properties"].(map[string]any)
	must.True(ok)
	is.Contains(props, "delete")
	is.Contains(props, "edit")

	editOnly := llm.EditOnlyResponseFormat()
	must.NotNil(editOnly)
	is.Equal("subtitle_edits", editOnly.Name)
	is.True(editOnly.Strict)
	is.NotContains(editOnly.Schema, "$defs")
	is.NotContains(editOnly.Schema, "$schema")
	editProps, ok := editOnly.Schema["properties"].(map[string]any)
	must.True(ok)
	is.Contains(editProps, "edit")
	is.NotContains(editProps, "delete")

	rf, err := llm.SchemaFor(&sampleCustomOutput{},
		llm.WithSchemaName("custom_items"),
		llm.WithSchemaDescription("Custom subtitle output"),
		llm.WithSchemaStrict(false),
	)
	must.NoError(err)
	is.Equal("custom_items", rf.Name)
	is.Equal("Custom subtitle output", rf.Description)
	is.False(rf.Strict)
	is.NotContains(rf.Schema, "$defs")

	_, err = llm.SchemaFor(nil)
	must.ErrorIs(err, llm.ErrInvalidSchemaTarget)

	_, err = llm.SchemaFor(42)
	must.ErrorIs(err, llm.ErrInvalidSchemaTarget)

	// Struct value (non-pointer) is also accepted.
	valRF, err := llm.SchemaFor(sampleCustomOutput{})
	must.NoError(err)
	is.NotNil(valRF)
	is.Equal("sampleCustomOutput", valRF.Name)
}

func TestDefaultBuildRequest(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	chunk := llm.Chunk{
		Index: 0,
		Cues:  []llm.ChunkCue{{ID: 1, Lines: []llm.ChunkLine{{LineNumber: 1, Text: "Hi"}}}},
	}

	reqAllow, err := llm.DefaultBuildRequest("gpt-4o", chunk, llm.PromptContext{Prompt: "Clean"})
	must.NoError(err)
	must.NotNil(reqAllow.ResponseFormat)
	is.Equal("subtitle_changes", reqAllow.ResponseFormat.Name)

	reqNoDel, err := llm.DefaultBuildRequest("gpt-4o", chunk, llm.PromptContext{
		Prompt:         "Clean",
		DisallowDelete: true,
	})
	must.NoError(err)
	must.NotNil(reqNoDel.ResponseFormat)
	is.Equal("subtitle_edits", reqNoDel.ResponseFormat.Name)
}

func TestResponseParsing(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	ops, err := llm.DefaultParseResponse(&llm.CompletionResponse{
		Content: "```json\n{\"delete\":[{\"cue\":1,\"line\":2}],\"edit\":[{\"cue\":3,\"line\":1,\"text\":\"Hi\"}]}\n```",
	})
	must.NoError(err)
	must.Len(ops, 2)
	is.Equal(llm.OpDeleteLine, ops[0].Op)
	is.Equal(1, ops[0].CueID)
	is.Equal(2, ops[0].LineNumber)
	is.Equal(llm.OpEditLine, ops[1].Op)
	is.Equal("Hi", ops[1].Text)

	// Legacy operations envelope fallback.
	ops, err = llm.DefaultParseResponse(&llm.CompletionResponse{
		Content: `{"operations":[{"cue_id":1,"line_number":2,"op":"delete"}]}`,
	})
	must.NoError(err)
	must.Len(ops, 1)
	is.Equal(llm.OpDeleteLine, ops[0].Op)

	// Bare array fallback.
	ops, err = llm.DefaultParseResponse(&llm.CompletionResponse{
		Content: `[{"cue_id":2,"line_number":1,"op":"edit","text":"Hello"}]`,
	})
	must.NoError(err)
	must.Len(ops, 1)
	is.Equal(llm.OpEditLine, ops[0].Op)
	is.Equal("Hello", ops[0].Text)

	_, err = llm.DefaultParseResponse(&llm.CompletionResponse{Content: "not json"})
	must.ErrorIs(err, llm.ErrInvalidResponse)

	_, err = llm.DefaultParseResponse(&llm.CompletionResponse{Content: "null"})
	must.ErrorIs(err, llm.ErrInvalidResponse)

	_, err = llm.DefaultParseResponse(&llm.CompletionResponse{Content: `{"edits":[{"cue":1,"line":1,"text":"Hi"}]}`})
	must.ErrorIs(err, llm.ErrInvalidResponse)

	ops, err = llm.DefaultParseResponse(&llm.CompletionResponse{Content: `{}`})
	must.NoError(err)
	is.Empty(ops)

	_, err = llm.DefaultParseResponse(nil)
	must.ErrorIs(err, llm.ErrInvalidResponse)
}
