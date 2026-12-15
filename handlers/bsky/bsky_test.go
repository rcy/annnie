package bsky

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goirc/internal/ai"
	"goirc/internal/ai/aitest"
	"goirc/internal/responder/respondertest"
)

const pattern = `^!bsky$`

// fakeTrends serves h in place of the getTrends endpoint until the test ends.
func fakeTrends(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	old := trendsURL
	trendsURL = srv.URL
	t.Cleanup(func() {
		trendsURL = old
		srv.Close()
	})
}

func serveTrends(t *testing.T, trends []Trend, gotUA *string) {
	t.Helper()
	fakeTrends(t, func(w http.ResponseWriter, r *http.Request) {
		if gotUA != nil {
			*gotUA = r.Header.Get("User-Agent")
		}
		_ = json.NewEncoder(w).Encode(TrendsResponse{Trends: trends})
	})
}

func TestHandle(t *testing.T) {
	var trends []Trend
	counts := []int{5, 50, 20, 1, 90, 30, 10, 70, 40, 60}
	for i, c := range counts {
		trends = append(trends, Trend{DisplayName: fmt.Sprintf("t%d", c), Description: "d", PostCount: c, Category: "sports", Status: fmt.Sprint(i)})
	}
	trends = append(trends,
		Trend{DisplayName: "pol1", Description: "d", PostCount: 1000, Category: "politics"},
		Trend{DisplayName: "pol2", Description: "d", PostCount: 900, Category: "politics"},
	)
	var ua string
	serveTrends(t, trends, &ua)
	f := aitest.Install(t, aitest.Reply("stuff happened"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "!bsky", pattern)
	r.AssertTexts(t, "stuff happened")

	if ua != "github.com/rcy/annnie" {
		t.Errorf("User-Agent = %q", ua)
	}
	f.AssertCalls(t, 1)
	var want []string
	for _, c := range []int{90, 70, 60, 50, 40, 30, 20, 10} {
		want = append(want, fmt.Sprintf("t%d: d (%d posts, sports)", c, c))
	}
	if got := f.Calls()[0].UserPrompt; got != strings.Join(want, "\n") {
		t.Errorf("prompt =\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

func TestEmpty(t *testing.T) {
	serveTrends(t, nil, nil)
	f := aitest.Install(t)

	r := respondertest.New(t, "alice", "#chan", "!bsky", pattern)
	if err := Handle(r); err == nil || err.Error() != "no trends found" {
		t.Errorf("err = %v, want no trends found", err)
	}
	f.AssertCalls(t, 0)
	r.AssertNothingSent(t)
}

func TestBadStatus(t *testing.T) {
	fakeTrends(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	})
	aitest.Install(t)

	r := respondertest.New(t, "alice", "#chan", "!bsky", pattern)
	if err := Handle(r); err == nil || err.Error() != "getTrends: status 503" {
		t.Errorf("err = %v, want getTrends: status 503", err)
	}
}

func TestBadJSON(t *testing.T) {
	fakeTrends(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{not json"))
	})
	aitest.Install(t)

	r := respondertest.New(t, "alice", "#chan", "!bsky", pattern)
	if err := Handle(r); err == nil {
		t.Error("err = nil, want JSON error")
	}
}

func TestBilling(t *testing.T) {
	serveTrends(t, []Trend{{DisplayName: "x", PostCount: 1}}, nil)
	aitest.Install(t, aitest.Fail(ai.ErrBilling))

	r := respondertest.New(t, "alice", "#chan", "!bsky", pattern)
	if err := Handle(r); !errors.Is(err, ai.ErrBilling) {
		t.Errorf("err = %v, want ErrBilling", err)
	}
	r.AssertNothingSent(t)
}
