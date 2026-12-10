package auth

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"go.uber.org/zap"
)

// authKey is a custom context key for storing the auth token.
type authKey struct{}

// withAuthKey adds an auth key to the context.
func withAuthKey(ctx context.Context, auth string) context.Context {
	return context.WithValue(ctx, authKey{}, auth)
}

// Authenticate checks if the request is authenticated based on the provided context.
func validateToken(ctx context.Context, logger *zap.Logger) (bool, error) {
	// no configured token means no authentication
	keyA := os.Getenv("SLACK_MCP_API_KEY")
	if keyA == "" {
		keyA = os.Getenv("SLACK_MCP_SSE_API_KEY")
		if keyA != "" {
			logger.Warn("SLACK_MCP_SSE_API_KEY is deprecated, please use SLACK_MCP_API_KEY")
		}
	}

	if keyA == "" {
		logger.Debug("No SSE API key configured, skipping authentication",
			zap.String("context", "http"),
		)
		return true, nil
	}

	// X-MCP-API-Key takes precedence when Authorization carries a Slack token (OAuth / header auth).
	if mcpKey, ok := ctx.Value(mcpAPIKeyKey{}).(string); ok && mcpKey != "" {
		mcpKey = NormalizeBearer(mcpKey)
		if subtle.ConstantTimeCompare([]byte(keyA), []byte(mcpKey)) != 1 {
			logger.Warn("Invalid MCP API key provided via X-MCP-API-Key",
				zap.String("context", "http"),
			)
			return false, fmt.Errorf("invalid auth token")
		}
		return true, nil
	}

	keyB, ok := ctx.Value(authKey{}).(string)
	if !ok || keyB == "" {
		logger.Warn("Missing auth token in context",
			zap.String("context", "http"),
		)
		return false, fmt.Errorf("missing auth")
	}

	keyB = NormalizeBearer(keyB)

	// Authorization is a Slack token (TrueFoundry OAuth or individual Slack credentials).
	// Treat as authenticated for MCP gateway purposes; Slack API auth is enforced separately.
	if IsSlackToken(keyB) {
		logger.Debug("Authorization carries a Slack token; accepting as request credential",
			zap.String("context", "http"),
		)
		return true, nil
	}

	if subtle.ConstantTimeCompare([]byte(keyA), []byte(keyB)) != 1 {
		logger.Warn("Invalid auth token provided",
			zap.String("context", "http"),
		)
		return false, fmt.Errorf("invalid auth token")
	}

	logger.Debug("Auth token validated successfully",
		zap.String("context", "http"),
	)
	return true, nil
}

type mcpAPIKeyKey struct{}

// AuthFromRequest extracts MCP and Slack credentials from request headers into context.
func AuthFromRequest(logger *zap.Logger) func(context.Context, *http.Request) context.Context {
	return func(ctx context.Context, r *http.Request) context.Context {
		authHeader := r.Header.Get("Authorization")
		ctx = withAuthKey(ctx, authHeader)

		if mcpKey := strings.TrimSpace(r.Header.Get(HeaderMCPAPIKey)); mcpKey != "" {
			ctx = context.WithValue(ctx, mcpAPIKeyKey{}, mcpKey)
		}

		if slackToken := ExtractSlackTokenFromRequest(r); slackToken != "" {
			logger.Debug("Slack token extracted from request headers",
				zap.String("context", "http"),
				zap.Bool("is_bot", strings.HasPrefix(slackToken, "xoxb-") || strings.HasPrefix(slackToken, "xoxe.xoxb-")),
			)
			ctx = WithSlackToken(ctx, slackToken)
		}

		return ctx
	}
}

// BuildMiddleware creates a middleware function that ensures authentication based on the provided transport type.
func BuildMiddleware(transport string, logger *zap.Logger) server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			logger.Debug("Auth middleware invoked",
				zap.String("context", "http"),
				zap.String("transport", transport),
				zap.String("tool", req.Params.Name),
			)

			if authenticated, err := IsAuthenticated(ctx, transport, logger); !authenticated {
				logger.Error("Authentication failed",
					zap.String("context", "http"),
					zap.String("transport", transport),
					zap.String("tool", req.Params.Name),
					zap.Error(err),
				)
				return nil, err
			}

			logger.Debug("Authentication successful",
				zap.String("context", "http"),
				zap.String("transport", transport),
				zap.String("tool", req.Params.Name),
			)

			return next(ctx, req)
		}
	}
}

// IsAuthenticated public api
func IsAuthenticated(ctx context.Context, transport string, logger *zap.Logger) (bool, error) {
	switch transport {
	case "stdio":
		return true, nil

	case "sse", "http":
		authenticated, err := validateToken(ctx, logger)

		if err != nil {
			logger.Error("HTTP/SSE authentication error",
				zap.String("context", "http"),
				zap.Error(err),
			)
			return false, fmt.Errorf("authentication error: %w", err)
		}

		if !authenticated {
			logger.Warn("HTTP/SSE unauthorized request",
				zap.String("context", "http"),
			)
			return false, fmt.Errorf("unauthorized request")
		}

		return true, nil

	default:
		logger.Error("Unknown transport type",
			zap.String("context", "http"),
			zap.String("transport", transport),
		)
		return false, fmt.Errorf("unknown transport type: %s", transport)
	}
}
