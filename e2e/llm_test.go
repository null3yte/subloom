package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/null3yte/subloom"
	"github.com/null3yte/subloom/format"
	"github.com/null3yte/subloom/llm"
	llmpreset "github.com/null3yte/subloom/llm/preset"
	"github.com/null3yte/subloom/preset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestE2E_LLM_SRTSDHDeletion(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/sample.srt")
	must.NoError(err)

	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		is.Contains(req.SystemPrompt, "SDH sound descriptions")
		is.Contains(req.SystemPrompt, "speaker labels")
		is.Contains(req.SystemPrompt, "Do NOT delete or modify music cues")

		var chunk llm.Chunk
		must.NoError(json.Unmarshal([]byte(req.Messages[0].Content), &chunk))

		var resp llm.DefaultResponse
		for _, cue := range chunk.Cues {
			for _, line := range cue.Lines {
				if line.Text == "[DOOR CREAKING]" {
					resp.Delete = append(resp.Delete, llm.LineTarget{
						Cue:  cue.ID,
						Line: line.LineNumber,
					})
				}
			}
		}

		raw, _ := json.Marshal(resp)
		return &llm.CompletionResponse{
			Content: string(raw),
			Usage:   &llm.Usage{InputTokens: 40, OutputTokens: 15, TotalTokens: 55},
		}, nil
	})

	runner, err := llm.NewRunner(client,
		llm.WithConcurrency(2),
		llm.WithRPM(6000),
		llm.WithTPM(100000),
	)
	must.NoError(err)

	sdhRule, err := llmpreset.StripSDH(runner, llm.WithChunkSize(2))
	must.NoError(err)

	out, err := subloom.New(sdhRule).Weave(t.Context(), doc)
	must.NoError(err)

	var buf bytes.Buffer
	must.NoError(format.Encode(&buf, out, subloom.FormatSRT))
	got := normalizeEOL(buf.String())

	is.NotContains(got, "[DOOR CREAKING]")
	is.Contains(got, "<i>Hello,   world!</i>")
	is.Contains(got, "♪ Music playing ♪")
	is.Contains(got, `<font color="#00FF00">ΣΤΑΜΑΤΑ ΤΩΡΑ!</font>`)
}

func TestE2E_LLM_ASSPipeline(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/sample.ass")
	must.NoError(err)

	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		var chunk llm.Chunk
		must.NoError(json.Unmarshal([]byte(req.Messages[0].Content), &chunk))

		var resp llm.DefaultResponse
		for _, cue := range chunk.Cues {
			for _, line := range cue.Lines {
				if line.Text == "[SIGHS] Hello there" {
					resp.Edit = append(resp.Edit, llm.LineEdit{
						Cue:  cue.ID,
						Line: line.LineNumber,
						Text: "Hello there",
					})
				}
			}
		}

		raw, _ := json.Marshal(resp)
		return &llm.CompletionResponse{Content: string(raw)}, nil
	})

	runner, err := llm.NewRunner(client)
	must.NoError(err)

	sdhRule, err := llmpreset.StripSDH(runner, llm.WithTagMode(llm.TagModeOriginal))
	must.NoError(err)

	out, err := subloom.New(
		preset.CleanWhitespace(),
		sdhRule,
		preset.Renumber(),
	).Weave(t.Context(), doc)
	must.NoError(err)

	var buf bytes.Buffer
	must.NoError(format.Encode(&buf, out, subloom.FormatASS))
	got := normalizeEOL(buf.String())

	is.Contains(got, "Comment:")
	is.Contains(got, `{\p1}`)
	is.NotContains(got, "[SIGHS]")
}

