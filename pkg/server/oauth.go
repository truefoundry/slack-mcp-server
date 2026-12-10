package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

const (
	slackAuthorizeURL = "https://slack.com/oauth/v2/authorize"
	slackTokenURL     = "https://slack.com/api/oauth.v2.access"
)

var defaultUserScopes = []string{
	"channels:history",
	"channels:read",
	"groups:history",
	"groups:read",
	"im:history",
	"im:read",
	"mpim:history",
	"mpim:read",
	"users:read",
	"users:read.email",
	"chat:write",
	"search:read",
	"usergroups:read",
	"channels:write",
}

var defaultBotScopes = []string{
	"channels:history",
	"channels:read",
	"channels:join",
	"groups:history",
	"groups:read",
	"im:history",
	"im:read",
	"mpim:history",
	"mpim:read",
	"users:read",
	"users:read.email",
	"chat:write",
	"reactions:write",
	"usergroups:read",
}

// RegisterOAuthRoutes exposes Slack OAuth discovery and proxy endpoints
// so TrueFoundry Gateway can run the authorization-code flow.
func RegisterOAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/.well-known/oauth-authorization-server", handleAuthServerMetadata)
	mux.HandleFunc("/.well-known/oauth-protected-resource", handleProtectedResourceMetadata)
	mux.HandleFunc("/oauth/authorize", handleOAuthAuthorize)
	mux.HandleFunc("/oauth/token", handleOAuthToken)
}

func publicBase(r *http.Request) string {
	scheme := "https"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = strings.TrimSpace(strings.Split(proto, ",")[0])
	} else if r.TLS == nil && (strings.HasPrefix(r.Host, "localhost") || strings.HasPrefix(r.Host, "127.0.0.1")) {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}

func handleAuthServerMetadata(w http.ResponseWriter, r *http.Request) {
	base := publicBase(r)
	writeJSON(w, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"},
		"scopes_supported":                      defaultBotScopes,
	})
}

func handleProtectedResourceMetadata(w http.ResponseWriter, r *http.Request) {
	base := publicBase(r)
	writeJSON(w, map[string]any{
		"resource":                 base + "/mcp",
		"authorization_servers":    []string{base},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         defaultUserScopes,
	})
}

func handleOAuthAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out := url.Values{}
	for _, key := range []string{"client_id", "redirect_uri", "state"} {
		if v := q.Get(key); v != "" {
			out.Set(key, v)
		}
	}

	botScopes := strings.Join(defaultBotScopes, ",")
	userScopes := strings.Join(defaultUserScopes, ",")
	if v := strings.TrimSpace(os.Getenv("SLACK_MCP_OAUTH_BOT_SCOPES")); v != "" {
		botScopes = v
	}
	if v := strings.TrimSpace(os.Getenv("SLACK_MCP_OAUTH_USER_SCOPES")); v != "" {
		userScopes = v
	}
	// Gateway may send user scopes in `scope`. Slack rejects those as bot scopes
	// with "Invalid permissions requested", so keep bot and user scopes separate.
	out.Set("scope", botScopes)
	if userScopes != "" && userScopes != "none" {
		out.Set("user_scope", userScopes)
	}

	http.Redirect(w, r, slackAuthorizeURL+"?"+out.Encode(), http.StatusFound)
}

func handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	form := url.Values{}
	for _, key := range []string{"client_id", "client_secret", "code", "redirect_uri", "grant_type", "refresh_token", "code_verifier"} {
		if v := r.Form.Get(key); v != "" {
			form.Set(key, v)
		}
	}
	if form.Get("client_id") == "" || form.Get("client_secret") == "" {
		if user, pass, ok := r.BasicAuth(); ok {
			form.Set("client_id", user)
			form.Set("client_secret", pass)
		}
	}

	endpoint := slackTokenURL
	if form.Get("grant_type") == "refresh_token" {
		endpoint = "https://slack.com/api/oauth.v2.access"
	}

	resp, err := http.PostForm(endpoint, form)
	if err != nil {
		http.Error(w, "slack token request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "slack token response unreadable", http.StatusBadGateway)
		return
	}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
		return
	}

	if ok, _ := raw["ok"].(bool); !ok {
		writeJSONStatus(w, http.StatusBadRequest, raw)
		return
	}

	token := ""
	tokenType := "bot"
	if authed, ok := raw["authed_user"].(map[string]any); ok {
		if userToken, ok := authed["access_token"].(string); ok && userToken != "" {
			token = userToken
			tokenType = "user"
			if rt, ok := authed["refresh_token"].(string); ok && rt != "" {
				raw["refresh_token"] = rt
			}
			if exp, ok := authed["expires_in"]; ok {
				raw["expires_in"] = exp
			}
		}
	}
	if token == "" {
		if botToken, ok := raw["access_token"].(string); ok {
			token = botToken
		}
	}

	out := map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"slack_token_type": tokenType,
	}
	if v, ok := raw["refresh_token"]; ok {
		out["refresh_token"] = v
	}
	if v, ok := raw["expires_in"]; ok {
		out["expires_in"] = v
	}
	if v, ok := raw["scope"]; ok {
		out["scope"] = v
	}
	writeJSON(w, out)
}

func writeJSON(w http.ResponseWriter, v any) {
	writeJSONStatus(w, http.StatusOK, v)
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WithOAuth wraps an MCP HTTP handler with Slack OAuth discovery routes.
func WithOAuth(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	RegisterOAuthRoutes(mux)
	mux.Handle("/", next)
	return mux
}
