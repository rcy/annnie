package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeOpenRouter struct {
	mu        sync.Mutex
	responses []string
	requests  []string
}

func newFakeOpenRouter(t *testing.T, responses ...string) *fakeOpenRouter {
	t.Helper()
	f := &fakeOpenRouter{responses: responses}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.requests = append(f.requests, string(body))
		if len(f.responses) == 0 {
			http.Error(w, `{"error":{"message":"no more canned responses"}}`, http.StatusInternalServerError)
			return
		}
		resp := f.responses[0]
		f.responses = f.responses[1:]
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)

	old := openRouterBaseURL
	openRouterBaseURL = srv.URL
	t.Cleanup(func() { openRouterBaseURL = old })
	return f
}

type diagLog struct {
	mu    sync.Mutex
	lines []string
}

func (d *diagLog) fn(s string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lines = append(d.lines, s)
}

func (d *diagLog) has(t *testing.T, prefix string, contains ...string) {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, l := range d.lines {
		if !strings.HasPrefix(l, prefix) {
			continue
		}
		ok := true
		for _, c := range contains {
			if !strings.Contains(l, c) {
				ok = false
				break
			}
		}
		if ok {
			return
		}
	}
	t.Errorf("no diag line with prefix %q containing %q; got:\n%s", prefix, contains, strings.Join(d.lines, "\n"))
}

func newDiagCtx() (context.Context, *diagLog) {
	d := &diagLog{}
	return WithDiagFunc(context.Background(), d.fn), d
}

type cannedToolCall struct {
	ID        string
	Name      string
	Arguments string
}

type cannedResp struct {
	Content          string
	Refusal          string
	Finish           string
	Native           string
	ToolCalls        []cannedToolCall
	PromptTokens     int
	CompletionTokens int
	ReasoningTokens  int
	Cost             *float64
}

