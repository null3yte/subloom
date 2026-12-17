package llm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/tags"
)

const (
	defaultChunkSize  = 25
	defaultMaxRetries = 2
)

type ruleConfig struct {
	prompt                 string
	model                  string
	chunkSize              int
	maxRetries             int
	tagMode                TagMode
	tagOptions             []tags.Option
	enforceSubtractive     bool
	enforceTagPreservation bool
	disallowDelete         bool
	responseFormat         *ResponseFormat
	requestBuilder         RequestBuilder
	responseParser         ResponseParser
	middlewares            []Middleware
	initErr                error
}

func defaultRuleConfig(prompt string) ruleConfig {
	return ruleConfig{
		prompt:     prompt,
		chunkSize:  defaultChunkSize,
		maxRetries: defaultMaxRetries,
		tagMode:    TagModeSimplified,
		tagOptions: []tags.Option{tags.PerCue(), tags.Dedupe()},
	}
}

// RuleOption configures an individual LLM Rule constructed via Runner.Rule.
type RuleOption func(*ruleConfig)

// WithRuleModel overrides the Runner's default model identifier for this rule.
func WithRuleModel(model string) RuleOption {
	return func(c *ruleConfig) {
		c.model = model
	}
}

// WithChunkSize sets the maximum number of non-comment cues per LLM request.
func WithChunkSize(n int) RuleOption {
	return func(c *ruleConfig) {
		c.chunkSize = n
	}
}

// WithMaxRetries sets the maximum number of self-correction retry turns per chunk.
// Set to 0 to fail immediately without feeding errors back to the model.
func WithMaxRetries(n int) RuleOption {
	return func(c *ruleConfig) {
		c.maxRetries = n
	}
}

// WithTagMode selects whether inline tags are simplified or kept in native format.
func WithTagMode(mode TagMode) RuleOption {
	return func(c *ruleConfig) {
		c.tagMode = mode
	}
}

// WithTagOptions customizes tags.Simplify behavior when TagModeSimplified is active.
func WithTagOptions(opts ...tags.Option) RuleOption {
	return func(c *ruleConfig) {
		c.tagOptions = slices.Clone(opts)
	}
}

// WithSubtractiveOnly enforces that edits only remove text and never add or reword words.
func WithSubtractiveOnly() RuleOption {
	return func(c *ruleConfig) {
		c.enforceSubtractive = true
	}
}

// WithTagPreservation enforces that edited lines preserve all inline tags intact.
func WithTagPreservation() RuleOption {
	return func(c *ruleConfig) {
		c.enforceTagPreservation = true
	}
}

// WithAllowDelete controls whether the model is permitted to delete subtitle lines.
// Deletion is enabled by default. Passing false removes "delete" from the default
// output schema and prompt and rejects any delete operation during validation.
func WithAllowDelete(allow bool) RuleOption {
	return func(c *ruleConfig) {
		c.disallowDelete = !allow
	}
}

// WithSchema reflects a Go struct (or pointer to struct) into the request's ResponseFormat
// using github.com/invopop/jsonschema.
func WithSchema(target any, opts ...SchemaOption) RuleOption {
	return func(c *ruleConfig) {
		rf, err := SchemaFor(target, opts...)
		if err != nil {
			c.initErr = err
			return
		}
		c.responseFormat = rf
	}
}

// WithOutput reflects struct type T into the request's ResponseFormat, unmarshals
// model responses into T automatically, and invokes fn to map T into LineOperations.
func WithOutput[T any](fn func(ctx context.Context, chunk Chunk, out T) ([]LineOperation, error), opts ...SchemaOption) RuleOption {
	return func(c *ruleConfig) {
		if fn == nil {
			c.initErr = ErrNilOutputMapper
			return
		}
		rf, err := SchemaOf[T](opts...)
		if err != nil {
			c.initErr = err
			return
		}
		c.responseFormat = rf
		c.responseParser = func(ctx context.Context, chunk Chunk, resp *CompletionResponse) ([]LineOperation, error) {
			parsed, err := UnmarshalResponse[T](resp)
			if err != nil {
				return nil, err
			}
			return fn(ctx, chunk, parsed)
		}
	}
}

// WithResponseFormat sets a raw ResponseFormat directly as a low-level escape hatch.
func WithResponseFormat(rf *ResponseFormat) RuleOption {
	return func(c *ruleConfig) {
		c.responseFormat = rf
	}
}

// WithRequestBuilder overrides how CompletionRequest payloads are built for each chunk.
func WithRequestBuilder(fn RequestBuilder) RuleOption {
	return func(c *ruleConfig) {
		c.requestBuilder = fn
	}
}

// WithResponseParser overrides how CompletionResponse payloads are parsed into LineOperations.
func WithResponseParser(fn ResponseParser) RuleOption {
	return func(c *ruleConfig) {
		c.responseParser = fn
	}
}

