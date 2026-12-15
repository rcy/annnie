package day

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"goirc/db/model"
	"goirc/image"
	"goirc/internal/ai"
	"goirc/internal/ai/aitest"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const (
	dayPattern = `^!day\b`
	imgPattern = `^!img (.+)$`
)

// dayServer serves body and records the requested paths.
type dayServer struct {
	mu    sync.Mutex
	paths []string
}

func (s *dayServer) Paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.paths...)
}

// resetDay empties dayDays and the configs table, fixes the clock at tm, and
// serves body in place of daysoftheyear.com. All are restored when the test
// ends.
func resetDay(t *testing.T, tm time.Time, body string) *dayServer {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "configs")

	ds := &dayServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ds.mu.Lock()
		ds.paths = append(ds.paths, r.URL.Path)
		ds.mu.Unlock()
		_, _ = w.Write([]byte(body))
	}))

	oldDays, oldFetch, oldNow := dayDays, fetchURL, now
	dayDays = make(map[string]*stack)
	fetchURL = func(day string) string { return srv.URL + "/days/" + day }
	now = func() time.Time { return tm }
	t.Cleanup(func() {
		dayDays, fetchURL, now = oldDays, oldFetch, oldNow
		srv.Close()
	})
	return ds
}

func vancouver(t *testing.T, month time.Month, day int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Vancouver")
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(2026, month, day, 12, 0, 0, 0, loc)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNationalDayStack(t *testing.T) {
	ds := resetDay(t, vancouver(t, time.June, 2), readFile(t, "testdata/jun02.html"))
	f := aitest.Install(t, aitest.Reply("brush up"), aitest.Reply("ciao"))

	r := respondertest.Run(t, NationalDay, "alice", "#chan", "!day", dayPattern)
	r.AssertTexts(t, "National I Love My Dentist Day: brush up")
	r = respondertest.Run(t, NationalDay, "alice", "#chan", "!day", dayPattern)
	r.AssertTexts(t, "Republic Day Italy: ciao")

	paths := ds.Paths()
	if len(paths) != 1 || !strings.HasSuffix(paths[0], "jun/02") {
		t.Errorf("fetched %q, want one fetch of jun/02", paths)
	}
	f.AssertCalls(t, 2)
	c := f.Calls()[0]
	if c.UserPrompt != "National I Love My Dentist Day" || c.UseTools || !strings.Contains(c.SystemPrompt, "Say something funny") {
		t.Errorf("params = %+v", c)
	}
}

func TestNationalDayOverride(t *testing.T) {
	resetDay(t, vancouver(t, time.June, 2), readFile(t, "testdata/jun02.html"))
	if _, err := db.DB.Exec(`insert into configs(key, value, nick) values('system', 'be terse', 'bob')`); err != nil {
		t.Fatal(err)
	}
	f := aitest.Install(t, aitest.Reply("ok"))

	respondertest.Run(t, NationalDay, "alice", "#chan", "!day", dayPattern)
	c := f.Calls()[0]
	if !strings.HasPrefix(c.SystemPrompt, "be terse.") || c.UserPrompt != "National I Love My Dentist Day" {
		t.Errorf("params = %+v", c)
	}
}

func TestNationalDayNoEvents(t *testing.T) {
	resetDay(t, vancouver(t, time.June, 2), `<html><body><h2 class="card__title"><a class="js-link-target">Cheese Festival</a></h2></body></html>`)
	f := aitest.Install(t)

	r := respondertest.Run(t, NationalDay, "alice", "#chan", "!day", dayPattern)
	r.AssertTexts(t, "thats it")
	f.AssertCalls(t, 0)
}

func TestNationalDayExhausted(t *testing.T) {
	resetDay(t, vancouver(t, time.June, 2), `<html><body><h2 class="card__title"><a class="js-link-target">National Cat Day</a></h2></body></html>`)
	f := aitest.Install(t, aitest.Reply("meow"))

	r := respondertest.Run(t, NationalDay, "alice", "#chan", "!day", dayPattern)
	r.AssertTexts(t, "National Cat Day: meow")
	r = respondertest.Run(t, NationalDay, "alice", "#chan", "!day", dayPattern)
	r.AssertTexts(t, "thats it")
	f.AssertCalls(t, 1)
}

func TestNationalDaySeptember(t *testing.T) {
	ds := resetDay(t, vancouver(t, time.September, 5), `<html></html>`)
	aitest.Install(t)

	respondertest.Run(t, NationalDay, "alice", "#chan", "!day", dayPattern)
	if paths := ds.Paths(); len(paths) != 1 || !strings.HasSuffix(paths[0], "sept/05") {
		t.Errorf("fetched %q, want sept/05", paths)
	}
}

func TestNationalDayBilling(t *testing.T) {
	resetDay(t, vancouver(t, time.June, 2), readFile(t, "testdata/jun02.html"))
	aitest.Install(t, aitest.Fail(ai.ErrBilling))

	r := respondertest.New(t, "alice", "#chan", "!day", dayPattern)
	if err := NationalDay(r); !errors.Is(err, ai.ErrBilling) {
		t.Errorf("err = %v, want ErrBilling", err)
	}
	r.AssertNothingSent(t)
}

// fakeGenerator replaces generateImage with one that records prompts and
// returns gi and err.
func fakeGenerator(t *testing.T, gi *image.GeneratedImage, err error) *[]string {
	t.Helper()
	var prompts []string
	old := generateImage
	generateImage = func(_ context.Context, prompt string) (*image.GeneratedImage, error) {
		prompts = append(prompts, prompt)
		return gi, err
	}
	t.Cleanup(func() { generateImage = old })
	return &prompts
}

func TestImage(t *testing.T) {
	gi := &image.GeneratedImage{GeneratedImage: model.GeneratedImage{ID: 42}}
	prompts := fakeGenerator(t, gi, nil)

	r := respondertest.Run(t, Image, "alice", "#chan", "!img a red cat", imgPattern)
	r.AssertTexts(t, gi.URL())
	if !strings.HasSuffix(gi.URL(), "/i/42") {
		t.Errorf("URL = %q", gi.URL())
	}
	if len(*prompts) != 1 || (*prompts)[0] != "a red cat" {
		t.Errorf("prompts = %q", *prompts)
	}
}

func TestImageRejected(t *testing.T) {
	fakeGenerator(t, nil, ai.ErrRejected)

	r := respondertest.New(t, "alice", "#chan", "!img a red cat", imgPattern)
	err := Image(r)
	if err == nil || !strings.HasPrefix(err.Error(), "rejected in ") {
		t.Errorf("err = %v, want rejected in ...", err)
	}
	r.AssertNothingSent(t)
}

func TestImageError(t *testing.T) {
	boom := errors.New("boom")
	fakeGenerator(t, nil, boom)

	r := respondertest.New(t, "alice", "#chan", "!img a red cat", imgPattern)
	if err := Image(r); !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
	r.AssertNothingSent(t)
}
