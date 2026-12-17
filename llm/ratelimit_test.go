package llm

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRateLimiter(t *testing.T) {
	t.Parallel()

	t.Run("nil when both limits are non-positive", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		rl := newRateLimiter(0, 0)
		is.Nil(rl)
		must.NoError(rl.acquire(t.Context(), 100))
		rl.reconcile(100, 200) // must not panic
	})

	t.Run("caps single-request token reservation at tpm ceiling", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		rl := newRateLimiter(0, 50)
		must.NotNil(rl)

		// Requesting more than bucket capacity (50) is capped at 50 so it does not deadlock.
		must.NoError(rl.acquire(t.Context(), 5000))
	})

	t.Run("acquire returns context error when waiting on exhausted bucket", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		// rpm=6 -> burst=1, refill=0.1 req/s (10s per token)
		rl := newRateLimiter(6, 0)
		must.NotNil(rl)
		must.NoError(rl.acquire(t.Context(), 1))

		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Millisecond)
		defer cancel()

		err := rl.acquire(ctx, 1)
		must.ErrorIs(err, context.DeadlineExceeded)
		is.Less(rl.reqTokens, 1.0)
	})

	t.Run("reconcile adjusts tokens and clamps at tpm ceiling", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		rl := newRateLimiter(0, 1000)
		must.NotNil(rl)
		must.NoError(rl.acquire(t.Context(), 400))

		// Actual was 500 (100 more than estimated 400) -> deducts 100 more.
		rl.reconcile(400, 500)
		is.InDelta(500.0, rl.tokTokens, 20.0)

		// Actual was 100 (300 less than estimated, and delta=-300) -> refunds, clamped at 1000.
		rl.reconcile(1000, 100)
		is.LessOrEqual(rl.tokTokens, 1000.0)

		// No-op branches: non-positive actual or zero delta.
		before := rl.tokTokens
		rl.reconcile(100, 0)
		is.InDelta(before, rl.tokTokens, 1.0)
		rl.reconcile(100, 100)
		is.InDelta(before, rl.tokTokens, 1.0)
	})
}

func TestEstimateRequestTokens(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	is.Equal(0, estimateRequestTokens(nil))

	est := estimateRequestTokens(&CompletionRequest{
		SystemPrompt: "abcd", // 4 chars
		Messages: []Message{
			{Role: RoleUser, Content: "abcdefgh"}, // 8 + 16 = 24 chars
		},
	})
	// (4 + 24 + 3) / 4 = 7
	is.Equal(7, est)
}
