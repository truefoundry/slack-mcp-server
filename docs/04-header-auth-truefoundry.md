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

1. Configure Gateway **OAuth2** against Slack (or Individual Credentials).
2. Gateway forwards the access token as `Authorization: Bearer xoxp-...`.
3. This server detects Slack-shaped bearer tokens and uses them as the Slack API credential.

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
- Channel/user name caches are skipped in header-only mode because the Slack token is not known at startup. Use channel IDs and user IDs (`C...`, `U...`) instead of `#name` / `@name`.
