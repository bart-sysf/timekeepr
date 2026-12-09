package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/config"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/logging"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/server"
)

// TestAccessAcceptance is the M1 roadmap scenario: the operator provisions
// through the CLI while the server runs, members see only their organizations,
// and access ends on the next request.
func TestAccessAcceptance(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(nil)
	origin := "http://" + ts.Listener.Addr().String()
	cfg, err := config.Load([]string{"TIMEKEEPR_DATA_DIR=" + dir, "TIMEKEEPR_EXTERNAL_ORIGIN=" + origin})
	if err != nil {
		t.Fatal(err)
	}
	log, err := logging.New(io.Discard, "error", "text")
	if err != nil {
		t.Fatal(err)
	}
	srv := server.New(server.Deps{Version: "test", DB: db, Logger: log, API: api.Deps{
		Auth: auth.NewService(db, cfg.SessionMaxAge, cfg.SessionIdleTimeout), Orgs: &organization.Service{DB: db}, Catalog: &catalog.Service{DB: db}, Entries: &entries.Service{DB: db}, ExternalOrigin: cfg.ExternalOrigin,
	}})
	ts.Config.Handler = srv.Handler()
	ts.Start()
	t.Cleanup(func() { ts.Close(); _ = db.Close() })

	// The operator provisions through the CLI next to the running server.
	for _, args := range [][]string{
		{"org", "create", "--name", "Example Company", "--slug", "example", "--timezone", "Europe/Amsterdam"},
		{"org", "create", "--name", "Sample Studio", "--slug", "sample", "--timezone", "Europe/Amsterdam"},
	} {
		mustCLI(t, dir, "", args...)
	}
	for _, u := range []string{"alice", "bob", "carol"} {
		mustCLI(t, dir, pw, "user", "create", "--username", u, "--display-name", strings.ToUpper(u[:1])+u[1:]+" Example", "--password-stdin")
	}
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	mustCLI(t, dir, "", "org", "add-user", "sample", "alice")
	mustCLI(t, dir, "", "org", "add-user", "example", "bob")

	call := func(method, path, body, cookie string) (int, string, *http.Response) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+"/api/v1"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Origin", origin)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "timekeepr_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw), resp
	}
	login := func(user string) string {
		t.Helper()
		status, body, resp := call("POST", "/auth/login", `{"username":"`+user+`","password":"`+pw+`"}`, "")
		if status != 200 {
			t.Fatalf("login %s: %d %s", user, status, body)
		}
		for _, c := range resp.Cookies() {
			if c.Name == "timekeepr_session" {
				return c.Value
			}
		}
		t.Fatal("no cookie")
		return ""
	}
	orgs := func(token string) map[string]string { // slug -> id
		t.Helper()
		status, body, _ := call("GET", "/organizations", "", token)
		if status != 200 {
			t.Fatalf("organizations: %d %s", status, body)
		}
		var l struct{ Items []struct{ ID, Slug string } }
		if err := json.Unmarshal([]byte(body), &l); err != nil || l.Items == nil {
			t.Fatalf("%s %v", body, err)
		}
		out := map[string]string{}
		for _, o := range l.Items {
			out[o.Slug] = o.ID
		}
		return out
	}

	alice, bob, carol := login("alice"), login("bob"), login("carol")
	aliceOrgs, bobOrgs, carolOrgs := orgs(alice), orgs(bob), orgs(carol)
	if len(aliceOrgs) != 2 || len(bobOrgs) != 1 || bobOrgs["example"] == "" || len(carolOrgs) != 0 {
		t.Fatalf("alice %v bob %v carol %v", aliceOrgs, bobOrgs, carolOrgs)
	}
	if aliceOrgs["example"] != bobOrgs["example"] {
		t.Fatal("organization IDs differ between members")
	}

	// Cross-organization reads by ID fail.
	for _, suffix := range []string{"", "/members"} {
		if status, _, _ := call("GET", "/organizations/"+aliceOrgs["sample"]+suffix, "", bob); status != 404 {
			t.Errorf("bob reads sample%s: %d", suffix, status)
		}
		if status, _, _ := call("GET", "/organizations/"+aliceOrgs["example"]+suffix, "", carol); status != 404 {
			t.Errorf("carol reads example%s: %d", suffix, status)
		}
		if status, _, _ := call("GET", "/organizations/"+aliceOrgs["sample"]+suffix, "", alice); status != 200 {
			t.Errorf("alice reads sample%s: %d", suffix, status)
		}
	}

	// Removing a membership ends access to that organization on the next request.
	mustCLI(t, dir, "", "org", "remove-user", "sample", "alice")
	if status, _, _ := call("GET", "/organizations/"+aliceOrgs["sample"], "", alice); status != 404 {
		t.Errorf("alice after removal: %d", status)
	}
	if status, _, _ := call("GET", "/organizations/"+aliceOrgs["example"], "", alice); status != 200 {
		t.Errorf("alice's other organization: %d", status)
	}
	if got := orgs(alice); len(got) != 1 || got["example"] == "" {
		t.Errorf("alice's list after removal: %v", got)
	}

	// Disabling a user ends their session and blocks a new login.
	mustCLI(t, dir, "", "user", "disable", "bob")
	if status, _, _ := call("GET", "/me", "", bob); status != 401 {
		t.Errorf("bob after disable: %d", status)
	}
	if status, body, _ := call("POST", "/auth/login", `{"username":"bob","password":"`+pw+`"}`, ""); status != 401 || !strings.Contains(body, "invalid_credentials") {
		t.Errorf("disabled login: %d %s", status, body)
	}
	if status, _, _ := call("GET", "/me", "", alice); status != 200 {
		t.Errorf("alice is unaffected: %d", status)
	}
}
