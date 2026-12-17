package llm_test

import (
	"testing"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateOperations_Subtractive(t *testing.T) {
	t.Parallel()

	chunk := llm.Chunk{
		Index:  0,
		Format: subloom.FormatSRT,
		Cues: []llm.ChunkCue{
			{
				ID: 1,
				Lines: []llm.ChunkLine{
					{LineNumber: 1, Text: "[SIGHS] Hello (laughing) there!"},
					{LineNumber: 2, Text: "<t1>JOHN: Wait for me.</t1>"},
				},
			},
		},
	}

	opts := llm.ValidationOptions{
		TagMode:                llm.TagModeSimplified,
		Format:                 subloom.FormatSRT,
		EnforceSubtractive:     true,
		EnforceTagPreservation: true,
		TagPrefix:              "t",
	}

	t.Run("allows pure removal and punctuation adjacency", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "Hello there!"},
			{CueID: 1, LineNumber: 2, Op: llm.OpEditLine, Text: "<t1>Wait for me.</t1>"},
		}, opts)
		must.NoError(err)
	})

	t.Run("rejects added words with human-like feedback", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "Hello there my friend!"},
		}, opts)
		must.ErrorIs(err, llm.ErrValidationFailed)

		var valErr *llm.ValidationError
		must.ErrorAs(err, &valErr)
		must.Len(valErr.Issues, 1)
		is.Equal(llm.IssueAdditiveEdit, valErr.Issues[0].Kind)
		is.Contains(valErr.ModelMessage(), "strictly-subtractive")
		is.Contains(valErr.ModelMessage(), "my")
		is.Contains(valErr.ModelMessage(), "friend")
	})

	t.Run("rejects merged words and inserted characters", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 2, Op: llm.OpEditLine, Text: "<t1>Wait forme.</t1>"},
		}, opts)
		must.ErrorIs(err, llm.ErrValidationFailed)

		err = llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "Hello, there!"},
		}, opts)
		must.ErrorIs(err, llm.ErrValidationFailed)
	})

	t.Run("allows additions when EnforceSubtractive is false", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		relaxed := opts
		relaxed.EnforceSubtractive = false
		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 2, Op: llm.OpEditLine, Text: "<t1>(Wait for me!)</t1>"},
		}, relaxed)
		must.NoError(err)
	})
}

