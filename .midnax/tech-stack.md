# Tech Stack

## Backend
- **Language:** Go 1.26+ (lazyswap core)
- **Key libraries:** Bubble Tea (TUI), go-ethereum, OpenZeppelin Contracts (via git submodule)

## Frontend
- **Language:** TypeScript
- **Framework:** React 18
- **Bundler:** Vite 6
- **Styling:** Tailwind CSS v4 (`@tailwindcss/vite` plugin)
- **Component library:** shadcn/ui (Radix UI primitives) + MUI v7
- **UI utilities:** lucide-react (icons), motion (animation), react-router v7 (routing), react-hook-form (forms), recharts (charts), react-dnd (drag-and-drop)
- **Package manager:** pnpm (pinned 12.15.0 in CI)

## Infrastructure
- **Smart contracts:** Solidity ^0.8.24 (pinned 0.8.24)
- **Contract toolchain:** Foundry (forge, cast)
- **Contract test helpers:** forge-std (git submodule)
- **Deployment runtime:** Cloudflare Workers (Wrangler v4)
- **Node.js:** pinned to v22 in CI

