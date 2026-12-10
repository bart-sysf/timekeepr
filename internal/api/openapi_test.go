package api

import (
	"bufio"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// TestOpenAPIMatchesTheRouteTable proves that openapi/openapi.yaml documents
// exactly the routes the router serves. It scans the paths block line by line
// instead of parsing YAML.
func TestOpenAPIMatchesTheRouteTable(t *testing.T) {
	f, err := os.Open("../../openapi/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pathLine := regexp.MustCompile(`^  (/\S*):\s*$`)
	methodLine := regexp.MustCompile(`^    (get|post|put|patch|delete|head|options):\s*$`)
	var documented []string
	inPaths, path := false, ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, " ") && strings.TrimSpace(line) != "" {
			inPaths = line == "paths:"
			continue
		}
		if !inPaths {
			continue
		}
		if m := pathLine.FindStringSubmatch(line); m != nil {
			path = m[1]
		} else if m := methodLine.FindStringSubmatch(line); m != nil {
			documented = append(documented, strings.ToUpper(m[1])+" "+path)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	var served []string
	err = chi.Walk(Router(Deps{Version: "test"}).(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		served = append(served, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(documented)
	sort.Strings(served)
	if len(documented) == 0 {
		t.Fatal("no paths found in openapi.yaml")
	}
	if strings.Join(documented, "\n") != strings.Join(served, "\n") {
		t.Fatalf("openapi.yaml documents:\n%s\nrouter serves:\n%s", strings.Join(documented, "\n"), strings.Join(served, "\n"))
	}
}

// TestEveryRouteHasATokenRule fails for a route registered without a token
// rule, and pins every rule to the table of docs/security.md.
func TestEveryRouteHasATokenRule(t *testing.T) {
	const org = " /organizations/{orgId}"
	want := map[string]rule{
		"GET /meta": ruleAny, "GET /me": ruleAny, "GET /organizations": ruleAny, "GET" + org: ruleAny,
		"POST /auth/login": ruleSession, "POST /auth/logout": ruleSession,
		"GET /me/preferences": ruleSession, "PATCH /me/preferences": ruleSession,
		"GET" + org + "/api-tokens": ruleSession, "POST" + org + "/api-tokens": ruleSession, "POST" + org + "/api-tokens/{id}/revoke": ruleSession,
		"GET" + org + "/members": ruleReports, "PATCH" + org: ruleSession,
		"GET" + org + "/projects/{id}/work-type-rules": ruleAny, "PUT" + org + "/projects/{id}/work-type-rules/{workTypeId}": ruleSession,
		"GET" + org + "/entries": ruleEntriesRead, "GET" + org + "/exports/entries.csv": ruleEntriesRead, "GET" + org + "/week": ruleEntriesRead,
		"GET" + org + "/entries/{kind}/{id}/history": ruleEntriesRead,
		"POST" + org + "/registrations":              ruleEntriesWrite,
		"GET" + org + "/reports/summary":             ruleEntriesRead, "GET" + org + "/reports/outstanding": ruleEntriesRead,
		"GET" + org + "/reports/breakdown": ruleEntriesRead, "GET" + org + "/reports/trip-log": ruleEntriesRead,
		"GET" + org + "/exports/breakdown.csv": ruleEntriesRead, "GET" + org + "/exports/trip-log.csv": ruleEntriesRead,
		"GET" + org + "/annual-hours-targets":                    ruleEntriesRead,
		"PUT" + org + "/annual-hours-targets/{userId}/{year}":    ruleSession,
		"DELETE" + org + "/annual-hours-targets/{userId}/{year}": ruleSession,
		"GET" + org + "/billing":                                 ruleEntriesRead, "GET" + org + "/billing/selection": ruleSession,
		"POST" + org + "/billing/process": ruleSession, "POST" + org + "/billing/reopen": ruleSession,
	}
	for _, kind := range []string{"/customers", "/projects", "/work-types", "/routes"} {
		want["GET"+org+kind], want["GET"+org+kind+"/{id}"] = ruleAny, ruleAny
		want["POST"+org+kind], want["PATCH"+org+kind+"/{id}"] = ruleSession, ruleSession
		want["POST"+org+kind+"/{id}/archive"], want["POST"+org+kind+"/{id}/restore"] = ruleSession, ruleSession
	}
	for _, kind := range []string{"/time-entries", "/mileage-entries"} {
		want["POST"+org+kind], want["PATCH"+org+kind+"/{id}"] = ruleEntriesWrite, ruleEntriesWrite
		want["GET"+org+kind+"/{id}"] = ruleEntriesRead
		want["DELETE"+org+kind+"/{id}"], want["POST"+org+kind+"/{id}/restore"] = ruleSession, ruleSession
	}

	router, h := newRouter(Deps{Version: "test"})
	walked := map[string]bool{}
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		walked[method+" "+route] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for route := range walked {
		got, ok := h.rules[route]
		if !ok {
			t.Errorf("%s has no token rule; register it with h.route", route)
		} else if expected, listed := want[route]; !listed || got != expected {
			t.Errorf("%s: rule %d, want %d (listed=%t)", route, got, expected, listed)
		}
	}
	if len(walked) != len(want) || len(h.rules) != len(want) {
		t.Errorf("%d routes, %d rules, %d expected", len(walked), len(h.rules), len(want))
	}
}
