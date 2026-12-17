package llm_test

import (
	"bytes"
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/llm"
	"github.com/null3yte/subloom/preset"
	"github.com/null3yte/subloom/style"
	"github.com/null3yte/subloom/tags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunner_ConcurrentChunksAndTagRestoration(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc := &subloom.Document{
		Format: subloom.FormatSRT,
		Cues: []subloom.Cue{
			{
				Index: 1,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "i", RawTag: "<i>"},
						{Kind: subloom.SegmentText, Text: "[MUSIC PLAYING]"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "i", RawTag: "</i>"},
					}, false),
				},
			},
			{
				Index: 2,
				Lines: []subloom.Line{
					subloom.NewSegmentedLine([]subloom.Segment{
						{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: "b", RawTag: "<b>"},
						{Kind: subloom.SegmentText, Text: "[sighs] Hello, world!"},
						{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: "b", RawTag: "</b>"},
					}, false),
				},
			},
			{
				Index: 3,
				Lines: []subloom.Line{
					subloom.NewLine("JOHN: Let's go."),
					subloom.NewLine("[DOOR SLAMS]"),
				},
			},
		},
	}

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var calls atomic.Int32

	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		inFlight.Add(-1)
		calls.Add(1)

		var chunk llm.Chunk
		if err := json.Unmarshal([]byte(req.Messages[0].Content), &chunk); err != nil {
			return nil, err
		}

		var resp llm.DefaultResponse
		for _, cue := range chunk.Cues {
			switch cue.ID {
			case 1:
				resp.Delete = append(resp.Delete, llm.LineTarget{Cue: 1, Line: 1})
			case 2:
				// Verify simplified placeholder <t1>...</t1> was passed.
				if cue.Lines[0].Text != "<t1>[sighs] Hello, world!</t1>" {
					return nil, assert.AnError
				}
				resp.Edit = append(resp.Edit, llm.LineEdit{
					Cue:  2,
					Line: 1,
					Text: "<t1>Hello, world!</t1>",
				})
			case 3:
				resp.Edit = append(resp.Edit, llm.LineEdit{Cue: 3, Line: 1, Text: "Let's go."})
				resp.Delete = append(resp.Delete, llm.LineTarget{Cue: 3, Line: 2})
			}
		}

		raw, _ := json.Marshal(resp)
		return &llm.CompletionResponse{Content: string(raw)}, nil
	})

	runner, err := llm.NewRunner(client,
		llm.WithConcurrency(2),
	)
	must.NoError(err)

	rule, err := runner.Rule("Delete SDH annotations and speaker labels.",
		llm.WithChunkSize(1),
		llm.WithSubtractiveOnly(),
		llm.WithTagPreservation(),
	)
	must.NoError(err)

	out, err := subloom.New(rule).Weave(t.Context(), doc)
	must.NoError(err)

	is.Equal(int32(3), calls.Load())
	is.LessOrEqual(maxInFlight.Load(), int32(2))

	// Cue 1 was pruned because its only line was deleted; cue 2 and 3 remain,
	// and cue 2's <b> tag was restored accurately despite cue 1's deletion.
	must.Len(out.Cues, 2)
	is.Equal(2, out.Cues[0].Index)
	is.Equal("Hello, world!", out.Cues[0].Lines[0].PlainText())

	var buf bytes.Buffer
	must.NoError(format.Encode(&buf, out, subloom.FormatSRT))
	is.Contains(buf.String(), "<b>Hello, world!</b>")
	is.Contains(buf.String(), "Let's go.")
	is.NotContains(buf.String(), "DOOR SLAMS")

	// Input document remained untouched.
	is.Len(doc.Cues, 3)
}

