# CI/CD

## Frontend (lazyswap-site)
- **Trigger:** every push to `master`, all PRs, manual `workflow_dispatch`
- **Concurrency:** serialized per ref; in-progress runs never cancelled
- **Pipeline:** build (pnpm install --frozen-lockfile && pnpm build; asserts dist artifacts) → installer (bash syntax-check + smoke-test of install.sh) → deploy (Wrangler; skipped on PRs; live verification curl)
- **Secrets required:** `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`

## Smart Contracts (lazyswap-contracts)
- **Trigger:** every PR and push to `master`
- **Pipeline:** format check (forge fmt --check) → build (forge build --sizes) → test (FOUNDRY_PROFILE=ci forge test -vvv; 1024 fuzz runs) → coverage gate (≥70% over src/)
- **Local mirror:** `make gate` (fmt-check → build → test → cover)

## Backend (lazyswap)
- **CI workflow (`.github/workflows/ci.yml`):** runs on every PR and push to `master`
  - lint (golangci-lint v2.15.0)
  - test (coverage gate ≥70% ex-TUI; uploads coverage.out)
  - e2e (go test -tags e2e -race ./e2e/...; funded swap self-skips)
  - mutation-report (report-only; gremlins; never blocks)
- **Nightly workflow (`.github/workflows/nightly.yml`):** scheduled 0 3 * * *
  - mutation (blocking; fails when efficacy < 50%)
  - funded-e2e (real tiny swap on bsc_testnet; requires LAZYSWAP_E2E_MNEMONIC secret)
- **Release workflow (`.github/workflows/release.yml`):** on push to `master`
  - semantic-release v24 with exec plugin
  - cross-compile via scripts/build-release.sh (CGO_ENABLED=0; targets linux-x64/arm64, darwin-x64/arm64)
  - version stamped via ldflags from git tag
- **Branch strategy:** trunk-based (master); beta/stable branches for release channels
- **Local mirror:** `make gate` (lint → test → cover)

