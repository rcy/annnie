package track

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goirc/internal/responder/respondertest"
	"goirc/internal/youtube"
)

const pattern = `^!track (.+)$`

// fakeYouTube serves h in place of the YouTube Data API until the test ends.
func fakeYouTube(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	t.Setenv("YOUTUBE_API_KEY", "dummy")
	srv := httptest.NewServer(h)
	old := youtube.BaseURL
	youtube.BaseURL = srv.URL
	t.Cleanup(func() {
		youtube.BaseURL = old
		srv.Close()
	})
	return srv
}

func serveVideo(t *testing.T, id, title string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if got := q.Get("q"); got != "never gonna" {
			t.Errorf("q = %q, want %q", got, "never gonna")
		}
		if got := q.Get("key"); got != "dummy" {
			t.Errorf("key = %q, want dummy", got)
		}
		if got := q.Get("maxResults"); got != "1" {
			t.Errorf("maxResults = %q, want 1", got)
		}
		resp := map[string]any{
			"items": []any{map[string]any{
				"id":      map[string]any{"videoId": id},
				"snippet": map[string]any{"title": title},
			}},
		}
		_ = json.NewEncoder(w).Encode(resp)
	})
}

func TestHandle(t *testing.T) {
	fakeYouTube(t, serveVideo(t, "abc123", "Title"))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!track never gonna", pattern)
	r.AssertTexts(t, "Title — https://youtu.be/abc123")
}

func TestHandleLongTitle(t *testing.T) {
	fakeYouTube(t, serveVideo(t, "abc123", strings.Repeat("x", 350)))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!track never gonna", pattern)
	r.AssertTexts(t, strings.Repeat("x", 300)+"… — https://youtu.be/abc123")
}

func TestHandleAPIError(t *testing.T) {
	fakeYouTube(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"message":"quota"}}`))
	}))

	r := respondertest.New(t, "rcy", "#test", "!track never gonna", pattern)
	err := Handle(r)
	if err == nil || !strings.Contains(err.Error(), "quota") {
		t.Errorf("Handle error = %v, want one mentioning quota", err)
	}
	r.AssertNothingSent(t)
}

func TestHandleNoResults(t *testing.T) {
	fakeYouTube(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))

	r := respondertest.New(t, "rcy", "#test", "!track never gonna", pattern)
	if err := Handle(r); err == nil {
		t.Error("Handle returned nil error, want no results error")
	}
	r.AssertNothingSent(t)
}
