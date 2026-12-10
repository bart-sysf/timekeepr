package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/auth"
)

// tokenEnv is an organization "example" with alice and bob, and "sample" with
// both of them too. Bob has one time and one mileage entry, alice has one of
// each, and alice holds a token of each preset.
type tokenEnv struct {
	*entryEnv
	aliceID, bobID                  string
	agent, reports                  string
	mine, theirs, myTrip, theirTrip string
}

func newTokenEnv(t *testing.T) *tokenEnv {
	t.Helper()
	e := &tokenEnv{entryEnv: newEntryEnv(t)}
	e.add("example", "bob")
	e.add("sample", "alice")
	e.aliceID = decode(t, e.get("/me", e.alice))["id"].(string)
	e.bobID = decode(t, e.get("/me", e.bob))["id"].(string)
	forBob := func(body string) string { return `{"user_id":"` + e.bobID + `",` + body[1:] }
	e.mine = e.create("/time-entries", e.timeBody)["id"].(string)
	e.theirs = e.create("/time-entries", forBob(e.timeBody))["id"].(string)
	e.myTrip = e.create("/mileage-entries", e.mileageBody)["id"].(string)
	e.theirTrip = e.create("/mileage-entries", forBob(e.mileageBody))["id"].(string)
	e.agent = e.token("agent")["secret"].(string)
	e.reports = e.token("agent-reports")["secret"].(string)
	return e
}

func (e *tokenEnv) token(preset string) map[string]any {
	e.t.Helper()
	return e.create("/api-tokens", `{"label":"`+preset+`","preset":"`+preset+`","expires_in_days":90}`)
}

// bearer sends a request as an external client would: no cookie, no Origin.
func (e *env) bearer(method, path, body, secret string, header ...string) *httptest.ResponseRecorder {
	h := map[string]string{"Authorization": "Bearer " + secret, "Origin": "", "Sec-Fetch-Site": ""}
	for i := 0; i+1 < len(header); i += 2 {
		h[header[i]] = header[i+1]
	}
	return e.do(req{method: method, path: path, body: body, header: h})
}

const msgForbiddenToken = "This token's preset does not allow this request."