func TestRunner_SelfCorrectionRetryLoop(t *testing.T) {
	t.Parallel()

	t.Run("recovers after subtractive feedback", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues:   []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("[sighs] I am fine.")}}},
		}

		var attempts int
		var secondTurnFeedback string

		client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			attempts++
			if attempts == 1 {
				// Violates strictly-subtractive rule by adding "doing".
				return &llm.CompletionResponse{
					Content: `{"delete":[],"edit":[{"cue":1,"line":1,"text":"I am doing fine."}]}`,
				}, nil
			}
			// Second turn must include assistant output + human-like explanation.
			must.GreaterOrEqual(len(req.Messages), 3)
			secondTurnFeedback = req.Messages[len(req.Messages)-1].Content
			return &llm.CompletionResponse{
				Content: `{"delete":[],"edit":[{"cue":1,"line":1,"text":"I am fine."}]}`,
			}, nil
		})

		runner, err := llm.NewRunner(client)
		must.NoError(err)

		rule, err := runner.Rule("Remove SDH descriptions.",
			llm.WithMaxRetries(2),
			llm.WithSubtractiveOnly(),
		)
		must.NoError(err)

		out, err := rule.Run(t.Context(), doc)
		must.NoError(err)
		is.Equal(2, attempts)
		is.Contains(secondTurnFeedback, "strictly-subtractive")
		is.Contains(secondTurnFeedback, "doing")
		is.Equal("I am fine.", out.Cues[0].Lines[0].PlainText())
	})

	t.Run("exhausts retries and returns ValidationError", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		doc := &subloom.Document{
			Cues: []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("Hello.")}}},
		}

		client := llm.ClientFunc(func(_ context.Context, _ *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			return &llm.CompletionResponse{
				Content: `{"operations":[{"cue_id":1,"line_number":1,"op":"edit","text":"Hello there!"}]}`,
			}, nil
		})

		runner, err := llm.NewRunner(client)
		must.NoError(err)

		rule, err := runner.Rule("Remove SDH descriptions.",
			llm.WithMaxRetries(1),
			llm.WithSubtractiveOnly(),
		)
		must.NoError(err)

		_, err = rule.Run(t.Context(), doc)
		must.ErrorIs(err, llm.ErrRetriesExhausted)
		must.ErrorIs(err, llm.ErrValidationFailed)

		var chunkErr *llm.ChunkError
		must.ErrorAs(err, &chunkErr)
		assert.Equal(t, 0, chunkErr.ChunkIndex)
	})
}

func TestRunner_CustomOutputStructAndHooks(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	type myItem struct {
		ID   int    `json:"id"`
		Line int    `json:"line"`
		Text string `json:"text,omitempty"`
		Drop bool   `json:"drop"`
	}
	type myResponse struct {
		Items []myItem `json:"items"`
	}

	doc := &subloom.Document{
		Format: subloom.FormatSRT,
		Cues: []subloom.Cue{
			{Index: 1, Lines: []subloom.Line{subloom.NewLine("  [coughs] Hello  ")}},
			{Index: 2, Lines: []subloom.Line{subloom.NewLine("[applause]")}},
		},
	}

	var gotSchemaProps map[string]any
	var middlewareCalled bool

	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		must.NotNil(req.ResponseFormat)
		gotSchemaProps, _ = req.ResponseFormat.Schema["properties"].(map[string]any)
		return &llm.CompletionResponse{
			Content: `{"items":[{"id":1,"line":1,"text":"  Hello  ","drop":false},{"id":2,"line":1,"drop":true}]}`,
		}, nil
	})

	runner, err := llm.NewRunner(client)
	must.NoError(err)

	rule, err := runner.Rule("Remove SDH descriptions.",
		llm.WithOutput(func(_ context.Context, _ llm.Chunk, out myResponse) ([]llm.LineOperation, error) {
			ops := make([]llm.LineOperation, 0, len(out.Items))
			for _, item := range out.Items {
				op := llm.OpEditLine
				if item.Drop {
					op = llm.OpDeleteLine
				}
				ops = append(ops, llm.LineOperation{
					CueID:      item.ID,
					LineNumber: item.Line,
					Op:         op,
					Text:       item.Text,
				})
			}
			return ops, nil
		}),
		llm.WithMiddleware(func(next llm.ChunkHandler) llm.ChunkHandler {
			return func(ctx context.Context, chunk llm.Chunk) ([]llm.LineOperation, error) {
				middlewareCalled = true
				return next(ctx, chunk)
			}
		}),
		llm.WithSubtractiveOnly(),
	)
	must.NoError(err)

	// Chain deterministic presets with rule directly in Loom.
	out, err := subloom.New(
		rule,
		preset.CleanWhitespace(),
		preset.Renumber(),
	).Weave(t.Context(), doc)
	must.NoError(err)

	is.True(middlewareCalled)
	is.Contains(gotSchemaProps, "items")
	must.Len(out.Cues, 1)
	is.Equal(1, out.Cues[0].Index)
	is.Equal("Hello", out.Cues[0].Lines[0].PlainText())
}

