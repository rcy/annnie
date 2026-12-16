package hn

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"goirc/internal/responder/respondertest"
)

const pattern = `^!hn`

// fakeAPI serves h in place of the Hacker News API until the test ends.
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

func TestHandle(t *testing.T) {
	// The handler picks a random index among the first 30, so serve 30 ids.
	ids := make([]int, 30)
	for i := range ids {
		ids[i] = i + 1
	}
	var itemID int
	fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/beststories.json" {
			_ = json.NewEncoder(w).Encode(ids)
			return
		}
		var id int
		if _, err := fmt.Sscanf(r.URL.Path, "/item/%d.json", &id); err != nil {
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		itemID = id
		_, _ = fmt.Fprintf(w,`{"title":"Story %d","url":"https://example.test/%d"}`, id, id)
	}))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!hn", pattern)

	if itemID < 1 || itemID > 30 {
		t.Fatalf("fetched item %d, want one of 1..30", itemID)
	}
	r.AssertTexts(t, fmt.Sprintf("Story %d", itemID))
}

func TestHandleUpstreamError(t *testing.T) {
	fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
	}))

	r := respondertest.New(t, "rcy", "#test", "!hn", pattern)
	if err := Handle(r); err == nil {
		t.Error("Handle returned nil error, want a decode error")
	}
	r.AssertNothingSent(t)
}