// WithMiddleware wraps chunk processing so callers can intercept, log, or connect
// custom pipelines to subloom's validation and document application steps.
func WithMiddleware(mw ...Middleware) RuleOption {
	return func(c *ruleConfig) {
		for _, m := range mw {
			if m != nil {
				c.middlewares = append(c.middlewares, m)
			}
		}
	}
}

// Rule chunks subtitle documents, executes concurrent LLM requests via its parent Runner
// with optional validation and self-correction retries, and commits the resulting edits
// and deletions. Rule implements subloom.Rule.
type Rule struct {
	runner *Runner
	cfg    ruleConfig
}

var _ subloom.Rule = (*Rule)(nil)

func newRule(runner *Runner, prompt string, opts ...RuleOption) (*Rule, error) {
	if runner == nil || runner.client == nil {
		return nil, ErrNilClient
	}

	cfg := defaultRuleConfig(prompt)
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if err := validateRuleConfig(cfg); err != nil {
		return nil, err
	}

	return &Rule{
		runner: runner,
		cfg:    cfg,
	}, nil
}

func validateRuleConfig(cfg ruleConfig) error {
	if cfg.initErr != nil {
		return cfg.initErr
	}
	if cfg.chunkSize <= 0 {
		return ErrInvalidChunkSize
	}
	if cfg.maxRetries < 0 {
		return ErrNegativeRetries
	}
	if strings.TrimSpace(cfg.prompt) == "" && cfg.requestBuilder == nil {
		return ErrMissingPrompt
	}
	return nil
}

