package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// running is a server on a data directory, as a browser sees it.
type running struct {
	t    *testing.T
	url  string
	stop func()
}

func start(t *testing.T, dir string) running {
	t.Helper()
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
	ts.Config.Handler = server.New(server.Deps{Version: "test", DB: db, Logger: log, API: api.Deps{
		Auth: auth.NewService(db, cfg.SessionMaxAge, cfg.SessionIdleTimeout), Orgs: &organization.Service{DB: db},
		Catalog: &catalog.Service{DB: db}, Entries: &entries.Service{DB: db}, Tokens: &tokens.Service{DB: db}, ExternalOrigin: cfg.ExternalOrigin,
	}}).Handler()
	ts.Start()
	stop := func() { ts.Close(); _ = db.Close() }
	t.Cleanup(stop)
	return running{t: t, url: ts.URL, stop: stop}
}

func (r running) get(path, cookie string) (int, string) {
	r.t.Helper()
	req, err := http.NewRequest("GET", r.url+"/api/v1"+path, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "timekeepr_session", Value: cookie})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func (r running) bearer(path, secret string) int {
	r.t.Helper()
	req, err := http.NewRequest("GET", r.url+"/api/v1"+path, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func (r running) login(user string) string {
	r.t.Helper()
	resp, err := http.Post(r.url+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"username":"`+user+`","password":"`+pw+`"}`))
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == "timekeepr_session" {
			return c.Value
		}
	}
	r.t.Fatalf("login %s: %d", user, resp.StatusCode)
	return ""
}

func TestRestoreEndsEverySession(t *testing.T) {
	dir := t.TempDir()
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice Example", "--password-stdin")
	mustCLI(t, dir, "", "org", "create", "--name", "Example", "--slug", "example", "--timezone", "UTC")
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	secret := withToken(t, dir, "example", "alice")
	file := filepath.Join(t.TempDir(), "b.sqlite")

	srv := start(t, dir)
	earlier := srv.login("alice")
	mustCLI(t, dir, "", "backup", "create", "--output", file) // next to the running server
	later := srv.login("alice")
	if status, _ := srv.get("/me", earlier); status != 200 {
		t.Fatalf("before restore: %d", status)
	}
	if status := srv.bearer("/me", secret); status != 200 {
		t.Fatalf("token before restore: %d", status)
	}
	srv.stop()

	mustCLI(t, dir, "", "backup", "restore", "--input", file, "--yes")

	srv = start(t, dir)
	for name, cookie := range map[string]string{"in the backup": earlier, "after the backup": later} {
		if status, _ := srv.get("/me", cookie); status != 401 {
			t.Errorf("session from %s: %d", name, status)
		}
	}
	if status := srv.bearer("/me", secret); status != 401 {
		t.Errorf("token after restore: %d", status)
	}
	if status, _ := srv.get("/me", srv.login("alice")); status != 200 {
		t.Errorf("fresh login: %d", status)
	}
}

func TestOrgDeleteNextToARunningServer(t *testing.T) {
	dir := t.TempDir()
	srv := start(t, dir)
	for _, slug := range []string{"example", "sample"} {
		mustCLI(t, dir, "", "org", "create", "--name", slug, "--slug", slug, "--timezone", "UTC")
	}
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice Example", "--password-stdin")
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	mustCLI(t, dir, "", "org", "add-user", "sample", "alice")
	alice := srv.login("alice")
	_, body := srv.get("/organizations", alice)
	var list struct{ Items []struct{ ID, Slug string } }
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list.Items) != 2 {
		t.Fatal(body, err)
	}
	ids := map[string]string{}
	for _, o := range list.Items {
		ids[o.Slug] = o.ID
	}
	paths := []string{"", "/members", "/customers", "/entries"}
	for _, suffix := range paths {
		if status, body := srv.get("/organizations/"+ids["example"]+suffix, alice); status != 200 {
			t.Fatalf("before delete %s: %d %s", suffix, status, body)
		}
	}

	mustCLI(t, dir, "", "org", "archive", "example")
	file := filepath.Join(t.TempDir(), "b.sqlite")
	mustCLI(t, dir, "", "org", "delete", "example", "--backup", file, "--confirm", "example")

	for _, suffix := range paths {
		if status, _ := srv.get("/organizations/"+ids["example"]+suffix, alice); status != 404 {
			t.Errorf("after delete %s: %d", suffix, status)
		}
	}
	if status, _ := srv.get("/organizations/"+ids["sample"], alice); status != 200 {
		t.Errorf("other organization: %d", status)
	}
}
