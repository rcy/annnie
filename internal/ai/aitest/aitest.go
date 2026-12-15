// Package aitest provides a fake ai.Complete for testing handlers that call
// the AI completion layer.
//
// Install swaps the package-level ai.Complete, so tests that use it must not
// call t.Parallel().
package aitest

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"goirc/internal/ai"
)

// Response is one canned result of ai.Complete.
type Response struct {
	Text string
	Err  error
}

// Reply is a Response that returns text.
func Reply(text string) Response { return Response{Text: text} }

// Fail is a Response that returns err.
func Fail(err error) Response { return Response{Err: err} }

// ErrUnexpectedCall is returned when ai.Complete is called more times than
// there are canned responses.
var ErrUnexpectedCall = errors.New("aitest: unexpected ai.Complete call")

// Fake records the params of each ai.Complete call and returns queued
// responses in order.
type Fake struct {
	t     testing.TB
	mu    sync.Mutex
	calls []ai.Params
	queue []Response
}

// Install replaces ai.Complete with a Fake that returns responses in order,
// and restores the original when the test ends. Calls beyond the queued
// responses fail the test.
func Install(t testing.TB, responses ...Response) *Fake {
	t.Helper()
	f := &Fake{t: t, queue: slices.Clone(responses)}
	old := ai.Complete
	ai.Complete = f.complete
	t.Cleanup(func() { ai.Complete = old })
	return f
}

func (f *Fake) complete(_ context.Context, p ai.Params) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, p)
	if len(f.queue) == 0 {
		f.t.Errorf("aitest: unexpected ai.Complete call #%d: %+v", len(f.calls), p)
		return "", ErrUnexpectedCall
	}
	r := f.queue[0]
	f.queue = f.queue[1:]
	return r.Text, r.Err
}

// Calls returns a copy of the params of each call so far.
func (f *Fake) Calls() []ai.Params {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// AssertCalls checks that ai.Complete was called exactly n times.
func (f *Fake) AssertCalls(t testing.TB, n int) {
	t.Helper()
	if got := len(f.Calls()); got != n {
		t.Errorf("ai.Complete called %d times, want %d: %+v", got, n, f.Calls())
	}
}
