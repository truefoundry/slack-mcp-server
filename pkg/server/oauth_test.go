package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOAuthMetadata(t *testing.T) {
	mux := http.NewServeMux()
	RegisterOAuthRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "http://slack-mcp.example/.well-known/oauth-authorization-server", nil)
	req.Host = "slack-mcp.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["authorization_endpoint"] != "https://slack-mcp.example/oauth/authorize" {
		t.Fatalf("unexpected authorization_endpoint: %v", body["authorization_endpoint"])
	}
	if body["token_endpoint"] != "https://slack-mcp.example/oauth/token" {
		t.Fatalf("unexpected token_endpoint: %v", body["token_endpoint"])
	}
}

func TestOAuthAuthorizeRedirect(t *testing.T) {
	mux := http.NewServeMux()
	RegisterOAuthRoutes(mux)
	req := httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=abc&redirect_uri=https%3A%2F%2Fgateway.example%2Fcallback&state=xyz", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if loc == "" || !containsAll(loc, "https://slack.com/oauth/v2/authorize", "client_id=abc", "state=xyz", "user_scope=") {
		t.Fatalf("unexpected redirect: %s", loc)
	}
	if contains(loc, "scope=search") || contains(loc, "search%3Aread") && !contains(loc, "user_scope=") {
		t.Fatalf("bot scope leaked user-only permission: %s", loc)
	}
}

func TestOAuthAuthorizeIgnoresGatewayUserScopesAsBotScopes(t *testing.T) {
	mux := http.NewServeMux()
	RegisterOAuthRoutes(mux)
	req := httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=abc&scope=search%3Aread+channels%3Awrite", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	loc := rec.Header().Get("Location")
	if contains(loc, "scope=search") {
		t.Fatalf("gateway user scopes were copied into Slack bot scope: %s", loc)
	}
	if !contains(loc, "channels%3Ahistory") {
		t.Fatalf("expected default bot scopes, got %s", loc)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !contains(s, p) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
