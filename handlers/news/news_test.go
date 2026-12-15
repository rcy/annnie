package news

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goirc/internal/ai"
	"goirc/internal/responder/respondertest"
	"goirc/news"
)

const pattern = `^!cnn\b(.+)?`

const cnnPage = `<html><body>
<div class="card--lite"> Volcano erupts </div>
<div class="card--lite">Markets rally</div>
</body></html>`

// fakeCNN serves h in place of CNN lite until the test ends. Each server has
// its own URL, so fetch.Get's cache does not leak between tests.
func fakeCNN(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	old := news.CNNURL
	news.CNNURL = srv.URL
	t.Cleanup(func() {
		news.CNNURL = old
		srv.Close()
	})
	return srv
}

func serveCNN(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(cnnPage))
}

// stubAI replaces ai.Complete until the test ends. The returned slice records
// the params of every call.
func stubAI(t *testing.T, reply string, err error) *[]ai.Params {
	t.Helper()
	var calls []ai.Params
	old := ai.Complete
	ai.Complete = func(ctx context.Context, p ai.Params) (string, error) {
		calls = append(calls, p)
		return reply, err
	}
	t.Cleanup(func() { ai.Complete = old })
	return &calls
}

func assertOneCall(t *testing.T, calls []ai.Params) ai.Params {
	t.Helper()
	if len(calls) != 1 {
		t.Fatalf("ai.Complete called %d times, want 1", len(calls))
	}
	return calls[0]
}

func TestHandle(t *testing.T) {
	fakeCNN(t, http.HandlerFunc(serveCNN))
	calls := stubAI(t, "the news", nil)

	r := respondertest.Run(t, Handle, "rcy", "#test", "!cnn", pattern)
	r.AssertTexts(t, "the news")

	p := assertOneCall(t, *calls)
	for _, h := range []string{"Volcano erupts", "Markets rally"} {
		if !strings.Contains(p.UserPrompt, h) {
			t.Errorf("UserPrompt %q does not contain %q", p.UserPrompt, h)
		}
	}
	if !strings.Contains(p.SystemPrompt, "420") {
		t.Errorf("SystemPrompt %q does not mention 420", p.SystemPrompt)
	}
}

func TestHandleTopic(t *testing.T) {
	fakeCNN(t, http.HandlerFunc(serveCNN))
	calls := stubAI(t, "science news", nil)

	r := respondertest.Run(t, Handle, "rcy", "#test", "!cnn science", pattern)
	r.AssertTexts(t, "science news")

	p := assertOneCall(t, *calls)
	for _, want := range []string{"topic: science", "Volcano erupts", "Markets rally"} {
		if !strings.Contains(p.UserPrompt, want) {
			t.Errorf("UserPrompt %q does not contain %q", p.UserPrompt, want)
		}
	}
}

func TestHandleCNNError(t *testing.T) {
	fakeCNN(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	calls := stubAI(t, "unused", nil)

	for _, msg := range []string{"!cnn", "!cnn science"} {
		t.Run(msg, func(t *testing.T) {
			r := respondertest.New(t, "rcy", "#test", msg, pattern)
			err := Handle(r)
			if err == nil || !strings.Contains(err.Error(), "bad code: 500") {
				t.Errorf("Handle error = %v, want one mentioning bad code: 500", err)
			}
			r.AssertNothingSent(t)
		})
	}
	if len(*calls) != 0 {
		t.Errorf("ai.Complete called %d times, want 0", len(*calls))
	}
}

func TestHandleAIError(t *testing.T) {
	fakeCNN(t, http.HandlerFunc(serveCNN))
	errAI := errors.New("ai down")
	stubAI(t, "", errAI)

	for _, msg := range []string{"!cnn", "!cnn science"} {
		t.Run(msg, func(t *testing.T) {
			r := respondertest.New(t, "rcy", "#test", msg, pattern)
			if err := Handle(r); !errors.Is(err, errAI) {
				t.Errorf("Handle error = %v, want %v", err, errAI)
			}
			r.AssertNothingSent(t)
		})
	}
}
