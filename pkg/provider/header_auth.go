package provider

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	mcpauth "github.com/korotovsky/slack-mcp-server/pkg/server/auth"
	slackdumpauth "github.com/rusq/slackdump/v3/auth"
	"go.uber.org/zap"
)

// clientCacheEntry holds a lazily created Slack client for a header-supplied token.
type clientCacheEntry struct {
	client SlackAPI
}

type boundSlackClientKey struct{}

// resolveSlack returns the Slack client for this request.
// Priority: header Slack token (per-request pool) > env-configured client.
func (ap *ApiProvider) resolveSlack(ctx context.Context) (SlackAPI, error) {
	if ctx != nil {
		if bound, ok := ctx.Value(boundSlackClientKey{}).(SlackAPI); ok && bound != nil {
			return bound, nil
		}
	}

	if token, ok := mcpauth.SlackTokenFromContext(ctx); ok && token != "" {
		return ap.clientForToken(token)
	}

	if ap.client != nil {
		return ap.client, nil
	}

	return nil, fmt.Errorf("no Slack credentials: set SLACK_MCP_XOXB_TOKEN/XOXP_TOKEN env vars, or pass X-Slack-Bot-Token / X-Slack-User-Token / Authorization: Bearer xoxb-|xoxp-...")
}

// BindSlackClientMiddleware resolves the Slack client once per tool call and attaches it to context.
func (ap *ApiProvider) BindSlackClientMiddleware() server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			client, err := ap.resolveSlack(ctx)
			if err != nil {
				ap.logger.Error("Slack client resolution failed",
					zap.String("tool", req.Params.Name),
					zap.Error(err),
				)
				return nil, err
			}
			ctx = context.WithValue(ctx, boundSlackClientKey{}, client)
			return next(ctx, req)
		}
	}
}

// Slack returns the Slack API client for the current request context.
// Prefer this so header-based tokens are honored.
func (ap *ApiProvider) Slack(ctx context.Context) SlackAPI {
	client, err := ap.resolveSlack(ctx)
	if err != nil {
		ap.logger.Error("Failed to resolve Slack client", zap.Error(err))
		return nil
	}
	return client
}

// EnvSlack returns the process-level client created from environment tokens, if any.
func (ap *ApiProvider) EnvSlack() SlackAPI {
	return ap.client
}

// HeaderAuthMode reports whether this provider expects per-request header credentials.
func (ap *ApiProvider) HeaderAuthMode() bool {
	return ap.headerAuth
}

func (ap *ApiProvider) clientForToken(token string) (SlackAPI, error) {
	ap.clientsMu.RLock()
	if entry, ok := ap.clientsByToken[token]; ok {
		ap.clientsMu.RUnlock()
		return entry.client, nil
	}
	ap.clientsMu.RUnlock()

	ap.clientsMu.Lock()
	defer ap.clientsMu.Unlock()

	if entry, ok := ap.clientsByToken[token]; ok {
		return entry.client, nil
	}

	authProvider, err := slackdumpauth.NewValueAuth(token, "")
	if err != nil {
		return nil, fmt.Errorf("invalid Slack token from header: %w", err)
	}

	client, err := NewMCPSlackClient(authProvider, ap.logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create Slack client from header token: %w", err)
	}

	if ap.clientsByToken == nil {
		ap.clientsByToken = make(map[string]*clientCacheEntry)
	}
	ap.clientsByToken[token] = &clientCacheEntry{client: client}

	ap.logger.Info("Created Slack client from request header token",
		zap.String("context", "http"),
		zap.Bool("is_bot", client.IsBotToken()),
		zap.Bool("is_oauth", client.IsOAuth()),
	)

	// Warm caches once per process when running in header-only mode.
	if ap.headerAuth && !ap.usersReady.Load() {
		ap.SkipCache()
	}

	return client, nil
}
