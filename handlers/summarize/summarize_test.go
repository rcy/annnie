package summarize

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goirc/internal/ai"
	"goirc/internal/ai/aitest"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const pattern = `^!summarize\s*$`

func setup(t *testing.T) {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "notes")
}

// seedLink inserts a link note for url in target.
func seedLink(t *testing.T, target, url, ogTitle, ogDesc string, anon bool) {
	t.Helper()
	_, err := db.DB.Exec(`insert into notes(nick, text, kind, target, anon, og_title, og_description) values('bob', ?, 'link', ?, ?, ?, ?)`,
		url, target, anon, ogTitle, ogDesc)
	if err != nil {
		t.Fatal(err)
	}
}

// serve starts a server that answers every request with status, content type
// and body.
func serve(t *testing.T, status int, contentType, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/page"
}

func TestNoLinks(t *testing.T) {
	setup(t)
	seedLink(t, "#chan", "http://anon.example", "", "", true)
	seedLink(t, "#other", "http://other.example", "", "", false)
	f := aitest.Install(t)

	r := respondertest.Run(t, Handle, "alice", "#chan", "!summarize", pattern)
	r.AssertTexts(t, "alice: no links posted here yet")
	f.AssertCalls(t, 0)
}

func TestHTML(t *testing.T) {
	setup(t)
	url := serve(t, 200, "text/html; charset=utf-8", `<html><head><title>Plain Title</title>
		<meta property="og:title" content="OG Title"></head>
		<body><nav>NAVTEXT</nav><article>The main article text.<script>SCRIPTTEXT</script></article></body></html>`)
	seedLink(t, "#chan", url, "", "", false)
	f := aitest.Install(t, aitest.Reply("a summary"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "!summarize", pattern)
	r.AssertTexts(t, "a summary")

	f.AssertCalls(t, 1)
	up := f.Calls()[0].UserPrompt
	for _, want := range []string{"URL: " + url, "Title: OG Title", "The main article text."} {
		if !strings.Contains(up, want) {
			t.Errorf("prompt missing %q:\n%s", want, up)
		}
	}
	for _, bad := range []string{"SCRIPTTEXT", "NAVTEXT"} {
		if strings.Contains(up, bad) {
			t.Errorf("prompt contains %q:\n%s", bad, up)
		}
	}
}

func TestPlainText(t *testing.T) {
	setup(t)
	url := serve(t, 200, "text/plain", "just some text")
	seedLink(t, "#chan", url, "", "", false)
	f := aitest.Install(t, aitest.Reply("ok"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "!summarize", pattern)
	r.AssertTexts(t, "ok")
	if up := f.Calls()[0].UserPrompt; !strings.HasSuffix(up, "\n\njust some text") {
		t.Errorf("prompt = %q", up)
	}
}

func TestNonHTMLUsesPreview(t *testing.T) {
	setup(t)
	url := serve(t, 200, "image/png", "\x89PNG")
	seedLink(t, "#chan", url, "Preview Title", "Preview desc", false)
	f := aitest.Install(t, aitest.Reply("ok"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "!summarize", pattern)
	r.AssertTexts(t, "ok")
	if up := f.Calls()[0].UserPrompt; !strings.Contains(up, "Preview Title\nPreview desc") {
		t.Errorf("prompt = %q", up)
	}
}

func TestNonHTMLNoPreview(t *testing.T) {
	setup(t)
	url := serve(t, 200, "image/png", "\x89PNG")
	seedLink(t, "#chan", url, "", "", false)
	f := aitest.Install(t)

	r := respondertest.Run(t, Handle, "alice", "#chan", "!summarize", pattern)
	r.AssertTexts(t, "alice: couldn't find any text to summarize at "+url)
	f.AssertCalls(t, 0)
}

func TestHTTPError(t *testing.T) {
	setup(t)
	url := serve(t, 500, "text/plain", "oops")
	seedLink(t, "#chan", url, "", "", false)
	f := aitest.Install(t)

	r := respondertest.New(t, "alice", "#chan", "!summarize", pattern)
	err := Handle(r)
	if want := "fetch " + url + ": status 500"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want %q", err, want)
	}
	r.AssertNothingSent(t)
	f.AssertCalls(t, 0)
}

func TestOneLine(t *testing.T) {
	setup(t)
	seedLink(t, "#chan", serve(t, 200, "text/plain", "text"), "", "", false)
	aitest.Install(t, aitest.Reply("line one\n\n  line two"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "!summarize", pattern)
	r.AssertTexts(t, "line one line two")
}

func TestTruncation(t *testing.T) {
	setup(t)
	seedLink(t, "#chan", serve(t, 200, "text/plain", "text"), "", "", false)
	aitest.Install(t, aitest.Reply(strings.Repeat("é", 500)))

	r := respondertest.Run(t, Handle, "alice", "#chan", "!summarize", pattern)
	r.AssertTexts(t, strings.Repeat("é", 399)+"…")
}

func TestBilling(t *testing.T) {
	setup(t)
	seedLink(t, "#chan", serve(t, 200, "text/plain", "text"), "", "", false)
	aitest.Install(t, aitest.Fail(ai.ErrBilling))

	r := respondertest.New(t, "alice", "#chan", "!summarize", pattern)
	if err := Handle(r); !errors.Is(err, ai.ErrBilling) {
		t.Errorf("err = %v, want ErrBilling", err)
	}
	r.AssertNothingSent(t)
}
