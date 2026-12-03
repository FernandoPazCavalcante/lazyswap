# Observability

## Frontend (lazyswap-site)
- **Cloudflare Workers observability:** enabled (`observability.enabled: true` in wrangler.jsonc)

## Backend (lazyswap)
- **Application logging:** file-based via `internal/applog` → `~/.lazyswap/lazyswap.log` (never stdout; preserves TUI and MCP JSON-RPC stream integrity)
- **Test logging:** routed to `/dev/null` when `LAZYSWAP_TEST=1`
- **No external observability tools configured** across the org

## Smart Contracts
- No observability tooling configured

