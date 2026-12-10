package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/admin"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/mcpserver"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

type withToken string

func (s withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(s))
	return http.DefaultTransport.RoundTrip(r)
}

// A tool call passes the server's whole middleware stack.
func TestMCPToolCallThroughTheServer(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	adm, orgs, toks := admin.New(db), &organization.Service{DB: db}, &tokens.Service{DB: db}
	if _, err = adm.CreateUser(ctx, "alice", "Alice Example", "correct-horse-example-1"); err != nil {
		t.Fatal(err)
	}
	if err = adm.CreateOrg(ctx, "Example Studio", "example", "UTC"); err != nil {
		t.Fatal(err)
	}
	if _, err = adm.AddMember(ctx, "example", "alice"); err != nil {
		t.Fatal(err)
	}
	var userID, orgID string
	if err = db.SQL().QueryRow("SELECT user_id, organization_id FROM organization_memberships").Scan(&userID, &orgID); err != nil {
		t.Fatal(err)
	}
	token, err := toks.Create(ctx, orgID, userID, "Agent", tokens.PresetAgent, 30)
	if err != nil {
		t.Fatal(err)
	}

	base, _ := newTestServer(t, &fakeDB{})
	deps := base.deps
	deps.MCP = mcpserver.Deps{Tokens: toks, Orgs: orgs, Entries: &entries.Service{DB: db}}
	srv := httptest.NewServer(New(deps).Handler())
	t.Cleanup(srv.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp",
		HTTPClient: &http.Client{Transport: withToken(token.Secret)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	if got := session.InitializeResult().ServerInfo.Version; got != "9.9.9" {
		t.Error("version", got)
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_organizations"})
	if err != nil || res.IsError {
		t.Fatal(err, res)
	}
}
