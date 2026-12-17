package llm

import (
	"context"
	"errors"
	"slices"
	"time"
)

const (
	defaultConcurrency       = 4
	defaultAPIMaxRetries     = 2
	defaultAPIRetryBaseDelay = 250 * time.Millisecond
	maxAPIRetryDelay         = 5 * time.Second
)

type runnerConfig struct {
	model             string
	concurrency       int
	rpm               int
	tpm               int
	apiMaxRetries     int
	apiRetryBaseDelay time.Duration
	clientMiddlewares []ClientMiddleware
}

func defaultRunnerConfig() runnerConfig {
	return runnerConfig{
		concurrency:       defaultConcurrency,
		apiMaxRetries:     defaultAPIMaxRetries,
		apiRetryBaseDelay: defaultAPIRetryBaseDelay,
	}
}

// Option configures shared runtime and provider settings on a Runner.
type Option func(*runnerConfig)

// WithModel sets the default model identifier passed in CompletionRequest.
func WithModel(model string) Option {
	return func(c *runnerConfig) {
		c.model = model
	}
}

// WithConcurrency sets the maximum number of concurrent chunk requests per rule execution.
func WithConcurrency(n int) Option {
	return func(c *runnerConfig) {
		c.concurrency = n
	}
}

// WithRPM sets the maximum requests per minute shared across all rules using this Runner (0 means unlimited).
func WithRPM(rpm int) Option {
	return func(c *runnerConfig) {
		c.rpm = rpm
	}
}

// WithTPM sets the maximum tokens per minute shared across all rules using this Runner (0 means unlimited).
func WithTPM(tpm int) Option {
	return func(c *runnerConfig) {
		c.tpm = tpm
	}
}

// WithAPIMaxRetries sets the maximum number of transient API error retries (e.g., 429/5xx)
// per completion call. Set to 0 to disable automatic transport/API retries.
func WithAPIMaxRetries(n int) Option {
	return func(c *runnerConfig) {
		c.apiMaxRetries = n
	}
}

// WithClientMiddleware wraps Client.Complete calls for tracing, caching, or rate limiting.
func WithClientMiddleware(mw ...ClientMiddleware) Option {
	return func(c *runnerConfig) {
		for _, m := range mw {
			if m != nil {
				c.clientMiddlewares = append(c.clientMiddlewares, m)
			}
		}
	}
}

// Runner holds shared LLM provider, concurrency, rate limiting, and API retry configuration
// used to construct one or more Rules via Runner.Rule.
type Runner struct {
	client  Client
	cfg     runnerConfig
	limiter *rateLimiter
}

// NewRunner constructs a Runner backed by client and configured with opts.
func NewRunner(client Client, opts ...Option) (*Runner, error) {
	if client == nil {
		return nil, ErrNilClient
	}

	cfg := defaultRunnerConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if err := validateRunnerConfig(cfg); err != nil {
		return nil, err
	}

	return &Runner{
		client:  client,
		cfg:     cfg,
		limiter: newRateLimiter(cfg.rpm, cfg.tpm),
	}, nil
}

func validateRunnerConfig(cfg runnerConfig) error {
	if cfg.concurrency <= 0 {
		return ErrInvalidConcurrency
	}
	if cfg.rpm < 0 || cfg.tpm < 0 {
		return ErrInvalidRateLimit
	}
	if cfg.apiMaxRetries < 0 {
		return ErrNegativeRetries
	}
	return nil
}

// NewFromSDK constructs a built-in SDK Client from sdkCfg and wraps it in a Runner.
// If WithModel was not passed in opts, sdkCfg.Model is used automatically.
func NewFromSDK(sdkCfg SDKConfig, opts ...Option) (*Runner, error) {
	client, err := NewClient(sdkCfg)
	if err != nil {
		return nil, err
	}

	allOpts := make([]Option, 0, len(opts)+1)
	allOpts = append(allOpts, WithModel(sdkCfg.Model))
	allOpts = append(allOpts, opts...)
	return NewRunner(client, allOpts...)
}

// Client returns the underlying Client configured on r, or nil if r is nil.
func (r *Runner) Client() Client {
	if r == nil {
		return nil
	}
	return r.client
}

// Rule constructs a subloom.Rule sharing r's provider client, rate limiter, concurrency,
// and API retry policy, using prompt as the required task instruction.
func (r *Runner) Rule(prompt string, opts ...RuleOption) (*Rule, error) {
	return newRule(r, prompt, opts...)
}

func (r *Runner) wrapClient() CompleteFunc {
	fn := r.client.Complete
	if r.limiter != nil {
		next := fn
		fn = func(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error) {
			est := estimateRequestTokens(req)
			if err := r.limiter.acquire(ctx, est); err != nil {
				return nil, err
			}
			resp, err := next(ctx, req)
			if resp != nil && resp.Usage != nil {
				r.limiter.reconcile(est, resp.Usage.TotalTokens)
			}
			return resp, err
		}
	}
	if r.cfg.apiMaxRetries > 0 {
		next := fn
		fn = r.withAPIRetry(next)
	}
	for _, mw := range slices.Backward(r.cfg.clientMiddlewares) {
		fn = mw(fn)
	}
	return fn
}

func (r *Runner) withAPIRetry(next CompleteFunc) CompleteFunc {
	return func(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error) {
		var lastErr error
		for attempt := 0; attempt <= r.cfg.apiMaxRetries; attempt++ {
			resp, err := next(ctx, req)
			if err == nil {
				return resp, nil
			}
			lastErr = err

			apiErr, ok := errors.AsType[*APIError](err)
			if !ok || !apiErr.Retryable || attempt == r.cfg.apiMaxRetries {
				return nil, err
			}

			delay := min(r.cfg.apiRetryBaseDelay<<attempt, maxAPIRetryDelay)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		return nil, lastErr
	}
}