func TestRunner_OriginalTagsAndASSCommentsDrawings(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	styledLine := subloom.NewSegmentedLine([]subloom.Segment{
		{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "an8", RawTag: `{\an8}`},
		{Kind: subloom.SegmentText, Text: "[SIGHS] Watch out!"},
	}, false)
	styledLine.ApplyStyle(style.Style{Bold: true})

	drawingLine := subloom.NewSegmentedLine([]subloom.Segment{
		{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: "p1", RawTag: `{\p1}`},
		{Kind: subloom.SegmentText, Text: "m 0 0 l 10 10"},
	}, true)

	doc := &subloom.Document{
		Format: subloom.FormatASS,
		Cues: []subloom.Cue{
			{Index: 1, Comment: true, Lines: []subloom.Line{subloom.NewLine("Translator note")}},
			{Index: 2, Lines: []subloom.Line{drawingLine, styledLine}},
		},
	}

	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		var chunk llm.Chunk
		must.NoError(json.Unmarshal([]byte(req.Messages[0].Content), &chunk))
		// Comment cue and drawing line must not be sent to the LLM.
		must.Len(chunk.Cues, 1)
		is.Equal(2, chunk.Cues[0].ID)
		must.Len(chunk.Cues[0].Lines, 1)
		is.Equal(2, chunk.Cues[0].Lines[0].LineNumber)
		is.Equal(`{\an8}[SIGHS] Watch out!`, chunk.Cues[0].Lines[0].Text)

		return &llm.CompletionResponse{
			Content: `{"operations":[{"cue_id":2,"line_number":2,"op":"edit","text":"{\\an8}Watch out!"}]}`,
		}, nil
	})

	runner, err := llm.NewRunner(client)
	must.NoError(err)

	rule, err := runner.Rule("Remove SDH descriptions.",
		llm.WithTagMode(llm.TagModeOriginal),
		llm.WithTagPreservation(),
		llm.WithSubtractiveOnly(),
		llm.WithTagOptions(tags.PerCue()),
	)
	must.NoError(err)

	out, err := rule.Run(t.Context(), doc)
	must.NoError(err)

	must.Len(out.Cues, 2)
	is.True(out.Cues[0].Comment)
	is.True(out.Cues[1].Lines[0].IsDrawing())
	is.Equal("Watch out!", out.Cues[1].Lines[1].PlainText())
	is.True(out.Cues[1].Lines[1].Style().Bold)
}

