package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core/agent"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCP_OffersTheToolsAndTellsTheAgentWhenKandooIsClosed(t *testing.T) {
	t.Parallel()
	here, there := mcp.NewInMemoryTransports()
	go serveMCP(t.Context(), agent.NewClient("/tmp/no-kandoo-here"), t.TempDir(), there)
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tools, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 14 {
		t.Errorf("want 14 tools, got %d", len(tools.Tools))
	}
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "check_mailbox", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	text, _ := res.Content[0].(*mcp.TextContent)
	if !res.IsError || text == nil || !strings.Contains(text.Text, "not running") {
		t.Errorf("want a tool error that says so, got %+v", text)
	}
}
