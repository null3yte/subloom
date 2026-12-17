package llm_test

import (
	"testing"

	"github.com/null3yte/subloom/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompletionRequest_Clone(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver returns nil", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		var req *llm.CompletionRequest
		is.Nil(req.Clone())
	})

	t.Run("clones messages and headers independently", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		temp := 0.2
		orig := &llm.CompletionRequest{
			Model:        "gpt-4o",
			SystemPrompt: "sys",
			Messages:     []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
			Temperature:  &temp,
			MaxTokens:    256,
			Headers:      map[string]string{"X-Trace": "123"},
		}

		cloned := orig.Clone()
		must.NotNil(cloned)
		is.Equal(orig.Model, cloned.Model)
		is.Equal(orig.SystemPrompt, cloned.SystemPrompt)
		is.Equal(orig.Messages, cloned.Messages)
		is.Equal(orig.Headers, cloned.Headers)

		cloned.Messages = append(cloned.Messages, llm.Message{Role: llm.RoleAssistant, Content: "yo"})
		cloned.Messages[0].Content = "mutated"
		cloned.Headers["X-Trace"] = "999"

		is.Len(orig.Messages, 1)
		is.Equal("hi", orig.Messages[0].Content)
		is.Equal("123", orig.Headers["X-Trace"])
	})
}