func TestRunner_ContextCancellationAndOptionValidation(t *testing.T) {
	t.Parallel()

	must := require.New(t)

	_, err := llm.NewRunner(nil)
	must.ErrorIs(err, llm.ErrNilClient)

	dummy := llm.ClientFunc(func(_ context.Context, _ *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		return &llm.CompletionResponse{Content: `{"operations":[]}`}, nil
	})

	_, err = llm.NewRunner(dummy, llm.WithConcurrency(0))
	must.ErrorIs(err, llm.ErrInvalidConcurrency)

	_, err = llm.NewRunner(dummy, llm.WithRPM(-1))
	must.ErrorIs(err, llm.ErrInvalidRateLimit)

	_, err = llm.NewRunner(dummy, llm.WithTPM(-1))
	must.ErrorIs(err, llm.ErrInvalidRateLimit)

	_, err = llm.NewRunner(dummy, llm.WithAPIMaxRetries(-1))
	must.ErrorIs(err, llm.ErrNegativeRetries)

	runner, err := llm.NewRunner(dummy)
	must.NoError(err)

	_, err = runner.Rule("Check cues.", llm.WithChunkSize(0))
	must.ErrorIs(err, llm.ErrInvalidChunkSize)

	_, err = runner.Rule("Check cues.", llm.WithMaxRetries(-1))
	must.ErrorIs(err, llm.ErrNegativeRetries)

	_, err = runner.Rule("Check cues.", llm.WithSchema("not a struct"))
	must.ErrorIs(err, llm.ErrInvalidSchemaTarget)

	_, err = runner.Rule("")
	must.ErrorIs(err, llm.ErrMissingPrompt)

	_, err = runner.Rule("   \n\t  ")
	must.ErrorIs(err, llm.ErrMissingPrompt)

	_, err = runner.Rule("Check cues.", llm.WithOutput[sampleCustomOutput](nil))
	must.ErrorIs(err, llm.ErrNilOutputMapper)

	// Custom RequestBuilder does not require a non-empty prompt.
	customReqRule, err := runner.Rule("", llm.WithRequestBuilder(func(_ context.Context, chunk llm.Chunk, _ llm.PromptContext) (*llm.CompletionRequest, error) {
		return llm.DefaultBuildRequest("m", chunk, llm.PromptContext{Prompt: "custom"})
	}))
	must.NoError(err)
	_ = customReqRule

	rule, err := runner.Rule("Check cues.")
	must.NoError(err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = rule.Run(ctx, &subloom.Document{Cues: []subloom.Cue{{Lines: []subloom.Line{subloom.NewLine("hi")}}}})
	must.ErrorIs(err, context.Canceled)
}

func TestRunner_RateLimitingAndDefaultPrompt(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	// BuildSystemPrompt has no hardcoded task instruction.
	prompt := llm.BuildSystemPrompt(llm.PromptContext{})
	is.NotContains(prompt, "SDH")
	is.NotContains(prompt, "Task:")

	// Explicit prompt populates the Task section.
	explicitPrompt := llm.BuildSystemPrompt(llm.PromptContext{Prompt: "Smooth tone."})
	is.Contains(explicitPrompt, "Task:\nSmooth tone.")

	// With RPM=1200 (20 req/sec) and 3 single-cue chunks, bucket starts at 1200 so
	// small bursts succeed immediately; with RPM=1 and 2 chunks, the second chunk
	// blocks on the limiter and respects context cancellation.
	doc := &subloom.Document{
		Cues: []subloom.Cue{
			{Index: 1, Lines: []subloom.Line{subloom.NewLine("one")}},
			{Index: 2, Lines: []subloom.Line{subloom.NewLine("two")}},
		},
	}

	client := llm.ClientFunc(func(_ context.Context, _ *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		return &llm.CompletionResponse{
			Content: `{"operations":[]}`,
			Usage:   &llm.Usage{TotalTokens: 10},
		}, nil
	})

	runner, err := llm.NewRunner(client,
		llm.WithConcurrency(1),
		llm.WithRPM(1),
		llm.WithTPM(100),
	)
	must.NoError(err)

	rule, err := runner.Rule("Check cues.", llm.WithChunkSize(1))
	must.NoError(err)

	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()

	_, err = rule.Run(ctx, doc)
	must.ErrorIs(err, context.DeadlineExceeded)
}

func TestRunner_APIRetrySafetyAndApplyGuards(t *testing.T) {
	t.Parallel()

	t.Run("retries transient APIError and succeeds", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var calls atomic.Int32
		client := llm.ClientFunc(func(_ context.Context, _ *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			if calls.Add(1) == 1 {
				return nil, &llm.APIError{
					SDK:        llm.SDKOpenAI,
					StatusCode: 503,
					Message:    "temporarily unavailable",
					Retryable:  true,
				}
			}
			return &llm.CompletionResponse{Content: `{"delete":[],"edit":[{"cue":1,"line":1,"text":"Hi"}]}`}, nil
		})

		runner, err := llm.NewRunner(client, llm.WithAPIMaxRetries(2))
		must.NoError(err)

		rule, err := runner.Rule("Remove SDH.")
		must.NoError(err)

		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues:   []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("[sighs] Hi")}}},
		}
		out, err := rule.Run(t.Context(), doc)
		must.NoError(err)
		is.Equal(int32(2), calls.Load())
		is.Equal("Hi", out.Cues[0].Lines[0].PlainText())
	})

	t.Run("does not retry non-retryable APIError", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var calls atomic.Int32
		client := llm.ClientFunc(func(_ context.Context, _ *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			calls.Add(1)
			return nil, &llm.APIError{
				SDK:        llm.SDKOpenAI,
				StatusCode: 401,
				Message:    "unauthorized",
				Retryable:  false,
			}
		})

		runner, err := llm.NewRunner(client, llm.WithAPIMaxRetries(3))
		must.NoError(err)

		rule, err := runner.Rule("Check cues.")
		must.NoError(err)

		doc := &subloom.Document{Cues: []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("Hi")}}}}
		_, err = rule.Run(t.Context(), doc)
		must.ErrorIs(err, llm.ErrAPIRequest)
		is.Equal(int32(1), calls.Load())
	})

	t.Run("typed-nil and zero-value Runner and Rule safety", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		var nilRunner *llm.Runner
		_, err := nilRunner.Rule("Check cues.")
		must.ErrorIs(err, llm.ErrNilClient)
		assert.Nil(t, nilRunner.Client())

		var nilRule *llm.Rule
		_, err = subloom.New(nilRule).Weave(t.Context(), &subloom.Document{})
		must.ErrorIs(err, llm.ErrNilClient)

		zeroRule := &llm.Rule{}
		_, err = zeroRule.Run(t.Context(), &subloom.Document{})
		must.ErrorIs(err, llm.ErrNilClient)

		_, err = llm.NewRunner(llm.ClientFunc(nil), llm.WithAPIMaxRetries(-1))
		must.ErrorIs(err, llm.ErrNegativeRetries)
	})

	t.Run("custom output prompt and retry feedback avoid default schema instructions", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		type outItem struct {
			Cue  int    `json:"cue"`
			Text string `json:"text"`
		}
		type outBatch struct {
			Items []outItem `json:"items"`
		}

		var attempts int
		var sawFeedback string
		client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			attempts++
			is.NotContains(req.SystemPrompt, `"delete"`)
			if attempts == 1 {
				return &llm.CompletionResponse{Content: "not json"}, nil
			}
			sawFeedback = req.Messages[len(req.Messages)-1].Content
			return &llm.CompletionResponse{Content: `{"items":[{"cue":1,"text":"Hello"}]}`}, nil
		})

		runner, err := llm.NewRunner(client)
		must.NoError(err)

		rule, err := runner.Rule("Format lines.",
			llm.WithOutput(func(_ context.Context, _ llm.Chunk, out outBatch) ([]llm.LineOperation, error) {
				var ops []llm.LineOperation
				for _, item := range out.Items {
					ops = append(ops, llm.LineOperation{
						CueID:      item.Cue,
						LineNumber: 1,
						Op:         llm.OpEditLine,
						Text:       item.Text,
					})
				}
				return ops, nil
			}, llm.WithSchemaName("custom_batch")),
			llm.WithMaxRetries(1),
		)
		must.NoError(err)

		doc := &subloom.Document{Cues: []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("Hi")}}}}
		out, err := rule.Run(t.Context(), doc)
		must.NoError(err)
		is.Equal("Hello", out.Cues[0].Lines[0].PlainText())
		is.NotContains(sawFeedback, `"delete"`)
		is.Contains(sawFeedback, "configured output schema")
	})

	t.Run("ApplyOperations rejects comment cues and drawing lines", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		doc := &subloom.Document{
			Format: subloom.FormatASS,
			Cues: []subloom.Cue{
				{Index: 1, Comment: true, Lines: []subloom.Line{subloom.NewLine("note")}},
				{Index: 2, Lines: []subloom.Line{subloom.NewSegmentedLine([]subloom.Segment{{Kind: subloom.SegmentText, Text: "m 0 0"}}, true)}},
			},
		}

		_, err := llm.ApplyOperations(doc, []llm.LineOperation{
			{CueID: 1, LineNumber: 1, Op: llm.OpEditLine, Text: "changed"},
		}, llm.ApplyOptions{})
		must.ErrorIs(err, llm.ErrValidationFailed)

		_, err = llm.ApplyOperations(doc, []llm.LineOperation{
			{CueID: 2, LineNumber: 1, Op: llm.OpDeleteLine},
		}, llm.ApplyOptions{})
		must.ErrorIs(err, llm.ErrValidationFailed)
	})
}