func TestE2E_LLM_CustomStructOutput(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/sample.srt")
	must.NoError(err)

	type styledLine struct {
		CueID      int    `json:"cue_id"`
		LineNumber int    `json:"line_number"`
		Formatted  string `json:"formatted"`
	}
	type styledBatch struct {
		Edits []styledLine `json:"edits"`
	}

	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		must.NotNil(req.ResponseFormat)
		var chunk llm.Chunk
		must.NoError(json.Unmarshal([]byte(req.Messages[0].Content), &chunk))

		var batch styledBatch
		for _, cue := range chunk.Cues {
			if cue.ID == 4 {
				batch.Edits = append(batch.Edits, styledLine{
					CueID:      4,
					LineNumber: 2,
					Formatted:  "- Normal dialogue line.",
				})
			}
		}
		raw, _ := json.Marshal(batch)
		return &llm.CompletionResponse{Content: string(raw)}, nil
	})

	runner, err := llm.NewRunner(client)
	must.NoError(err)

	styleRule, err := runner.Rule("Prefix spoken lines in cue 4 with a dialogue dash.",
		llm.WithOutput(func(_ context.Context, _ llm.Chunk, out styledBatch) ([]llm.LineOperation, error) {
			ops := make([]llm.LineOperation, 0, len(out.Edits))
			for _, e := range out.Edits {
				ops = append(ops, llm.LineOperation{
					CueID:      e.CueID,
					LineNumber: e.LineNumber,
					Op:         llm.OpEditLine,
					Text:       e.Formatted,
				})
			}
			return ops, nil
		}),
	)
	must.NoError(err)

	out, err := subloom.New(styleRule).Weave(t.Context(), doc)
	must.NoError(err)

	var buf bytes.Buffer
	must.NoError(format.Encode(&buf, out, subloom.FormatSRT))
	is.Contains(normalizeEOL(buf.String()), "- Normal dialogue line.")
}

