package llm

import (
	"context"
	"sync"
	"time"
)

// rateLimiter enforces optional RPM (requests per minute) and TPM (tokens per minute)
// token-bucket budgets across concurrent chunk workers.
// RPM burst capacity is capped at 10 seconds of the per-minute rate (minimum 1)
// so a high RPM setting cannot fire an entire minute's quota instantaneously at t=0.
type rateLimiter struct {
	mu           sync.Mutex
	rpm          int
	tpm          int
	reqBurst     float64
	reqTokens    float64
	tokTokens    float64
	lastRefill   time.Time
	reqPerSecond float64
	tokPerSecond float64
}

func newRateLimiter(rpm, tpm int) *rateLimiter {
	if rpm <= 0 && tpm <= 0 {
		return nil
	}
	var reqBurst float64
	if rpm > 0 {
		reqBurst = float64(max(1, min(rpm, rpm/6)))
	}
	return &rateLimiter{
		rpm:          rpm,
		tpm:          tpm,
		reqBurst:     reqBurst,
		reqTokens:    reqBurst,
		tokTokens:    float64(tpm),
		lastRefill:   time.Now(),
		reqPerSecond: float64(rpm) / 60.0,
		tokPerSecond: float64(tpm) / 60.0,
	}
}

// acquire blocks until 1 request slot (if rpm > 0) and estimatedTokens (if tpm > 0)
// are available, or until ctx is canceled.
func (l *rateLimiter) acquire(ctx context.Context, estimatedTokens int) error {
	if l == nil {
		return nil
	}

	reqCost := 0.0
	if l.rpm > 0 {
		reqCost = 1.0
	}
	tokCost := 0.0
	if l.tpm > 0 {
		// Cap single-request reservation at the full bucket capacity so a large
		// prompt cannot deadlock waiting for tokens above the bucket ceiling.
		tokCost = float64(min(max(1, estimatedTokens), l.tpm))
	}

	for {
		wait := l.tryConsume(reqCost, tokCost)
		if wait <= 0 {
			return nil
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (l *rateLimiter) tryConsume(reqCost, tokCost float64) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.refillLocked(now)

	var waitReq, waitTok time.Duration
	if l.rpm > 0 && l.reqTokens < reqCost {
		deficit := reqCost - l.reqTokens
		waitReq = time.Duration((deficit / l.reqPerSecond) * float64(time.Second))
	}
	if l.tpm > 0 && l.tokTokens < tokCost {
		deficit := tokCost - l.tokTokens
		waitTok = time.Duration((deficit / l.tokPerSecond) * float64(time.Second))
	}

	wait := max(waitReq, waitTok)
	if wait > 0 {
		return max(wait, time.Millisecond)
	}

	l.reqTokens -= reqCost
	l.tokTokens -= tokCost
	return 0
}

// reconcile adjusts the TPM bucket after a response reports actual token usage.
func (l *rateLimiter) reconcile(estimatedTokens, actualTokens int) {
	if l == nil || l.tpm <= 0 || actualTokens <= 0 {
		return
	}

	delta := actualTokens - min(max(1, estimatedTokens), l.tpm)
	if delta == 0 {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.refillLocked(time.Now())
	l.tokTokens -= float64(delta)
	if l.tokTokens > float64(l.tpm) {
		l.tokTokens = float64(l.tpm)
	}
}

func (l *rateLimiter) refillLocked(now time.Time) {
	elapsed := now.Sub(l.lastRefill).Seconds()
	if elapsed <= 0 {
		return
	}
	l.lastRefill = now

	if l.rpm > 0 {
		l.reqTokens = min(l.reqBurst, l.reqTokens+elapsed*l.reqPerSecond)
	}
	if l.tpm > 0 {
		l.tokTokens = min(float64(l.tpm), l.tokTokens+elapsed*l.tokPerSecond)
	}
}

func estimateRequestTokens(req *CompletionRequest) int {
	if req == nil {
		return 0
	}
	totalChars := len(req.SystemPrompt)
	for _, m := range req.Messages {
		totalChars += len(m.Content) + 16
	}
	return max(1, (totalChars+3)/4)
}