func TestRunner_DisallowDelete(t *testing.T) {
	t.Parallel()

	t.Run("removes delete from schema, prompt, and retry feedback", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var attempts int
		var sawSystemPrompt string
		var sawProps map[string]any
		var sawParseFeedback string

		client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			attempts++
			if attempts == 1 {
				sawSystemPrompt = req.SystemPrompt
				must.NotNil(req.ResponseFormat)
				sawProps, _ = req.ResponseFormat.Schema["properties"].(map[string]any)
				return &llm.CompletionResponse{Content: "not json"}, nil
			}
			if attempts == 2 {
				sawParseFeedback = req.Messages[len(req.Messages)-1].Content
				// Attempt a delete via legacy envelope to verify validation rejects it too.
				return &llm.CompletionResponse{
					Content: `{"operations":[{"cue_id":1,"line_number":1,"op":"delete"}]}`,
				}, nil
			}
			return &llm.CompletionResponse{
				Content: `{"edit":[{"cue":1,"line":1,"text":"Smoothed line."}]}`,
			}, nil
		})

		runner, err := llm.NewRunner(client)
		must.NoError(err)

		rule, err := runner.Rule("Smooth the tone of the dialogue.",
			llm.WithAllowDelete(false),
			llm.WithMaxRetries(2),
		)
		must.NoError(err)

		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues:   []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("Rough line.")}}},
		}
		out, err := rule.Run(t.Context(), doc)
		must.NoError(err)
		is.Equal(3, attempts)
		is.Contains(sawProps, "edit")
		is.NotContains(sawProps, "delete")
		is.NotContains(sawSystemPrompt, "delete")
		is.NotContains(sawParseFeedback, `"delete"`)
		is.Contains(sawParseFeedback, `"edit"`)
		is.Equal("Smoothed line.", out.Cues[0].Lines[0].PlainText())
	})

	t.Run("rejects delete emitted by custom WithOutput mapper", func(t *testing.T) {
		t.Parallel()
		must := require.New(t)

		type customOut struct {
			Cue int `json:"cue"`
		}
		client := llm.ClientFunc(func(_ context.Context, _ *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			return &llm.CompletionResponse{Content: `{"cue":1}`}, nil
		})

		runner, err := llm.NewRunner(client)
		must.NoError(err)

		rule, err := runner.Rule("Inspect cues.",
			llm.WithAllowDelete(false),
			llm.WithMaxRetries(0),
			llm.WithOutput(func(_ context.Context, _ llm.Chunk, out customOut) ([]llm.LineOperation, error) {
				return []llm.LineOperation{{CueID: out.Cue, LineNumber: 1, Op: llm.OpDeleteLine}}, nil
			}),
		)
		must.NoError(err)

		doc := &subloom.Document{
			Cues: []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("Hello")}}},
		}
		_, err = rule.Run(t.Context(), doc)
		must.ErrorIs(err, llm.ErrValidationFailed)
	})
}

