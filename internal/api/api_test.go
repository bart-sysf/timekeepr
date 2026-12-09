package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func do(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Router(Deps{Version: "1.2.3"}).ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestMeta(t *testing.T) {
	rec := do(t, "GET", "/meta")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"api_version":"v1","version":"1.2.3"}` {
		t.Fatalf("body %s", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q", ct)
	}
}

func TestErrorEnvelopes(t *testing.T) {
	tests := []struct {
		method, target string
		status         int
		code, message  string
	}{
		{"POST", "/meta", 405, "method_not_allowed", "Method not allowed."},
		{"GET", "/nothing", 404, "not_found", "Not found."},
	}
	for _, tt := range tests {
		rec := do(t, tt.method, tt.target)
		want := `{"error":{"code":"` + tt.code + `","message":"` + tt.message + `"}}`
		if rec.Code != tt.status || strings.TrimSpace(rec.Body.String()) != want {
			t.Errorf("%s %s: %d %s, want %d %s", tt.method, tt.target, rec.Code, rec.Body, tt.status, want)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("content type %q", ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("cache control %q", cc)
		}
	}
}

func TestWriteErrorFields(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusBadRequest, "invalid", "Invalid.", []FieldError{{Field: "name", Code: "required"}})
	var got struct {
		Error struct {
			Code   string       `json:"code"`
			Fields []FieldError `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 400 || got.Error.Code != "invalid" || len(got.Error.Fields) != 1 || got.Error.Fields[0].Field != "name" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