func TestE2E_LLM_HTTPSDKRetryAndVTT(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/sample.vtt")
	must.NoError(err)

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"rate limit"}}`)
			return
		}

		var payload struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := json.Unmarshal(raw, &payload); err != nil || len(payload.Messages) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		var chunk llm.Chunk
		if err := json.Unmarshal([]byte(payload.Messages[len(payload.Messages)-1].Content), &chunk); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		var resp llm.DefaultResponse
		for _, cue := range chunk.Cues {
			for _, line := range cue.Lines {
				if cue.ID == 2 {
					resp.Edit = append(resp.Edit, llm.LineEdit{
						Cue:  cue.ID,
						Line: line.LineNumber,
						Text: "<t1>WATCH</t1>",
					})
				}
			}
		}
		respJSON, _ := json.Marshal(resp)
		envelope, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": string(respJSON)}},
			},
			"usage": map[string]any{
				"prompt_tokens":     25,
				"completion_tokens": 12,
				"total_tokens":      37,
			},
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(envelope)
	}))
	defer srv.Close()

	runner, err := llm.NewFromSDK(
		llm.SDKConfig{
			SDK:        llm.SDKOpenAI,
			BaseURL:    srv.URL + "/v1",
			APIKey:     "test-key",
			Model:      "gpt-4o-mini",
			HTTPClient: &http.Client{Timeout: 5 * time.Second},
		},
		llm.WithAPIMaxRetries(1),
	)
	must.NoError(err)

	rule, err := llmpreset.StripSDH(runner)
	must.NoError(err)

	out, err := subloom.New(rule).Weave(t.Context(), doc)
	must.NoError(err)
	is.Equal(int32(2), calls.Load())

	var buf bytes.Buffer
	must.NoError(format.Encode(&buf, out, subloom.FormatVTT))
	got := normalizeEOL(buf.String())
	is.Contains(got, "STYLE\n::cue(.shout)")
	is.Contains(got, "<i>Welcome aboard.</i>")
	is.Contains(got, "<c.shout>WATCH</c>")
}

func TestE2E_LLM_MessyEpisodePipeline(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/messy_episode.srt")
	must.NoError(err)

	var attempts atomic.Int32
	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		if attempts.Add(1) == 1 {
			// First attempt violates strictly-subtractive constraint by adding a word.
			return &llm.CompletionResponse{
				Content: `{"edit":[{"cue":1,"line":1,"text":"Added extra word here"}]}`,
			}, nil
		}
		// Second attempt sees feedback and performs valid SDH deletions.
		is.GreaterOrEqual(len(req.Messages), 3)
		is.Contains(req.Messages[len(req.Messages)-1].Content, "strictly-subtractive")

		var chunk llm.Chunk
		must.NoError(json.Unmarshal([]byte(req.Messages[0].Content), &chunk))

		var resp llm.DefaultResponse
		for _, cue := range chunk.Cues {
			for _, line := range cue.Lines {
				switch line.Text {
				case "[DOOR SLAMS]", "JOHN:", "(sighs deeply", "and walks away)":
					resp.Delete = append(resp.Delete, llm.LineTarget{Cue: cue.ID, Line: line.LineNumber})
				}
			}
		}
		raw, _ := json.Marshal(resp)
		return &llm.CompletionResponse{Content: string(raw)}, nil
	})

	runner, err := llm.NewRunner(client, llm.WithConcurrency(1))
	must.NoError(err)

	sdhRule, err := llmpreset.StripSDH(runner, llm.WithChunkSize(20), llm.WithMaxRetries(1))
	must.NoError(err)

	out, err := subloom.New(
		preset.CleanWhitespace(),
		sdhRule,
		preset.FixRTL(preset.RTLMark),
		preset.Renumber(),
	).Weave(t.Context(), doc)
	must.NoError(err)
	is.Equal(int32(2), attempts.Load())

	var buf bytes.Buffer
	must.NoError(format.Encode(&buf, out, subloom.FormatSRT))
	got := normalizeEOL(buf.String())

	is.NotContains(got, "[DOOR SLAMS]")
	is.NotContains(got, "JOHN:")
	is.NotContains(got, "(sighs deeply")
	is.Contains(got, "\u200Fسلام به همه 123 نفر!")
	// Cue 9 was fully deleted, so renumbering produces 1..9 (9 cues total).
	is.Len(out.Cues, 9)
	is.Equal(9, out.Cues[len(out.Cues)-1].Index)
}

func TestE2E_LLM_SharedRunnerDisallowDelete(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	doc, err := format.DecodeFile("testdata/sample.srt")
	must.NoError(err)

	var callCount atomic.Int32
	client := llm.ClientFunc(func(_ context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
		n := callCount.Add(1)
		var chunk llm.Chunk
		must.NoError(json.Unmarshal([]byte(req.Messages[0].Content), &chunk))

		var resp llm.DefaultResponse
		if n == 1 {
			for _, cue := range chunk.Cues {
				for _, line := range cue.Lines {
					if line.Text == "[DOOR CREAKING]" {
						resp.Delete = append(resp.Delete, llm.LineTarget{Cue: cue.ID, Line: line.LineNumber})
					}
				}
			}
		} else {
			is.NotContains(req.SystemPrompt, "delete")
			for _, cue := range chunk.Cues {
				for _, line := range cue.Lines {
					if line.Text == "Normal   dialogue   line." {
						resp.Edit = append(resp.Edit, llm.LineEdit{
							Cue:  cue.ID,
							Line: line.LineNumber,
							Text: "Spoken dialogue line.",
						})
					}
				}
			}
		}
		raw, _ := json.Marshal(resp)
		return &llm.CompletionResponse{Content: string(raw)}, nil
	})

	runner, err := llm.NewRunner(client, llm.WithConcurrency(1))
	must.NoError(err)

	sdhRule, err := llmpreset.StripSDH(runner, llm.WithChunkSize(10))
	must.NoError(err)

	toneRule, err := runner.Rule("Polish dialogue lines.",
		llm.WithChunkSize(10),
		llm.WithAllowDelete(false),
	)
	must.NoError(err)

	out, err := subloom.New(sdhRule, toneRule, preset.Renumber()).Weave(t.Context(), doc)
	must.NoError(err)
	is.Equal(int32(2), callCount.Load())

	var buf bytes.Buffer
	must.NoError(format.Encode(&buf, out, subloom.FormatSRT))
	got := normalizeEOL(buf.String())
	is.NotContains(got, "[DOOR CREAKING]")
	is.Contains(got, "Spoken dialogue line.")
}