func TestRunner_SharedAcrossMultipleRules(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	var models []string
	var prompts []string
	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		models = append(models, req.Model)
		prompts = append(prompts, req.SystemPrompt)
		if len(models) == 1 {
			return &llm.CompletionResponse{
				Content: `{"delete":[],"edit":[{"cue":1,"line":1,"text":"Hello there."}]}`,
			}, nil
		}
		return &llm.CompletionResponse{
			Content: `{"edit":[{"cue":1,"line":1,"text":"Hey there!"}]}`,
		}, nil
	})

	runner, err := llm.NewRunner(client,
		llm.WithModel("default-model"),
		llm.WithConcurrency(1),
	)
	must.NoError(err)
	is.NotNil(runner.Client())

	rule1, err := runner.Rule("Remove speaker labels.",
		llm.WithSubtractiveOnly(),
	)
	must.NoError(err)

	rule2, err := runner.Rule("Smooth tone.",
		llm.WithRuleModel("fast-model"),
		llm.WithAllowDelete(false),
	)
	must.NoError(err)

	doc := &subloom.Document{
		Format: subloom.FormatSRT,
		Cues:   []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("JOHN: Hello there.")}}},
	}

	out, err := subloom.New(rule1, rule2).Weave(t.Context(), doc)
	must.NoError(err)
	is.Equal([]string{"default-model", "fast-model"}, models)
	must.Len(prompts, 2)
	is.Contains(prompts[0], "Remove speaker labels.")
	is.Contains(prompts[1], "Smooth tone.")
	is.NotContains(prompts[1], "delete")
	is.Equal("Hey there!", out.Cues[0].Lines[0].PlainText())
}