func TestValidateOperations_TagsAndAddressing(t *testing.T) {
	t.Parallel()

	t.Run("simplified tag preservation", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		chunk := llm.Chunk{
			Cues: []llm.ChunkCue{{
				ID:    1,
				Lines: []llm.ChunkLine{{LineNumber: 1, Text: "<t1>[sighs] Hello</t1>"}},
			}},
		}
		opts := llm.ValidationOptions{
			TagMode:                llm.TagModeSimplified,
			EnforceTagPreservation: true,
			TagPrefix:              "t",
		}

		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "Hello"},
		}, opts)
		must.ErrorIs(err, llm.ErrValidationFailed)

		var valErr *llm.ValidationError
		must.ErrorAs(err, &valErr)
		is.Equal(llm.IssueTagsChanged, valErr.Issues[0].Kind)
		is.Contains(valErr.ModelMessage(), "<t1>")

		// Standalone override tag nested inside a paired tag must be allowed.
		nestedChunk := llm.Chunk{
			Cues: []llm.ChunkCue{{
				ID:    1,
				Lines: []llm.ChunkLine{{LineNumber: 1, Text: "<t1><t2>[sighs] Hello</t1>"}},
			}},
		}
		must.NoError(llm.ValidateOperations(nestedChunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "<t1><t2>Hello</t1>"},
		}, opts))

		// Unclosed paired tag must be rejected.
		must.ErrorIs(llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "<t1>Hello"},
		}, opts), llm.ErrValidationFailed)
	})

	t.Run("original tag preservation", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		chunk := llm.Chunk{
			Format: subloom.FormatSRT,
			Cues: []llm.ChunkCue{{
				ID:    1,
				Lines: []llm.ChunkLine{{LineNumber: 1, Text: "<i>[sighs] Hello</i>"}},
			}},
		}
		opts := llm.ValidationOptions{
			TagMode:                llm.TagModeOriginal,
			Format:                 subloom.FormatSRT,
			EnforceTagPreservation: true,
		}

		must.NoError(llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "<i>Hello</i>"},
		}, opts))

		must.Error(llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "Hello"},
		}, opts))
	})

	t.Run("addressing and op errors", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		chunk := llm.Chunk{
			Cues: []llm.ChunkCue{{
				ID:    1,
				Lines: []llm.ChunkLine{{LineNumber: 1, Text: "Hi"}},
			}},
		}

		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 99, LineNumber: 1, Op: llm.OpDeleteLine},
			{CueID: 1, LineNumber: 5, Op: llm.OpDeleteLine},
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "   "},
			{CueID: 1, LineNumber: 1, Op: llm.OpDeleteLine},
		}, llm.ValidationOptions{})

		var valErr *llm.ValidationError
		must.ErrorAs(err, &valErr)
		must.Len(valErr.Issues, 4)
		is.Equal(llm.IssueUnknownCue, valErr.Issues[0].Kind)
		is.Equal(llm.IssueUnknownLine, valErr.Issues[1].Kind)
		is.Equal(llm.IssueEmptyEdit, valErr.Issues[2].Kind)
		is.Equal(llm.IssueDuplicateOp, valErr.Issues[3].Kind)
	})

	t.Run("disallow delete rejects delete ops and omits delete hints", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		chunk := llm.Chunk{
			Cues: []llm.ChunkCue{{
				ID:    1,
				Lines: []llm.ChunkLine{{LineNumber: 1, Text: "Hello there"}},
			}},
		}
		opts := llm.ValidationOptions{
			EnforceSubtractive: true,
			DisallowDelete:     true,
		}

		// Valid edit succeeds.
		must.NoError(llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "Hello"},
		}, opts))

		// Delete is rejected with IssueDeleteNotAllowed.
		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpDeleteLine},
		}, opts)
		var valErr *llm.ValidationError
		must.ErrorAs(err, &valErr)
		must.Len(valErr.Issues, 1)
		is.Equal(llm.IssueDeleteNotAllowed, valErr.Issues[0].Kind)
		is.Equal("delete_not_allowed", valErr.Issues[0].Kind.String())
		is.Contains(valErr.ModelMessage(), "line deletion is disabled")

		// Empty edit message does not suggest "delete".
		err = llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "   "},
		}, opts)
		must.ErrorAs(err, &valErr)
		is.Equal(llm.IssueEmptyEdit, valErr.Issues[0].Kind)
		is.NotContains(valErr.Issues[0].Message, `put it in "delete"`)

		// Subtractive message does not suggest "delete".
		err = llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "Hello friend"},
		}, opts)
		must.ErrorAs(err, &valErr)
		is.Equal(llm.IssueAdditiveEdit, valErr.Issues[0].Kind)
		is.NotContains(valErr.Issues[0].Message, `use "delete"`)
	})

	t.Run("invalid op and balanced placeholder edge cases", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		chunk := llm.Chunk{
			Cues: []llm.ChunkCue{{
				ID:    1,
				Lines: []llm.ChunkLine{{LineNumber: 1, Text: "<t1><t2>Hello</t2></t1>"}},
			}},
		}

		// Unsupported op with DisallowDelete false and true.
		err := llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OperationKind("noop")},
		}, llm.ValidationOptions{})
		var valErr *llm.ValidationError
		must.ErrorAs(err, &valErr)
		is.Equal(llm.IssueInvalidOp, valErr.Issues[0].Kind)
		is.Contains(valErr.Issues[0].Message, `"delete" and "edit"`)

		err = llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OperationKind("noop")},
		}, llm.ValidationOptions{DisallowDelete: true})
		must.ErrorAs(err, &valErr)
		is.Equal(llm.IssueInvalidOp, valErr.Issues[0].Kind)
		is.Contains(valErr.Issues[0].Message, `Only "edit" is allowed`)

		// Misnested closing order must fail even though multiset counts match.
		err = llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "<t1><t2>Hello</t1></t2>"},
		}, llm.ValidationOptions{
			TagMode:                llm.TagModeSimplified,
			EnforceTagPreservation: true,
			TagPrefix:              "t",
		})
		must.ErrorAs(err, &valErr)
		is.Equal(llm.IssueTagsChanged, valErr.Issues[0].Kind)
		is.Contains(valErr.Issues[0].Message, "unbalanced")

		// Unexpected extra tag is reported.
		err = llm.ValidateOperations(chunk, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "<t1><t2>Hello</t2></t1><t3>"},
		}, llm.ValidationOptions{
			TagMode:                llm.TagModeSimplified,
			EnforceTagPreservation: true,
			TagPrefix:              "t",
		})
		must.ErrorAs(err, &valErr)
		is.Equal(llm.IssueTagsChanged, valErr.Issues[0].Kind)
		is.Contains(valErr.Issues[0].Message, "unexpected/unknown tags")
		is.Equal(valErr.ModelMessage(), llm.FormatCorrectionPrompt(valErr))
		is.Contains(llm.FormatCorrectionPrompt(nil), "previous response was invalid")
	})
}
