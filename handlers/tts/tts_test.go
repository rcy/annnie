package tts

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const pattern = `^!tts (.+)$`

// mp3 starts with an ID3 tag, which http.DetectContentType does not treat as
// HTML.
var mp3 = []byte("ID3\x04\x00\x00\x00\x00\x00\x00audio")

// fakeTTS serves h in place of the TTS service until the test ends, and
// empties the files table.
func fakeTTS(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "files")
	t.Setenv("ROOT_URL", "https://example.test")
	srv := httptest.NewServer(h)
	old := ttsBaseURL
	ttsBaseURL = srv.URL
	t.Cleanup(func() {
		ttsBaseURL = old
		srv.Close()
	})
	return srv
}

type fileRow struct {
	ID      int64
	Nick    string
	Content []byte
	Mime    *string
}

func files(t *testing.T) []fileRow {
	t.Helper()
	var rows []fileRow
	if err := db.DB.Select(&rows, `select id, nick, content, mime from files order by id`); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestHandle(t *testing.T) {
	fakeTTS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/translate_tts" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if got := q.Get("q"); got != "hello world" {
			t.Errorf("q = %q, want %q", got, "hello world")
		}
		if got := q.Get("tl"); got != "en" {
			t.Errorf("tl = %q, want en", got)
		}
		_, _ = w.Write(mp3)
	}))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!tts hello world", pattern)

	rows := files(t)
	if len(rows) != 1 {
		t.Fatalf("got %d files, want 1", len(rows))
	}
	f := rows[0]
	if f.Nick != "rcy" {
		t.Errorf("nick = %q, want rcy", f.Nick)
	}
	if string(f.Content) != string(mp3) {
		t.Errorf("content = %q, want %q", f.Content, mp3)
	}
	if f.Mime == nil || *f.Mime != "audio/mpeg" {
		t.Errorf("mime = %v, want audio/mpeg", f.Mime)
	}
	r.AssertTexts(t, fmt.Sprintf("rcy: https://example.test/uploads/%d", f.ID))
}

func TestHandleBadStatus(t *testing.T) {
	fakeTTS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!tts hello", pattern)
	r.AssertTexts(t, "tts error: status 503")
	if n := len(files(t)); n != 0 {
		t.Errorf("got %d files, want 0", n)
	}
}

func TestHandleNotAudio(t *testing.T) {
	fakeTTS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>sorry</body></html>"))
	}))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!tts hello", pattern)
	r.AssertTexts(t, "tts: no audio returned")
	if n := len(files(t)); n != 0 {
		t.Errorf("got %d files, want 0", n)
	}
}

func TestHandleEmpty(t *testing.T) {
	var requests int
	fakeTTS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = w.Write(mp3)
	}))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!tts    ", pattern)
	r.AssertNothingSent(t)
	if requests != 0 {
		t.Errorf("got %d requests, want 0", requests)
	}
}

func TestHandleTruncatesLongText(t *testing.T) {
	var gotLen int
	fakeTTS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLen = len(r.URL.Query().Get("q"))
		_, _ = w.Write(mp3)
	}))

	respondertest.Run(t, Handle, "rcy", "#test", "!tts "+strings.Repeat("a", 500), pattern)
	if gotLen != 420 {
		t.Errorf("q has %d chars, want 420", gotLen)
	}
}