func TestRunner_NewFromSDKAndClientMiddleware(t *testing.T) {
	t.Parallel()

	t.Run("NewFromSDK validates config and wires model", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		_, err := llm.NewFromSDK(llm.SDKConfig{SDK: llm.SDKOpenAI})
		must.ErrorIs(err, llm.ErrMissingModel)

		runner, err := llm.NewFromSDK(llm.SDKConfig{
			SDK:     llm.SDKOpenAI,
			BaseURL: "http://localhost:11434/v1",
			Model:   "llama3.2",
		})
		must.NoError(err)
		is.NotNil(runner.Client())
	})

	t.Run("WithClientMiddleware wraps calls in order and Run handles empty docs", func(t *testing.T) {
		t.Parallel()
		is := assert.New(t)
		must := require.New(t)

		var trace []string
		client := llm.ClientFunc(func(_ context.Context, _ *llm.CompletionRequest) (*llm.CompletionResponse, error) {
			trace = append(trace, "client")
			return &llm.CompletionResponse{Content: `{}`}, nil
		})

		mw1 := func(next llm.CompleteFunc) llm.CompleteFunc {
			return func(ctx context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
				trace = append(trace, "mw1:before")
				resp, err := next(ctx, req)
				trace = append(trace, "mw1:after")
				return resp, err
			}
		}
		mw2 := func(next llm.CompleteFunc) llm.CompleteFunc {
			return func(ctx context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
				trace = append(trace, "mw2:before")
				resp, err := next(ctx, req)
				trace = append(trace, "mw2:after")
				return resp, err
			}
		}

		runner, err := llm.NewRunner(client, llm.WithClientMiddleware(nil, mw1, mw2))
		must.NoError(err)

		rule, err := runner.Rule("Clean.",
			llm.WithResponseFormat(llm.EditOnlyResponseFormat()),
			llm.WithResponseParser(func(_ context.Context, _ llm.Chunk, resp *llm.CompletionResponse) ([]llm.LineOperation, error) {
				return llm.DefaultParseResponse(resp)
			}),
		)
		must.NoError(err)

		// Empty doc short-circuits without calling client.
		emptyOut, err := rule.Run(t.Context(), &subloom.Document{Format: subloom.FormatSRT})
		must.NoError(err)
		is.Empty(emptyOut.Cues)
		is.Empty(trace)

		// Non-empty doc invokes client middlewares in outer-to-inner order.
		doc := &subloom.Document{
			Format: subloom.FormatSRT,
			Cues:   []subloom.Cue{{Index: 1, Lines: []subloom.Line{subloom.NewLine("Hello")}}},
		}
		_, err = rule.Run(t.Context(), doc)
		must.NoError(err)
		is.Equal([]string{"mw1:before", "mw2:before", "client", "mw2:after", "mw1:after"}, trace)
	})
}
