# Header-based Slack auth (TrueFoundry)

This fork adds **per-request Slack credentials via HTTP headers**, so you do not need to bake `xoxb` / `xoxp` into the container env. Env tokens still work as a fallback.

## Enable

```bash
SLACK_MCP_HEADER_AUTH=true
SLACK_MCP_HOST=0.0.0.0
SLACK_MCP_PORT=3001
# optional MCP gateway protection
# SLACK_MCP_API_KEY=some-shared-secret
```

Run with streamable HTTP (recommended for TrueFoundry Gateway):

```bash
mcp-server --transport http
```

Endpoint: `https://<host>/mcp`

SSE still works at `https://<host>/sse`.

Header-auth mode also auto-enables when transport is `sse`/`http` and **no** env Slack tokens are set.

## Accepted Slack token headers (priority order)

| Header | Example |
|--------|---------|
| `X-Slack-User-Token` | `xoxp-...` |
| `X-Slack-Bot-Token` | `xoxb-...` |
| `X-Slack-Token` | `xoxb-...` or `xoxp-...` |
| `Authorization: Bearer …` | `Bearer xoxb-...` / `Bearer xoxp-...` |

## TrueFoundry MCP Gateway wiring

### Shared bot token (header, not env)

**Auth Data** → API Key → Shared credentials:

- Header name: `X-Slack-Bot-Token`
- Value: `xoxb-your-bot-token`

Or:

- Header name: `Authorization`
- Value: `Bearer xoxb-your-bot-token`

### Per-user / OAuth access token

The server publishes Slack OAuth metadata for TrueFoundry Gateway discovery:

- `GET /.well-known/oauth-authorization-server`
- `GET /.well-known/oauth-protected-resource`
- `GET /oauth/authorize` redirects to Slack
- `POST /oauth/token` exchanges the code and returns the user token (`xoxp`) when Slack provides one, otherwise the bot token (`xoxb`)

1. In the Slack app, add the Gateway OAuth callback URL under **Redirect URLs**.
2. Register the MCP URL and choose **OAuth2** / authorization code. Discovery fills `authorization_url` and `token_url`.
3. Enter the Slack app **Client ID** and **Client Secret**. Turn off PKCE if the form enables it; Slack app install uses the client secret.
4. Add every requested bot and user scope on the Slack app before connecting. A scope that is missing from the app, or a user-only scope sent as a bot scope, makes Slack show **Invalid permissions requested**.
5. Set `SLACK_MCP_OAUTH_USER_SCOPES=none` to request only bot scopes.
6. Each user connects Slack. Gateway stores that user's token and sends `Authorization: Bearer <token>` on tool calls.

Optional env overrides: `SLACK_MCP_OAUTH_BOT_SCOPES` and `SLACK_MCP_OAUTH_USER_SCOPES` (comma-separated).

Optional: set `SLACK_MCP_API_KEY` and send it as `X-MCP-API-Key` when `Authorization` already carries the Slack token.

### Example remote MCP manifest fields

```yaml
type: mcp-server/remote
name: slack-mcp
url: https://<your-service>/mcp
auth_data:
  type: header
  headers:
    X-Slack-Bot-Token: xoxb-...
```

## Notes

- Write tools still need the usual enable flags (`SLACK_MCP_ADD_MESSAGE_TOOL=true`, etc.).
- With message posting enabled, `conversations_update_message` and `conversations_delete_message` are also registered. Set `reply_broadcast: true` with `thread_ts` to also send a thread reply to the channel.
- Search still requires a **user** token (`xoxp`); bot tokens cannot use `search.messages`.
- Set `SLACK_MCP_MESSAGE_ATTRIBUTION` (for example `via CodeForge`) to show which agent wrote a message posted with a person's token. The footer is added under the message. With an OAuth user token (`xoxp`), Slack also shows its own "via [app]" badge next to the name, for the Slack app that issued the token.
- Channel/user name caches are skipped in header-only mode because the Slack token is not known at startup. Use channel IDs and user IDs (`C...`, `U...`) instead of `#name` / `@name`.
- `users_search` by name or email lists workspace users with the request token when that cache is empty. Email lookup needs `users:read.email`.
