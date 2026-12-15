[![ko-fi](https://ko-fi.com/img/githubbutton_sm.svg)](https://ko-fi.com/Y8Y210JBZ2)

## Testing

Run `make test`. It loads `.env.test` (in-memory SQLite, bogus API keys) and
needs no network access.

To add a new command handler:

1. Register it with `b.Handle` in `registerHandlers` (`handlers.go`).
2. Add a case to the table in `TestHandlerRouting` (`main_test.go`) where the
   new handler is the first match. The test fails for any registered handler
   that is never the first match for some case.
3. Write a handler test with the fake responder harness in
   `internal/responder/respondertest`:

   ```go
   r := respondertest.Run(t, Handle, "alice", "#chan", "!foo bar", `^!foo (.+)$`)
   r.AssertTexts(t, "expected reply")
   // or: r.AssertNothingSent(t)
   ```

For handlers that call external services, point the package's base-URL or
function seam at an `httptest.Server`, or use `internal/ai/aitest` to fake AI
calls. See `handlers/xkcd/xkcd_test.go` or `handlers/mlb/mlb_test.go` for
examples.
