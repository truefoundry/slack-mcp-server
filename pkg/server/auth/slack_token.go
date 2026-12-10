package auth

import (
	"context"
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
)

// Header names accepted for Slack credentials (checked in order).
const (
	HeaderSlackBotToken  = "X-Slack-Bot-Token"
	HeaderSlackUserToken = "X-Slack-User-Token"
	HeaderSlackToken     = "X-Slack-Token"
	HeaderMCPAPIKey      = "X-MCP-API-Key"
)

type slackTokenKey struct{}

// WithSlackToken stores a Slack token on the context.
func WithSlackToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, slackTokenKey{}, token)
}

// SlackTokenFromContext returns a Slack token previously stored on the context.
func SlackTokenFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	token, ok := ctx.Value(slackTokenKey{}).(string)
	if !ok || token == "" {
		return "", false
	}
	return token, true
}

// HeaderAuthEnabled reports whether the server should accept Slack tokens from HTTP headers.
// Enabled when SLACK_MCP_HEADER_AUTH is true/1/yes, or when no env Slack tokens are configured
// and transport is network-facing (caller decides transport separately).
func HeaderAuthEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("SLACK_MCP_HEADER_AUTH")))
	return v == "true" || v == "1" || v == "yes"
}

// EnvSlackTokensConfigured reports whether any startup Slack env credentials are set.
func EnvSlackTokensConfigured() bool {
	if os.Getenv("SLACK_MCP_XOXP_TOKEN") != "" {
		return true
	}
	if os.Getenv("SLACK_MCP_XOXB_TOKEN") != "" {
		return true
	}
	if os.Getenv("SLACK_MCP_XOXC_TOKEN") != "" && os.Getenv("SLACK_MCP_XOXD_TOKEN") != "" {
		return true
	}
	return false
}

// IsSlackToken returns true if the value looks like a Slack API token.
func IsSlackToken(token string) bool {
	token = strings.TrimSpace(token)
	token = strings.TrimPrefix(token, "Bearer ")
	prefixes := []string{
		"xoxb-", "xoxp-", "xoxc-", "xoxe.xoxb-", "xoxe.xoxp-", "xoxe.xoxc-",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(token, p) {
			return true
		}
	}
	return false
}

// NormalizeBearer strips an optional "Bearer " prefix.
func NormalizeBearer(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(value, "Bearer "))
	}
	return value
}

// ExtractSlackTokenFromRequest reads Slack credentials from well-known headers.
// Priority: X-Slack-User-Token > X-Slack-Bot-Token > X-Slack-Token > Authorization (if Slack-shaped).
func ExtractSlackTokenFromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}

	if v := strings.TrimSpace(r.Header.Get(HeaderSlackUserToken)); v != "" {
		return NormalizeBearer(v)
	}
	if v := strings.TrimSpace(r.Header.Get(HeaderSlackBotToken)); v != "" {
		return NormalizeBearer(v)
	}
	if v := strings.TrimSpace(r.Header.Get(HeaderSlackToken)); v != "" {
		return NormalizeBearer(v)
	}

	authHeader := NormalizeBearer(r.Header.Get("Authorization"))
	if IsSlackToken(authHeader) {
		return authHeader
	}

	// Optional: treat Authorization as Slack token only when explicitly enabled
	// and it isn't being used as the MCP API key.
	if allow := strings.ToLower(os.Getenv("SLACK_MCP_TOKEN_FROM_AUTH_HEADER")); allow == "true" || allow == "1" || allow == "yes" {
		if authHeader != "" && !isConfiguredMCPAPIKey(authHeader) {
			return authHeader
		}
	}

	return ""
}

func isConfiguredMCPAPIKey(token string) bool {
	key := os.Getenv("SLACK_MCP_API_KEY")
	if key == "" {
		key = os.Getenv("SLACK_MCP_SSE_API_KEY")
	}
	return key != "" && subtleConstantTimeEqual(key, token)
}

func subtleConstantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
