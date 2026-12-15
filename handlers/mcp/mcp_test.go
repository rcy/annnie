package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	internalmcp "goirc/internal/mcp"
	"goirc/internal/responder/respondertest"

	gmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// useClient sets the package-level client for the duration of the test.
func useClient(t *testing.T, c *internalmcp.Client) {
	t.Helper()
	old := client
	client = c
	t.Cleanup(func() { client = old })
}

type echoIn struct {
	Text string `json:"text"`
}

// newTestServer starts an in-process MCP server over SSE and returns a real
// internal/mcp client connected to it under the name "test".
func newTestServer(t *testing.T) *internalmcp.Client {
	t.Helper()

	s := gmcp.NewServer(&gmcp.Implementation{Name: "test", Version: "0.0.1"}, nil)

	// Registered deliberately out of order; listing must sort.
	gmcp.AddTool(s, &gmcp.Tool{Name: "nodesc"},
		func(ctx context.Context, req *gmcp.CallToolRequest, in struct{}) (*gmcp.CallToolResult, any, error) {
			return &gmcp.CallToolResult{Content: []gmcp.Content{&gmcp.TextContent{Text: "ok"}}}, nil, nil
		})
	gmcp.AddTool(s, &gmcp.Tool{Name: "echo", Description: "echoes text"},
		func(ctx context.Context, req *gmcp.CallToolRequest, in echoIn) (*gmcp.CallToolResult, any, error) {
			return &gmcp.CallToolResult{Content: []gmcp.Content{&gmcp.TextContent{Text: in.Text}}}, nil, nil
		})
	gmcp.AddTool(s, &gmcp.Tool{Name: "fail", Description: "always fails"},
		func(ctx context.Context, req *gmcp.CallToolRequest, in struct{}) (*gmcp.CallToolResult, any, error) {
			return &gmcp.CallToolResult{
				IsError: true,
				Content: []gmcp.Content{&gmcp.TextContent{Text: "boom"}},
			}, nil, nil
		})

	ts := httptest.NewServer(gmcp.NewSSEHandler(func(*http.Request) *gmcp.Server { return s }, nil))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		ts.CloseClientConnections()
		ts.Close()
	})

	c, err := internalmcp.NewClient(ctx, "test="+ts.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

func emptyClient(t *testing.T) *internalmcp.Client {
	t.Helper()
	c, err := internalmcp.NewClient(context.Background())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

// ctxResponder overrides Context so the handler can find the client there.
type ctxResponder struct {
	*respondertest.Responder
	ctx context.Context
}

func (r ctxResponder) Context() context.Context { return r.ctx }

func TestHandleNoClient(t *testing.T) {
	useClient(t, nil)
	r := respondertest.Run(t, Handle, "nick", "#chan", "!mcp", `^!mcp`)
	r.AssertTexts(t, "no MCP endpoints configured")
}

func TestHandleNoTools(t *testing.T) {
	useClient(t, emptyClient(t))
	r := respondertest.Run(t, Handle, "nick", "#chan", "!mcp", `^!mcp`)
	r.AssertTexts(t, "no MCP tools available")
}

func TestHandleListTools(t *testing.T) {
	useClient(t, newTestServer(t))
	r := respondertest.Run(t, Handle, "nick", "#chan", "!mcp", `^!mcp`)
	r.AssertTexts(t, "MCP tools: test:echo: echoes text | test:fail: always fails | test:nodesc: no description")
}

func TestHandleUnknownTool(t *testing.T) {
	useClient(t, newTestServer(t))
	r := respondertest.Run(t, Handle, "nick", "#chan", "!mcp test:nope", `^!mcp`)
	r.AssertTexts(t, "unknown MCP tool: test:nope")
}

func TestHandleJSONArgs(t *testing.T) {
	useClient(t, newTestServer(t))
	r := respondertest.Run(t, Handle, "nick", "#chan", `!mcp test:echo {"text":"hi there"}`, `^!mcp`)
	r.AssertTexts(t, "test:echo: hi there")
}

func TestHandleKeyValArgs(t *testing.T) {
	useClient(t, newTestServer(t))
	r := respondertest.Run(t, Handle, "nick", "#chan", "!mcp test:echo text=hello junk", `^!mcp`)
	r.AssertTexts(t, "test:echo: hello")
}

func TestHandleNoArgs(t *testing.T) {
	useClient(t, newTestServer(t))
	r := respondertest.Run(t, Handle, "nick", "#chan", "!mcp test:nodesc", `^!mcp`)
	r.AssertTexts(t, "test:nodesc: ok")
}

func TestHandleToolError(t *testing.T) {
	useClient(t, newTestServer(t))
	r := respondertest.New(t, "nick", "#chan", "!mcp test:fail", `^!mcp`)
	err := Handle(r)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Handle error = %v, want containing %q", err, "boom")
	}
	r.AssertNothingSent(t)
}

func TestHandleClientFromContext(t *testing.T) {
	useClient(t, nil)
	base := respondertest.New(t, "nick", "#chan", "!mcp test:echo text=ctx", `^!mcp`)
	r := ctxResponder{Responder: base, ctx: WithContext(base.Context(), newTestServer(t))}
	if err := Handle(r); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	base.AssertTexts(t, "test:echo: ctx")
}

func TestHandleGlobalOverridesContext(t *testing.T) {
	useClient(t, emptyClient(t))
	base := respondertest.New(t, "nick", "#chan", "!mcp", `^!mcp`)
	r := ctxResponder{Responder: base, ctx: WithContext(base.Context(), newTestServer(t))}
	if err := Handle(r); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	base.AssertTexts(t, "no MCP tools available")
}
