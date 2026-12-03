# Infrastructure

**Cloud provider:** Cloudflare (Workers for frontend deployment)

**IaC / deployment:** Wrangler v4 (Cloudflare Workers config via wrangler.jsonc); Foundry scripts for smart contract deployment (forge script with broadcast)

**Container / orchestration:** None — lazyswap is a standalone binary (no server, no backend container); lazyswap-site is a static SPA + Worker layer

**Key managed services:**
- Cloudflare Workers (frontend runtime + static asset hosting)
- Public EVM RPC endpoints (configured per chain in internal/chain/config.go; BSC, Ethereum, Polygon, Arbitrum, Base, Sepolia)
- THORchain API (cross-chain BTC swap routing)
- LI.FI API (BTC quote provider; optional partner key via LAZYSWAP_LIFI_API_KEY)
- NEAR Intents API (BTC quote provider; optional partner key via LAZYSWAP_NEAR_INTENTS_API_KEY)
- GoPlus API (pre-swap token risk check; fail-closed)
- GitHub API (lazyswap self-update resolution; https-only, compiled-in origin)
- Blockchain networks: BSC, Ethereum, Polygon, Arbitrum, Base, Sepolia (EVM); Bitcoin (cross-chain via LI.FI / NEAR Intents)

