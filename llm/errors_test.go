package llm_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/null3yte/subloom/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIError_ErrorAndUnwrap(t *testing.T) {
	t.Parallel()

	cause := errors.New("connection reset")

	tests := []struct {
		name        string
		err         *llm.APIError
		wantMsg     string
		wantTargets []error
	}{
		{
			name:    "nil receiver",
			err:     nil,
			wantMsg: "",
		},
		{
			name: "status code present",
			err: &llm.APIError{
				SDK:        llm.SDKOpenAI,
				StatusCode: http.StatusTooManyRequests,
				Message:    "rate limited",
				Retryable:  true,
			},
			wantMsg:     "openai api error (status 429): rate limited",
			wantTargets: []error{llm.ErrAPIRequest},
		},
		{
			name: "transport cause without status code",
			err: &llm.APIError{
				SDK:   llm.SDKGemini,
				Cause: cause,
			},
			wantMsg:     "gemini api error: connection reset",
			wantTargets: []error{llm.ErrAPIRequest, cause},
		},
		{
			name: "message only without status code or cause",
			err: &llm.APIError{
				SDK:     llm.SDKOpenAI,
				Message: "unexpected failure",
			},
			wantMsg:     "openai api error: unexpected failure",
			wantTargets: []error{llm.ErrAPIRequest},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tt.wantMsg, tt.err.Error())
			if tt.err == nil {
				is.Nil(tt.err.Unwrap())
				return
			}
			for _, target := range tt.wantTargets {
				is.ErrorIs(tt.err, target)
			}
		})
	}
}

func TestIssueKind_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		kind llm.IssueKind
		want string
	}{
		{name: "unknown", kind: llm.IssueUnknown, want: "unknown"},
		{name: "unknown_cue", kind: llm.IssueUnknownCue, want: "unknown_cue"},
		{name: "unknown_line", kind: llm.IssueUnknownLine, want: "unknown_line"},
		{name: "duplicate_op", kind: llm.IssueDuplicateOp, want: "duplicate_op"},
		{name: "invalid_op", kind: llm.IssueInvalidOp, want: "invalid_op"},
		{name: "empty_edit", kind: llm.IssueEmptyEdit, want: "empty_edit"},
		{name: "tags_changed", kind: llm.IssueTagsChanged, want: "tags_changed"},
		{name: "additive_edit", kind: llm.IssueAdditiveEdit, want: "additive_edit"},
		{name: "delete_not_allowed", kind: llm.IssueDeleteNotAllowed, want: "delete_not_allowed"},
		{name: "out of range falls back to unknown", kind: llm.IssueKind(255), want: "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			is.Equal(tt.want, tt.kind.String())
		})
	}
}

func TestValidationError_Methods(t *testing.T) {
	t.Parallel()

	customCause := errors.New("custom parse failure")

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		var err *llm.ValidationError

		is.Empty(err.Error())
		is.Nil(err.Unwrap())
		is.Contains(err.ModelMessage(), "previous response was invalid")
	})

	t.Run("empty issues with non-validation cause", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)
		err := &llm.ValidationError{
			ChunkIndex: 2,
			Attempt:    1,
			Cause:      customCause,
		}

		is.Contains(err.Error(), "chunk 2 attempt 1")
		must.ErrorIs(err, llm.ErrValidationFailed)
		must.ErrorIs(err, customCause)
		is.Contains(err.ModelMessage(), "previous response was invalid")
	})

	t.Run("empty issues with ErrValidationFailed cause avoids duplicate sentinel", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		err := &llm.ValidationError{
			ChunkIndex: 0,
			Attempt:    2,
			Cause:      llm.ErrValidationFailed,
		}
		unwrapped := err.Unwrap()
		must.Len(unwrapped, 1)
		is.ErrorIs(err, llm.ErrValidationFailed)
	})

	t.Run("multiple issues formats summary and numbered model message", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		err := &llm.ValidationError{
			ChunkIndex: 1,
			Attempt:    3,
			Issues: []llm.ValidationIssue{
				{Message: "first problem"},
				{Message: "second problem"},
			},
		}

		is.Equal("chunk 1 attempt 3 (2 issue(s)): first problem", err.Error())
		must.ErrorIs(err, llm.ErrValidationFailed)
		msg := err.ModelMessage()
		is.Contains(msg, "1. first problem")
		is.Contains(msg, "2. second problem")
	})
}

func TestChunkError_ErrorAndUnwrap(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		var err *llm.ChunkError

		is.Empty(err.Error())
		is.NoError(err.Unwrap())
	})

	t.Run("wraps cause with chunk index", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)

		cause := errors.New("boom")
		err := &llm.ChunkError{ChunkIndex: 4, Cause: cause}

		is.Equal("chunk 4: boom", err.Error())
		is.ErrorIs(err, cause)
	})
}