func TestTokenWorkedExamples(t *testing.T) {
	e := newTokenEnv(t)
	forBob := `{"user_id":"` + e.bobID + `",` + e.timeBody[1:]
	sample := "/organizations/" + e.orgB
	cases := []struct {
		name, method, path, body, key string
		agent, reports                int
		code                          string // of the agent token when it is refused
	}{
		{"list", "GET", "/entries", "", "", 200, 200, ""},
		{"another user's list", "GET", "/entries?user_id=" + e.bobID, "", "", 403, 200, "forbidden"},
		{"export", "GET", "/exports/entries.csv", "", "", 200, 200, ""},
		{"another user's export", "GET", "/exports/entries.csv?user_id=" + e.bobID, "", "", 403, 200, "forbidden"},
		{"week", "GET", "/week", "", "", 200, 200, ""},
		{"another user's week", "GET", "/week?user_id=" + e.bobID, "", "", 403, 200, "forbidden"},
		{"own entry", "GET", "/time-entries/" + e.mine, "", "", 200, 200, ""},
		{"another's entry", "GET", "/time-entries/" + e.theirs, "", "", 404, 200, "not_found"},
		{"own mileage", "GET", "/mileage-entries/" + e.myTrip, "", "", 200, 200, ""},
		{"another's mileage", "GET", "/mileage-entries/" + e.theirTrip, "", "", 404, 200, "not_found"},
		{"own history", "GET", "/entries/time/" + e.mine + "/history", "", "", 200, 200, ""},
		{"another's history", "GET", "/entries/mileage/" + e.theirTrip + "/history", "", "", 404, 200, "not_found"},
		{"members", "GET", "/members", "", "", 403, 200, "forbidden"},
		{"create for another", "POST", "/time-entries", forBob, "k1", 403, 403, "forbidden"},
		{"create without a key", "POST", "/time-entries", e.timeBody, "", 400, 400, "idempotency_key_required"},
		{"delete own", "DELETE", "/time-entries/" + e.mine + "?version=1", "", "", 403, 403, "forbidden"},
		{"restore own", "POST", "/mileage-entries/" + e.myTrip + "/restore", `{"version":1}`, "", 403, 403, "forbidden"},
		{"catalog write", "POST", "/customers", `{"name":"Another"}`, "", 403, 403, "forbidden"},
		{"organization patch", "PATCH", "", `{"version":1,"timezone":"UTC"}`, "", 403, 403, "forbidden"},
		{"rule put", "PUT", "/projects/" + e.project + "/work-type-rules/" + e.workType, `{"version":1,"billable":false}`, "", 403, 403, "forbidden"},
		{"token list", "GET", "/api-tokens", "", "", 403, 403, "forbidden"},
		{"token create", "POST", "/api-tokens", `{"label":"x","preset":"agent","expires_in_days":30}`, "", 403, 403, "forbidden"},
		{"token revoke", "POST", "/api-tokens/0193b6a2-7c1e-7d3a-9f00-2b6d8e4a1c55/revoke", "", "", 403, 403, "forbidden"},
		{"catalog read", "GET", "/projects/" + e.project, "", "", 200, 200, ""},
		{"rules read", "GET", "/projects/" + e.project + "/work-type-rules", "", "", 200, 200, ""},
		{"organization", "GET", "", "", "", 200, 200, ""},
		{"patch another's entry", "PATCH", "/time-entries/" + e.theirs, `{"version":99,"description":"x"}`, "", 404, 403, "not_found"},
		{"patch another's mileage", "PATCH", "/mileage-entries/" + e.theirTrip, `{"version":1,"purpose":"x"}`, "", 404, 403, "not_found"},
		{"give an entry away", "PATCH", "/time-entries/" + e.mine, `{"version":1,"user_id":"` + e.bobID + `"}`, "", 403, 403, "forbidden"},
	}
	for _, tc := range cases {
		for secret, want := range map[string]int{e.agent: tc.agent, e.reports: tc.reports} {
			header := []string{}
			if tc.key != "" {
				header = []string{"Idempotency-Key", tc.key}
			}
			rec := e.bearer(tc.method, e.base+tc.path, tc.body, secret, header...)
			if rec.Code != want {
				t.Errorf("%s (agent=%t): %d %s, want %d", tc.name, secret == e.agent, rec.Code, rec.Body, want)
				continue
			}
			if secret == e.agent && tc.code != "" && errCode(t, rec) != tc.code {
				t.Errorf("%s: %s, want %s", tc.name, rec.Body, tc.code)
			}
			if rec.Code == 403 && !strings.Contains(rec.Body.String(), msgForbiddenToken) {
				t.Errorf("%s: %s", tc.name, rec.Body)
			}
		}
	}
	for _, secret := range []string{e.agent, e.reports} {
		for _, path := range []string{"/me/preferences", "/organizations/" + e.orgA + "/api-tokens"} {
			expectStatus(t, e.bearer("GET", path, "", secret), 403, "forbidden")
		}
		expectStatus(t, e.bearer("PATCH", "/me/preferences", `{"theme":"dark"}`, secret), 403, "forbidden")
		expectStatus(t, e.bearer("POST", "/auth/login", `{"username":"alice","password":"`+password+`"}`, secret), 403, "forbidden")
		expectStatus(t, e.bearer("POST", "/auth/logout", "", secret), 403, "forbidden")
		expectStatus(t, e.bearer("GET", sample, "", secret), 404, "not_found")
	}

	// The list and its totals cover only the owner's entries.
	rec := e.bearer("GET", e.base+"/entries", "", e.agent)
	if strings.Contains(rec.Body.String(), e.theirs) || !strings.Contains(rec.Body.String(), `"count":2,"time_minutes":60`) {
		t.Error(rec.Body)
	}
	if rec := e.bearer("GET", e.base+"/entries", "", e.reports); !strings.Contains(rec.Body.String(), `"count":4,"time_minutes":120`) {
		t.Error(rec.Body)
	}
	rec = e.bearer("POST", e.base+"/time-entries", e.timeBody, e.agent, "Idempotency-Key", "k2")
	if m := decode(t, rec); rec.Code != 201 || m["source"] != "api" || m["user"].(map[string]any)["id"] != e.aliceID {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// A processed entry of another user is never revealed; one's own is.
	e.must(e.exec("UPDATE time_entries SET processed_at = '2027-01-20T00:00:00.000Z', processed_by = created_by"))
	expectStatus(t, e.bearer("PATCH", e.base+"/time-entries/"+e.theirs, `{"version":1,"description":"x"}`, e.agent), 404, "not_found")
	expectStatus(t, e.bearer("PATCH", e.base+"/time-entries/"+e.mine, `{"version":1,"description":"x"}`, e.agent), 409, "entry_processed")
}

func TestTokenHeaderForms(t *testing.T) {
	e := newTokenEnv(t)
	for name, value := range map[string]string{
		"scheme": "Token " + e.agent, "no scheme": e.agent, "two spaces": "Bearer  " + e.agent, "extra": "Bearer " + e.agent + " x",
		"unknown": "Bearer tkr_" + strings.Repeat("A", 43), "bare": "Bearer",
	} {
		rec := e.do(req{method: "GET", path: "/me", header: map[string]string{"Authorization": value}})
		if rec.Code != 401 || errCode(t, rec) != "unauthenticated" || !strings.Contains(rec.Body.String(), "Authentication required.") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	rec := e.do(req{method: "GET", path: "/me", header: map[string]string{"Authorization": "bEARER " + e.agent}})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"username":"alice"`) {
		t.Error(rec.Body)
	}
	twice := httptest.NewRequest("GET", "/me", nil)
	twice.Header.Add("Authorization", "Bearer "+e.agent)
	twice.Header.Add("Authorization", "Bearer "+e.agent)
	got := httptest.NewRecorder()
	e.router.ServeHTTP(got, twice)
	expectStatus(t, got, 401, "unauthenticated")

	// A cookie beside the header is refused, whatever its value.
	for _, cookie := range []string{"timekeepr_session=" + e.alice, "timekeepr_session=", "other=1; timekeepr_session=\"nope"} {
		rec := e.bearer("GET", "/me", "", e.agent, "Cookie", cookie)
		expectStatus(t, rec, 400, "invalid_request")
		if !strings.Contains(rec.Body.String(), "Send either a session cookie or a bearer token, not both.") {
			t.Error(rec.Body)
		}
	}
	expectStatus(t, e.bearer("GET", "/me", "", e.agent, "Cookie", "other=1"), 200, "")
	// Public routes: meta ignores the header; login and logout refuse it before the cookie.
	expectStatus(t, e.bearer("GET", "/meta", "", "garbage"), 200, "")
	for _, path := range []string{"/auth/login", "/auth/logout"} {
		rec := e.do(req{method: "POST", path: path, cookie: e.alice, header: map[string]string{"Authorization": "Bearer garbage"}})
		expectStatus(t, rec, 403, "forbidden")
		if len(rec.Result().Cookies()) != 0 {
			t.Error("cookie handled", path)
		}
	}
	expectStatus(t, e.get("/me", e.alice), 200, "")
	expectStatus(t, e.bearer("GET", "/nothing", "", e.agent), 404, "not_found")
	expectStatus(t, e.bearer("DELETE", "/me", "", e.agent), 405, "method_not_allowed")
}

func TestTokenOrgScoping(t *testing.T) {
	e := newTokenEnv(t)
	for _, secret := range []string{e.agent, e.reports} {
		rec := e.bearer("GET", "/organizations", "", secret)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), e.orgA) || strings.Contains(rec.Body.String(), e.orgB) {
			t.Error(rec.Body)
		}
		for _, r := range [][2]string{{"GET", ""}, {"GET", "/entries"}, {"GET", "/customers"}, {"POST", "/customers"}, {"GET", "/api-tokens"}} {
			expectStatus(t, e.bearer(r[0], "/organizations/"+e.orgB+r[1], "", secret), 404, "not_found")
		}
		expectStatus(t, e.bearer("GET", "/me", "", secret), 200, "")
	}
	// The session still sees both.
	if rec := e.get("/organizations", e.alice); !strings.Contains(rec.Body.String(), e.orgB) {
		t.Error(rec.Body)
	}
}

func TestTokenSourceAndAuditTokenID(t *testing.T) {
	e := newTokenEnv(t)
	made := e.token("agent")
	id, secret := made["token"].(map[string]any)["id"].(string), made["secret"].(string)
	rec := e.bearer("POST", e.base+"/registrations", `{"time":`+e.timeBody+`,"mileage":`+e.mileageBody+`}`, secret, "Idempotency-Key", "r1")
	if rec.Code != 201 {
		t.Fatal(rec.Body)
	}
	entry := decode(t, rec)["time_entry"].(map[string]any)["id"].(string)
	expectStatus(t, e.bearer("PATCH", e.base+"/time-entries/"+entry, `{"version":1,"description":"Corrected"}`, secret), 200, "")
	count := func(query string, args ...any) int {
		var n int
		e.must(e.db.SQL().QueryRow(query, args...).Scan(&n))
		return n
	}
	if n := count("SELECT count(*) FROM audit_events WHERE token_id = ? AND source = 'api' AND organization_id = ?", id, e.orgA); n != 3 {
		t.Error("token events", n)
	}
	if n := count("SELECT count(*) FROM time_entries WHERE id = ? AND created_source = 'api' AND updated_source = 'api'", entry); n != 1 {
		t.Error("entry source")
	}
	if n := count("SELECT count(*) FROM audit_events WHERE resource_id = ? AND source = 'ui' AND token_id IS NULL", e.mine); n != 1 {
		t.Error("session event", n)
	}
	if n := count("SELECT count(*) FROM audit_events WHERE action = 'api_token.created' AND organization_id = ?", e.orgA); n != 3 {
		t.Error("created events", n)
	}
}

func TestTokenIdempotencyRequired(t *testing.T) {
	e := newTokenEnv(t)
	registration := `{"time":` + e.timeBody + `,"mileage":` + e.mileageBody + `}`
	for path, body := range map[string]string{"/time-entries": e.timeBody, "/mileage-entries": e.mileageBody, "/registrations": registration} {
		rec := e.bearer("POST", e.base+path, body, e.agent)
		expectStatus(t, rec, 400, "idempotency_key_required")
		if !strings.Contains(rec.Body.String(), "Idempotency-Key is required for token requests.") {
			t.Error(rec.Body)
		}
		// A body that does not decode is reported first; sessions need no key.
		expectStatus(t, e.bearer("POST", e.base+path, `{"nope":1}`, e.agent), 400, "invalid_request")
		expectStatus(t, e.send("POST", e.base+path, body, e.alice), 201, "")

		first := e.bearer("POST", e.base+path, body, e.agent, "Idempotency-Key", "same"+path)
		again := e.bearer("POST", e.base+path, body, e.agent, "Idempotency-Key", "same"+path)
		if first.Code != 201 || again.Code != 201 || again.Header().Get("Idempotency-Replayed") != "true" || first.Body.String() != again.Body.String() {
			t.Errorf("%s: %d %d %s", path, first.Code, again.Code, again.Body)
		}
		// Keys belong to the token, not to its owner.
		other := e.bearer("POST", e.base+path, body, e.reports, "Idempotency-Key", "same"+path)
		session := e.keyed(e.base+path, body, "same"+path, e.alice)
		for _, rec := range []*httptest.ResponseRecorder{other, session} {
			if rec.Code != 201 || rec.Header().Get("Idempotency-Replayed") != "" {
				t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
			}
		}
		expectStatus(t, e.bearer("POST", e.base+path, strings.Replace(body, "2027-01-15", "2027-01-16", 1), e.agent, "Idempotency-Key", "same"+path), 409, "idempotency_key_reused")
	}
}

func TestTokenReplayAfterAuthorization(t *testing.T) {
	e := newTokenEnv(t)
	send := func() *httptest.ResponseRecorder {
		return e.bearer("POST", e.base+"/time-entries", e.timeBody, e.agent, "Idempotency-Key", "k")
	}
	expectStatus(t, send(), 201, "")
	forBob := `{"user_id":"` + e.bobID + `",` + e.timeBody[1:]
	expectStatus(t, e.bearer("POST", e.base+"/time-entries", forBob, e.agent, "Idempotency-Key", "k"), 403, "forbidden")
	_, err := e.admin.RemoveMember(context.Background(), "example", "alice")
	e.must(err)
	rec := send()
	expectStatus(t, rec, 401, "unauthenticated")
	if rec.Header().Get("Idempotency-Replayed") != "" {
		t.Error("replayed")
	}
}

func TestTokenRoutes(t *testing.T) {
	e := newTokenEnv(t)
	path := e.base + "/api-tokens"
	rec := e.send("POST", path, `{"label":" CI ","preset":"agent","expires_in_days":30}`, e.alice)
	made := decode(t, rec)
	if rec.Code != 201 || rec.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(made["secret"].(string), "tkr_") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	token := made["token"].(map[string]any)
	if token["label"] != "CI" || token["expires_at"] != "2026-03-31T12:00:00.000Z" || token["last_used_at"] != nil || token["expired"] != false {
		t.Fatalf("%v", token)
	}
	for body, want := range map[string]string{
		`{"preset":"agent","expires_in_days":30}`:                   `{"field":"label","code":"required"}`,
		`{"label":"a\u0007","preset":"agent","expires_in_days":30}`: `{"field":"label","code":"invalid"}`,
		`{"label":"a","expires_in_days":30}`:                        `{"field":"preset","code":"invalid"}`,
		`{"label":"a","preset":"agent"}`:                            `{"field":"expires_in_days","code":"required"}`,
		`{"label":"a","preset":"agent","expires_in_days":0}`:        `{"field":"expires_in_days","code":"invalid"}`,
		`{"label":"a","preset":"agent","expires_in_days":7}`:        `{"field":"expires_in_days","code":"invalid"}`,
	} {
		rec := e.send("POST", path, body, e.alice)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), `"fields":[`+want+`]`) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	for _, body := range []string{`{"label":1}`, `{"label":"a","preset":"agent","expires_in_days":"30"}`, `{"label":"a","scope":"all"}`, ""} {
		expectStatus(t, e.send("POST", path, body, e.alice), 400, "invalid_request")
	}
	expectStatus(t, e.do(req{method: "POST", path: path, body: `{}`, cookie: e.alice, header: map[string]string{"Origin": "https://other.example.org"}}), 403, "cross_origin")
	expectStatus(t, e.get(path, ""), 401, "unauthenticated")

	var list struct {
		Items []struct{ ID, Label string }
	}
	rec = e.get(path, e.alice)
	e.must(json.Unmarshal(rec.Body.Bytes(), &list))
	if len(list.Items) != 3 || strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), made["secret"].(string)) {
		t.Fatal(rec.Body)
	}
	if rec := e.get(path, e.bob); strings.TrimSpace(rec.Body.String()) != `{"items":[]}` {
		t.Error("another member's tokens", rec.Body)
	}
	revoke := path + "/" + token["id"].(string) + "/revoke"
	expectStatus(t, e.send("POST", revoke, "", e.bob), 404, "not_found")
	expectStatus(t, e.send("POST", path+"/nope/revoke", "", e.alice), 404, "not_found")

	// An archived organization refuses new tokens and writes, but still lets
	// the owner read and revoke.
	_, err := e.admin.SetArchived(context.Background(), "example", true)
	e.must(err)
	expectStatus(t, e.send("POST", path, `{"label":"a","preset":"agent","expires_in_days":30}`, e.alice), 409, "organization_archived")
	expectStatus(t, e.bearer("GET", e.base+"/entries", "", e.agent), 200, "")
	expectStatus(t, e.bearer("POST", e.base+"/time-entries", e.timeBody, e.agent, "Idempotency-Key", "k"), 409, "organization_archived")
	rec = e.send("POST", revoke, "", e.alice)
	if rec.Code != 200 || decode(t, rec)["id"] != token["id"] {
		t.Fatal(rec.Body)
	}
	expectStatus(t, e.send("POST", revoke, "", e.alice), 404, "not_found")
	expectStatus(t, e.bearer("GET", "/me", "", made["secret"].(string)), 401, "unauthenticated")

	e.now = e.now.Add(90 * 24 * time.Hour)
	expectStatus(t, e.bearer("GET", "/me", "", e.agent), 401, "unauthenticated")
}

func TestRouteRuleRefusesTokens(t *testing.T) {
	_, h := newRouter(Deps{Version: "test"})
	r := chi.NewRouter()
	served := 0
	h.route(r, "GET", "/session-only", ruleSession, func(http.ResponseWriter, *http.Request) { served++ })
	h.route(r, "GET", "/unknown-rule", rule(99), func(http.ResponseWriter, *http.Request) { served++ })
	for _, path := range []string{"/session-only", "/unknown-rule"} {
		for _, preset := range []string{"agent", "agent-reports"} {
			hr := httptest.NewRequest("GET", path, nil)
			hr = hr.WithContext(withPrincipal(hr.Context(), auth.Principal{UserID: "u", TokenID: "t", Preset: preset}))
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, hr)
			expectStatus(t, rec, 403, "forbidden")
		}
	}
	if served != 0 {
		t.Fatal("handler ran", served)
	}
}

func TestTokenRevocationHooks(t *testing.T) {
	e := newTokenEnv(t)
	ctx := context.Background()
	sample := "/organizations/" + e.orgB
	elsewhere := decode(t, e.send("POST", sample+"/api-tokens", `{"label":"s","preset":"agent","expires_in_days":30}`, e.alice))["secret"].(string)
	status := func(secret string, want int) {
		t.Helper()
		if rec := e.bearer("GET", "/me", "", secret); rec.Code != want {
			t.Errorf("%d %s, want %d", rec.Code, rec.Body, want)
		}
	}
	// Removing a membership revokes that organization's tokens only, for good.
	res, err := e.admin.RemoveMember(ctx, "example", "alice")
	e.must(err)
	if !res.Changed || res.TokensRevoked != 2 {
		t.Errorf("%+v", res)
	}
	status(e.agent, 401)
	status(e.reports, 401)
	status(elsewhere, 200)
	e.add("example", "alice")
	status(e.agent, 401)

	res, err = e.admin.SetPassword(ctx, "alice", "another-password-example")
	e.must(err)
	if res.TokensRevoked != 1 {
		t.Errorf("%+v", res)
	}
	status(elsewhere, 401)

	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"another-password-example"}`})
	cookie := rec.Result().Cookies()[0].Value
	fresh := decode(t, e.send("POST", sample+"/api-tokens", `{"label":"s","preset":"agent","expires_in_days":30}`, cookie))["secret"].(string)
	status(fresh, 200)
	res, err = e.admin.SetDisabled(ctx, "alice", true)
	e.must(err)
	if res.TokensRevoked != 1 {
		t.Errorf("%+v", res)
	}
	status(fresh, 401)
	_, err = e.admin.SetDisabled(ctx, "alice", false)
	e.must(err)
	status(fresh, 401)
}
