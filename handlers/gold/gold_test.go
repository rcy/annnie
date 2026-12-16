package gold

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"goirc/internal/responder/respondertest"
)

const pattern = `^!gold`

// fakeAPI serves h in place of the gold API until the test ends.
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
	t.Setenv("GOLD_API_TOKEN", "dummy-token")
	var gotToken string
	fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/XAU/CAD" {
			t.Errorf("path = %q, want /XAU/CAD", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		gotToken = r.Header.Get("x-access-token")
		_, _ = fmt.Fprint(w, `{"price": 3456.789}`)
	}))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!gold", pattern)

	r.AssertTexts(t, "gold is $3456.79 / oz t.")
	if gotToken != "dummy-token" {
		t.Errorf("x-access-token = %q, want dummy-token", gotToken)
	}
}

func TestHandleBadResponse(t *testing.T) {
	t.Setenv("GOLD_API_TOKEN", "dummy-token")
	fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))

	r := respondertest.New(t, "rcy", "#test", "!gold", pattern)
	if err := Handle(r); err == nil {
		t.Error("Handle returned nil error, want a decode error")
	}
	r.AssertNothingSent(t)
}