func (c cannedResp) json(t *testing.T) string {
	t.Helper()
	msg := map[string]any{
		"role":    "assistant",
		"content": c.Content,
	}
	if c.Refusal != "" {
		msg["refusal"] = c.Refusal
	}
	if len(c.ToolCalls) > 0 {
		var tcs []map[string]any
		for _, tc := range c.ToolCalls {
			tcs = append(tcs, map[string]any{
				"id":   tc.ID,
				"type": "function",
				"function": map[string]any{
					"name":      tc.Name,
					"arguments": tc.Arguments,
				},
			})
		}
		msg["tool_calls"] = tcs
	}
	usage := map[string]any{
		"prompt_tokens":     c.PromptTokens,
		"completion_tokens": c.CompletionTokens,
		"total_tokens":      c.PromptTokens + c.CompletionTokens,
		"completion_tokens_details": map[string]any{
			"reasoning_tokens": c.ReasoningTokens,
		},
	}
	if c.Cost != nil {
		usage["cost"] = *c.Cost
	}
	resp := map[string]any{
		"id":      "gen-test",
		"object":  "chat.completion",
		"created": 1,
		"model":   "anthropic/claude-haiku-test",
		"choices": []map[string]any{{
			"index":                0,
			"message":              msg,
			"finish_reason":        c.Finish,
			"native_finish_reason": c.Native,
		}},
		"usage": usage,
	}
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func ptr[T any](v T) *T { return &v }

func TestCompleteOpenRouterPlainReply(t *testing.T) {
	newFakeOpenRouter(t, cannedResp{
		Content: "hello there", Finish: "stop", Native: "end_turn",
		PromptTokens: 10, CompletionTokens: 3, Cost: ptr(0.000123),
	}.json(t))
	ctx, d := newDiagCtx()

	out, err := CompleteOpenRouter(ctx, Params{SystemPrompt: "sys", UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "hello there" {
		t.Fatalf("got %q", out)
	}
	d.has(t, "RESP ", "finish=stop", "native=end_turn", "tokens=10/3(0)", "cost=$0.000123", "model=anthropic/claude-haiku-test")
	d.has(t, "OUT ", "hello there")
}

func TestCompleteOpenRouterEmptyStop(t *testing.T) {
	newFakeOpenRouter(t, cannedResp{Content: "", Finish: "stop"}.json(t))
	ctx, d := newDiagCtx()

	_, err := CompleteOpenRouter(ctx, Params{UserPrompt: "write brainfuck"})
	if !errors.Is(err, ErrEmptyResponse) {
		t.Fatalf("expected ErrEmptyResponse, got %v", err)
	}
	if !strings.Contains(err.Error(), "finish_reason=stop") {
		t.Errorf("error missing finish_reason: %v", err)
	}
	d.has(t, "ERR ", "empty response")
}

func TestCompleteOpenRouterEmptyLength(t *testing.T) {
	newFakeOpenRouter(t, cannedResp{
		Content: "", Finish: "length", Native: "max_tokens",
		CompletionTokens: 4096, ReasoningTokens: 4000,
	}.json(t))
	ctx, _ := newDiagCtx()

	_, err := CompleteOpenRouter(ctx, Params{UserPrompt: "write brainfuck"})
	if !errors.Is(err, ErrEmptyResponse) {
		t.Fatalf("expected ErrEmptyResponse, got %v", err)
	}
	for _, want := range []string{"finish_reason=length", "native=max_tokens", "reasoning_tokens=4000", "completion_tokens=4096"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
}

func TestCompleteOpenRouterRefusal(t *testing.T) {
	newFakeOpenRouter(t, cannedResp{
		Content: "", Refusal: "I can't help with that", Finish: "content_filter",
	}.json(t))
	ctx, d := newDiagCtx()

	_, err := CompleteOpenRouter(ctx, Params{UserPrompt: "something"})
	if !errors.Is(err, ErrEmptyResponse) {
		t.Fatalf("expected ErrEmptyResponse, got %v", err)
	}
	if !strings.Contains(err.Error(), "I can't help with that") {
		t.Errorf("error missing refusal text: %v", err)
	}
	d.has(t, "REFUSAL ", "I can't help with that")
}

func TestCompleteOpenRouterToolTurnTextThenEmpty(t *testing.T) {
	f := newFakeOpenRouter(t,
		cannedResp{
			Content: "here you go: ++[>+<-].",
			Finish:  "tool_calls",
			ToolCalls: []cannedToolCall{
				{ID: "call_1", Name: "get_current_time", Arguments: "{}"},
			},
		}.json(t),
		cannedResp{Content: "", Finish: "stop"}.json(t),
	)
	ctx, d := newDiagCtx()

	out, err := CompleteOpenRouter(ctx, Params{UserPrompt: "write brainfuck", UseTools: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "here you go: ++[>+<-]." {
		t.Fatalf("got %q", out)
	}
	d.has(t, "TXT ", "here you go")
	d.has(t, "TOOL get_current_time")

	if len(f.requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(f.requests))
	}
	if !strings.Contains(f.requests[1], `"role":"tool"`) || !strings.Contains(f.requests[1], `"call_1"`) {
		t.Errorf("second request missing tool message: %s", f.requests[1])
	}
}

func TestCompleteOpenRouterToolCallLabelledStop(t *testing.T) {
	f := newFakeOpenRouter(t,
		cannedResp{
			Content: "",
			Finish:  "stop",
			ToolCalls: []cannedToolCall{
				{ID: "call_1", Name: "get_current_time", Arguments: "{}"},
			},
		}.json(t),
		cannedResp{Content: "it is now", Finish: "stop"}.json(t),
	)
	ctx, d := newDiagCtx()

	out, err := CompleteOpenRouter(ctx, Params{UserPrompt: "what time", UseTools: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "it is now" {
		t.Fatalf("got %q", out)
	}
	if len(f.requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(f.requests))
	}
	d.has(t, "TOOL get_current_time")
}

func TestCompleteOpenRouterTruncatedWithContent(t *testing.T) {
	newFakeOpenRouter(t, cannedResp{
		Content: "partial answer", Finish: "length", CompletionTokens: 4096,
	}.json(t))
	ctx, d := newDiagCtx()

	out, err := CompleteOpenRouter(ctx, Params{UserPrompt: "long"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "partial answer" {
		t.Fatalf("got %q", out)
	}
	d.has(t, "WARN truncated")
}
