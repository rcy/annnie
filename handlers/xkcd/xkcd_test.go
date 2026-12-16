package xkcd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"testing"

	"goirc/internal/responder/respondertest"
)

const pattern = `^!xkcd\b`

const latest = 100

// fakeAPI serves h in place of xkcd.com until the test ends.
func fakeAPI(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	old := apiBaseURL
	apiBaseURL = srv.URL
	t.Cleanup(func() {
		apiBaseURL = old
		srv.Close()
	})
	return srv
}

// fakeXKCD serves comics 1..latest, with /info.0.json as the latest.
func fakeXKCD(t *testing.T) {
	t.Helper()
	t.Setenv("ROOT_URL", "https://example.test")
	fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/info.0.json" {
			_, _ = fmt.Fprintf(w,`{"num":%d,"safe_title":"Comic %d"}`, latest, latest)
			return
		}
		var n int
		if _, err := fmt.Sscanf(r.URL.Path, "/%d/info.0.json", &n); err != nil || n < 1 || n > latest {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprintf(w,`{"num":%d,"safe_title":"Comic %d"}`, n, n)
	}))
}

func TestHandleLatest(t *testing.T) {
	fakeXKCD(t)
	r := respondertest.Run(t, Handle, "rcy", "#test", "!xkcd", pattern)
	r.AssertTexts(t, "#100: Comic 100 https://example.test/xkcd/100")
}

func TestHandleNumber(t *testing.T) {
	fakeXKCD(t)
	r := respondertest.Run(t, Handle, "rcy", "#test", "!xkcd 42", pattern)
	r.AssertTexts(t, "#42: Comic 42 https://example.test/xkcd/42")
}

func TestHandleRandom(t *testing.T) {
	fakeXKCD(t)
	r := respondertest.Run(t, Handle, "rcy", "#test", "!xkcd random", pattern)

	texts := r.Texts()
	if len(texts) != 1 {
		t.Fatalf("sent %q, want one message", texts)
	}
	m := regexp.MustCompile(`^#(\d+): Comic (\d+) https://example\.test/xkcd/(\d+)$`).FindStringSubmatch(texts[0])
	if m == nil || m[1] != m[2] || m[1] != m[3] {
		t.Fatalf("message %q does not look like a comic", texts[0])
	}
	if n, _ := strconv.Atoi(m[1]); n < 1 || n > latest-1 {
		t.Errorf("random comic %d, want 1..%d", n, latest-1)
	}
}

func TestHandleNotFound(t *testing.T) {
	fakeXKCD(t)
	r := respondertest.New(t, "rcy", "#test", "!xkcd 9999", pattern)
	err := Handle(r)
	if err == nil || err.Error() != "comic 9999 not found" {
		t.Errorf("err = %v, want comic 9999 not found", err)
	}
	r.AssertNothingSent(t)
}

func TestHandleUsage(t *testing.T) {
	fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
	}))
	r := respondertest.New(t, "rcy", "#test", "!xkcd 1 2", pattern)
	err := Handle(r)
	if err == nil || err.Error() != "usage: !xkcd [num|random]" {
		t.Errorf("err = %v, want usage error", err)
	}
	r.AssertNothingSent(t)
}
