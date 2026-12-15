// Package respondertest provides a fake responder.Responder and helpers for
// testing IRC command handlers.
package respondertest

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"goirc/internal/responder"

	"github.com/jmoiron/sqlx"
)

// Message is one recorded Privmsgf call.
type Message struct {
	Target string
	Text   string
}

// Responder is a fake responder.Responder that records everything sent.
type Responder struct {
	nick, target, msg string
	matches           []string
	ctx               context.Context

	mu   sync.Mutex
	sent []Message
}

var _ responder.Responder = (*Responder)(nil)

// New builds a Responder for msg sent by nick to target, with matches filled
// from pattern the same way the bot does. It fails the test if msg does not
// match pattern, since the bot would never call the handler.
func New(t testing.TB, nick, target, msg, pattern string) *Responder {
	t.Helper()
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Fatalf("respondertest: bad pattern %q: %v", pattern, err)
	}
	matches := re.FindStringSubmatch(msg)
	if len(matches) == 0 {
		t.Fatalf("respondertest: message %q does not match %q", msg, pattern)
	}
	return &Responder{
		nick:    nick,
		target:  target,
		msg:     msg,
		matches: matches,
		ctx:     t.Context(),
	}
}

// Run builds a Responder with New, runs handler with it, and fails the test if
// the handler returns an error.
func Run(t testing.TB, handler func(responder.Responder) error, nick, target, msg, pattern string) *Responder {
	t.Helper()
	r := New(t, nick, target, msg, pattern)
	if err := handler(r); err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	return r
}

func (r *Responder) Context() context.Context { return r.ctx }
func (r *Responder) Target() string           { return r.target }
func (r *Responder) Nick() string             { return r.nick }
func (r *Responder) Msg() string              { return r.msg }
func (r *Responder) Matches() []string        { return r.matches }

// Match returns the trimmed submatch n. Like the bot, it panics if n is out
// of range.
func (r *Responder) Match(n int) string {
	return strings.TrimSpace(r.matches[n])
}

func (r *Responder) Privmsgf(target, format string, a ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, Message{Target: target, Text: fmt.Sprintf(format, a...)})
}

// Sent returns a copy of the messages sent so far.
func (r *Responder) Sent() []Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.sent)
}

// Texts returns the text of each message sent so far.
func (r *Responder) Texts() []string {
	var out []string
	for _, m := range r.Sent() {
		out = append(out, m.Text)
	}
	return out
}

// AssertSent checks that exactly want was sent, in order.
func (r *Responder) AssertSent(t testing.TB, want ...Message) {
	t.Helper()
	got := r.Sent()
	if !slices.Equal(got, want) {
		t.Errorf("sent:\n  %q\nwant:\n  %q", got, want)
	}
}

// AssertTexts checks that exactly want was sent, in order, all to the
// responder's own target.
func (r *Responder) AssertTexts(t testing.TB, want ...string) {
	t.Helper()
	msgs := make([]Message, len(want))
	for i, w := range want {
		msgs[i] = Message{Target: r.target, Text: w}
	}
	r.AssertSent(t, msgs...)
}

// AssertNothingSent checks that no messages were sent.
func (r *Responder) AssertNothingSent(t testing.TB) {
	t.Helper()
	if got := r.Sent(); len(got) != 0 {
		t.Errorf("sent %q, want nothing", got)
	}
}

// WaitForSent waits up to timeout for at least n messages to be sent, for
// handlers that send asynchronously. It fails the test on timeout.
func (r *Responder) WaitForSent(t testing.TB, n int, timeout time.Duration) []Message {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		got := r.Sent()
		if len(got) >= n {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d messages, got %q", n, got)
			return got
		}
		time.Sleep(time.Millisecond)
	}
}

var tableNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ResetTables pins db to one connection, so a :memory: database stays the
// same database throughout, and deletes every row from each named table.
// Pass goirc/model.DB as db.
func ResetTables(t testing.TB, db *sqlx.DB, tables ...string) {
	t.Helper()
	db.SetMaxOpenConns(1)
	for _, table := range tables {
		if !tableNameRe.MatchString(table) {
			t.Fatalf("respondertest: bad table name %q", table)
			return
		}
		if _, err := db.Exec("delete from " + table); err != nil {
			t.Fatalf("respondertest: delete from %s: %v", table, err)
			return
		}
	}
}
