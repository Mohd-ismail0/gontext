# Harness compatibility

Gontext exposes remote MCP over authenticated HTTP. It is not a local stdio MCP server and does not currently implement the full Streamable HTTP transport (GET/SSE, sessions, resumable streams). Configure clients using the deployed HTTPS `/mcp` URL. Browser-based clients require a strict explicit `MCP_ALLOWED_ORIGINS` list; native CLI clients generally do not send an Origin header.

## Claude Code

Add the remote HTTP server to the project `.mcp.json` (or user MCP settings), replacing URL and bearer token source:

```json
{
  "mcpServers": {
    "gontext": {
      "type": "http",
      "url": "https://gontext.example.org/mcp",
      "headersHelper": "./scripts/gontext-mcp-headers.sh"
    }
  }
}
```

Do not commit credentials. Project `.mcp.json` configuration runs in a less-trusted context and may not receive credential variables. Use Claude Code's `headersHelper` with a locally protected helper that reads a secure token source, or configure the MCP server in trusted user/local scope with the supported auth flow. Never paste a production bearer token into a shared project file.

## OpenAI Codex

Add to `~/.codex/config.toml` (or project `.codex/config.toml`):

```toml
[mcp_servers.gontext]
url = "https://gontext.example.org/mcp"
bearer_token_env_var = "GONTEXT_TOKEN"
```

Set `GONTEXT_TOKEN` in the environment used to launch Codex. This is static bearer auth; server-supported OAuth can alternatively be authorized with Codex's `codex mcp login gontext` flow when the configured IdP supports its registration model.

## OpenCode

Add to `opencode.json`:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "gontext": {
      "type": "remote",
      "url": "https://gontext.example.org/mcp",
      "headers": { "Authorization": "Bearer {env:GONTEXT_TOKEN}" },
      "enabled": true
    }
  }
}
```

For compatibility with the deployed HTTP JSON-RPC endpoint, send `Accept: application/json, text/event-stream`; the server currently returns JSON only and does not open an SSE stream.

## Organization and authorization

The token's validated tenant claim is authoritative. If a client supplies `organization_id`, it must agree with `X-Organization-Id` (when present); it can never override the authenticated tenant. Provide the organization ID and purpose in tool arguments where the schema asks for them. MCP tool descriptions and skills are usability hints, not grants: every read remains subject to Gontext policy authorization. `context.request_access` creates a pending audited request; it does not approve or grant access.

## OAuth / browser hosting

Gontext serves RFC 9728 Protected Resource Metadata at `/.well-known/oauth-protected-resource`; it does not provide an OAuth authorization server, client registration, or dynamic client registration. Use an external OIDC provider and a harness-supported client registration/token flow. Browser clients must be listed as exact origins, comma separated, in `MCP_ALLOWED_ORIGINS`. Do not use `*` on the authenticated tenant-aware service. Preflight accepts only POST on `/mcp` and GET on the PRM endpoint and a narrow header allowlist; it never enables ambient credential cookies.

At initialization, Gontext selects the requested protocol version when supported; otherwise it returns its latest supported version (`2025-11-25`), as MCP version negotiation requires. Supported versions: `2024-11-05`, `2025-03-26`, `2025-06-18`, and `2025-11-25`.

## Deployment configuration

Configure these optional MCP settings on the `serve` process. `MCP_ALLOWED_ORIGINS` is a comma-separated exact-origin allowlist; keep it unset for native/headless clients. Do not use `*`.

```dotenv
MCP_ALLOWED_ORIGINS=https://your-browser-client.example
MCP_RESOURCE_URL=https://gontext.example.org/mcp
MCP_AUTHORIZATION_SERVERS=https://login.example.org/
MCP_SCOPES_SUPPORTED=context:search,context:read,context:request_access
MCP_RESOURCE_DOCUMENTATION=https://docs.example.org/gontext
```

When `MCP_AUTHORIZATION_SERVERS` is omitted, the configured `OIDC_ISSUER` is used. The protected-resource metadata endpoint does not itself implement OAuth authorization or dynamic client registration.

## Organization and authorization

For tool calls, organization scope resolves from `X-Organization-Id`, then the legacy `org_id` query parameter, then the tool's `organization_id` argument. If both request context and tool argument are provided, they must agree. Application authentication still verifies the requested organization against the authenticated principal; a selector is never an authorization grant.

The token's validated tenant claim is authoritative. MCP tool descriptions and skills are usability hints, not grants: every read remains subject to Gontext policy authorization. `context.request_access` creates a pending audited request; it does not approve or grant access.

## Support matrix

| Client/harness | Connection | Status | Notes |
| --- | --- | --- | --- |
| Claude Code | Remote HTTP | Supported for JSON-RPC POST | Use HTTP config above; not stdio. Verify auth method supported by installed client. |
| OpenAI Codex | Remote HTTP | Supported for JSON-RPC POST | Use `bearer_token_env_var`; verify authentication support in the installed version. |
| OpenCode | Remote HTTP | Supported for JSON-RPC POST | Use remote MCP config; origin allowlist is needed only if the client is browser-hosted. |
| Generic MCP client | Remote HTTP POST | Partial | initialize, ping, tools/list, tools/call and initialized notification are handled; no GET/SSE, resumable stream, or session support. |
| Browser-hosted MCP client | Remote HTTP POST + CORS | Conditional | Configure exact `MCP_ALLOWED_ORIGINS`; configure proxy to pass Authorization and MCP headers. |
| Generic REST / event harness | REST + CloudEvents intake | Supported | Use OpenAPI and CloudEvents schema; intake auth, source binding, HMAC, and tenant authorization remain mandatory. |

Test the precise deployed version and auth configuration in a non-production tenant before onboarding agents. Never expose development/demo auth as a production workaround.