// Run clones doc, transforms it via the configured LLM pipeline, and returns the result.
func (r *Rule) Run(ctx context.Context, doc *subloom.Document) (*subloom.Document, error) {
	if r == nil || r.runner == nil || r.runner.client == nil {
		return nil, ErrNilClient
	}
	if doc == nil {
		return nil, ErrNilDocument
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var workDoc *subloom.Document
	var table *tags.Table
	tagPrefix := "t"

	if r.cfg.tagMode == TagModeSimplified {
		workDoc, table = tags.Simplify(doc, r.cfg.tagOptions...)
		tagPrefix = table.Prefix()
	} else {
		workDoc = doc.Clone()
	}

	chunks, err := ChunkDocument(workDoc, r.cfg.chunkSize)
	if err != nil {
		return nil, err
	}
	if len(chunks) == 0 {
		return doc.Clone(), nil
	}

	ops, err := r.executeChunks(ctx, chunks, workDoc.Format, tagPrefix)
	if err != nil {
		return nil, err
	}

	return applyOperationsInPlace(workDoc, ops, ApplyOptions{
		TagMode:                r.cfg.tagMode,
		EnforceTagPreservation: r.cfg.enforceTagPreservation,
		Table:                  table,
	})
}

// Apply executes the LLM pipeline and writes the transformed result into doc in place,
// implementing subloom.Rule.
func (r *Rule) Apply(ctx context.Context, doc *subloom.Document) error {
	out, err := r.Run(ctx, doc)
	if err != nil {
		return err
	}
	*doc = *out
	return nil
}

func (r *Rule) executeChunks(
	ctx context.Context,
	chunks []Chunk,
	format subloom.Format,
	tagPrefix string,
) ([]LineOperation, error) {
	handler := r.buildChunkHandler(format, tagPrefix)

	workerCount := min(r.runner.cfg.concurrency, len(chunks))
	jobs := make(chan int, len(chunks))
	for i := range chunks {
		jobs <- i
	}
	close(jobs)

	results := make([][]LineOperation, len(chunks))
	errs := make([]error, len(chunks))

	gCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	var wg sync.WaitGroup
	for range workerCount {
		wg.Go(func() {
			for idx := range jobs {
				if err := gCtx.Err(); err != nil {
					return
				}
				ops, err := handler(gCtx, chunks[idx])
				if err != nil {
					errs[idx] = err
					cancel(err)
					return
				}
				results[idx] = ops
			}
		})
	}
	wg.Wait()

	return collectChunkResults(ctx, results, errs)
}

func collectChunkResults(ctx context.Context, results [][]LineOperation, errs []error) ([]LineOperation, error) {
	for i, err := range errs {
		if err != nil {
			if _, ok := errors.AsType[*ChunkError](err); ok {
				return nil, err
			}
			return nil, &ChunkError{ChunkIndex: i, Cause: err}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var allOps []LineOperation
	for _, chunkOps := range results {
		allOps = append(allOps, chunkOps...)
	}
	return allOps, nil
}

func (r *Rule) buildChunkHandler(format subloom.Format, tagPrefix string) ChunkHandler {
	pctx := PromptContext{
		Prompt:                 r.cfg.prompt,
		TagMode:                r.cfg.tagMode,
		TagPrefix:              tagPrefix,
		EnforceSubtractive:     r.cfg.enforceSubtractive,
		EnforceTagPreservation: r.cfg.enforceTagPreservation,
		DisallowDelete:         r.cfg.disallowDelete,
		Format:                 format,
		ResponseFormat:         r.cfg.responseFormat,
	}
	valOpts := ValidationOptions{
		TagMode:                r.cfg.tagMode,
		Format:                 format,
		EnforceSubtractive:     r.cfg.enforceSubtractive,
		EnforceTagPreservation: r.cfg.enforceTagPreservation,
		DisallowDelete:         r.cfg.disallowDelete,
		TagPrefix:              tagPrefix,
	}

	complete := r.runner.wrapClient()
	base := func(ctx context.Context, chunk Chunk) ([]LineOperation, error) {
		return r.runChunkWithRetries(ctx, chunk, pctx, valOpts, complete)
	}

	handler := ChunkHandler(base)
	for _, mw := range slices.Backward(r.cfg.middlewares) {
		handler = mw(handler)
	}
	return handler
}

func (r *Rule) runChunkWithRetries(
	ctx context.Context,
	chunk Chunk,
	pctx PromptContext,
	valOpts ValidationOptions,
	complete CompleteFunc,
) ([]LineOperation, error) {
	req, err := r.buildRequest(ctx, chunk, pctx)
	if err != nil {
		return nil, &ChunkError{ChunkIndex: chunk.Index, Cause: err}
	}

	for attempt := 0; attempt <= r.cfg.maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		resp, err := complete(ctx, req)
		if err != nil {
			return nil, &ChunkError{ChunkIndex: chunk.Index, Cause: err}
		}

		ops, feedback, err := r.parseAndValidate(ctx, chunk, resp, attempt+1, valOpts)
		if err == nil {
			return ops, nil
		}

		if attempt == r.cfg.maxRetries {
			return nil, &ChunkError{
				ChunkIndex: chunk.Index,
				Cause:      fmt.Errorf("%w: %w", ErrRetriesExhausted, err),
			}
		}

		req = appendRetryTurn(req, resp, feedback)
	}

	return nil, &ChunkError{ChunkIndex: chunk.Index, Cause: ErrRetriesExhausted}
}

func (r *Rule) buildRequest(ctx context.Context, chunk Chunk, pctx PromptContext) (*CompletionRequest, error) {
	if r.cfg.requestBuilder != nil {
		return r.cfg.requestBuilder(ctx, chunk, pctx)
	}
	model := r.cfg.model
	if model == "" {
		model = r.runner.cfg.model
	}
	return DefaultBuildRequest(model, chunk, pctx)
}

func (r *Rule) parseAndValidate(
	ctx context.Context,
	chunk Chunk,
	resp *CompletionResponse,
	attempt int,
	valOpts ValidationOptions,
) ([]LineOperation, string, error) {
	var ops []LineOperation
	var parseErr error
	if r.cfg.responseParser != nil {
		ops, parseErr = r.cfg.responseParser(ctx, chunk, resp)
	} else {
		ops, parseErr = DefaultParseResponse(resp)
	}
	if parseErr != nil {
		customSchema := r.cfg.responseFormat != nil || r.cfg.responseParser != nil
		feedback := formatParseErrorFeedback(parseErr, customSchema, r.cfg.disallowDelete)
		return nil, feedback, parseErr
	}

	if err := ValidateOperations(chunk, ops, valOpts); err != nil {
		if valErr, ok := errors.AsType[*ValidationError](err); ok {
			valErr.Attempt = attempt
			return nil, valErr.ModelMessage(), valErr
		}
		return nil, err.Error(), err
	}

	return ops, "", nil
}

func formatParseErrorFeedback(err error, customSchema, disallowDelete bool) string {
	if customSchema {
		return fmt.Sprintf(
			"Your previous response could not be parsed (%v). Return ONLY valid JSON matching the configured output schema.",
			err,
		)
	}
	if disallowDelete {
		return fmt.Sprintf(
			"Your previous response could not be parsed (%v). Return ONLY valid JSON with \"edit\" ([{\"cue\":int,\"line\":int,\"text\":string}]).",
			err,
		)
	}
	return fmt.Sprintf(
		"Your previous response could not be parsed (%v). Return ONLY valid JSON with \"delete\" ([{\"cue\":int,\"line\":int}]) and \"edit\" ([{\"cue\":int,\"line\":int,\"text\":string}]).",
		err,
	)
}

func appendRetryTurn(req *CompletionRequest, resp *CompletionResponse, feedback string) *CompletionRequest {
	next := req.Clone()
	assistantText := ""
	if resp != nil {
		assistantText = resp.Content
	}
	next.Messages = append(next.Messages,
		Message{Role: RoleAssistant, Content: assistantText},
		Message{Role: RoleUser, Content: feedback},
	)
	return next
}
