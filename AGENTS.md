# RioNexGate

VPN / proxy management panel for **Xray-core**, **sing-box**, **SkadiCore** (with an AmneziaWG reserve profile). Go backend, React (Vite + TypeScript + Tailwind) frontend, Nginx reverse proxy, Docker Compose.

## Purpose and scope

RioNexGate manages users, nodes and proxy cores, and generates client configs, links and subscriptions. It covers:

- **VLESS + Reality stealth presets** (XHTTP / Vision / optional TLS + fragmentation) — see `docs/stealth.md`.
- **Multi-hop entry→exit chains** — see `docs/multihop.md`.
- **SkadiCore** as a third core — see `docs/skadi.md`.

The MVP is implemented and shipped. This file is the top-level agent context; `docs/` holds the deep design references.

## Repository layout

| Path | Purpose |
|------|---------|
| `backend/cmd/` | Entrypoint, `migrate` subcommand |
| `backend/internal/api/` | chi router, handlers, OpenAPI spec, auth middleware |
| `backend/internal/api/middleware/` | API-key / device-token / registration auth |
| `backend/internal/core/` | CoreManager, config generator, templates, links, QR, stats |
| `backend/internal/core/templates/` | xray / sing-box / skadi / awg0 config templates |
| `backend/internal/config/` | viper config, stealth / fragmentation / awg |
| `backend/internal/db/` | GORM repository |
| `backend/internal/models/` | User, Node, Device, Invite, Traffic, ClientStatsReport, WireGuardPeer |
| `backend/internal/netutil/` | SSRF-safe host validation and dialing |
| `backend/internal/telegram/` | Telegram bot |
| `frontend/src/` | React pages, components, `services/api.ts`, `types/` |
| `nginx/` | Reverse proxy (`nginx.conf`) + SPA (`default.conf`) |
| `scripts/` | backup / restore / letsencrypt, docker-compose wrapper, docker-doctor |
| `e2e/` | Playwright tests |
| `docs/` | Design docs (multi-hop, stealth, skadi) |
| `data/` | SQLite + generated core configs (gitignored) |

## Stack

- **Go 1.21** — chi v5, viper, gorm + sqlite (CGO in Docker), grpc (xray stats).
- **TypeScript 5** — React 18, Vite 5, Tailwind 3, axios, recharts.
- **Docker Engine** + `docker compose` v2 plugin (not legacy `docker-compose` v1).

## Commands (from repo root)

```bash
make init              # config.yaml, .env, data/ dirs, random api_key
make dev               # docker compose up --build (foreground)
make up                # detached
make down
make build
make dev-cores         # xray-core (profile cores)
make dev-cores-singbox
make dev-cores-skadi   # SkadiCore
make dev-local         # without Docker
make migrate           # run DB migration in the backend container
make docker-check      # preflight Docker check
make docker-doctor     # Docker diagnostics
make test              # backend go test + frontend npm test
make test-e2e          # Playwright
make logs
make clean             # compose down -v + rm -rf data/
```

Local development without Docker:

```bash
make -C backend migrate
make -C backend dev            # API on :8080
cd frontend && npm run dev     # UI on :5173, /api proxied to :8080
```

## URLs and ports (Docker)

| URL | Service |
|-----|---------|
| http://localhost:8888 | Panel (nginx), `HTTP_PORT` in `.env` |
| http://localhost:8888/api/* | Backend API |
| http://localhost:3000 | Frontend direct (no API proxy) |
| http://localhost:8080 | Backend direct |

API and panel auth: `X-API-Key` header = `server.api_key` from `backend/config.yaml`.

## API contract (keep in sync)

`backend/internal/api/openapi.yaml` is the source of truth for the API (served at `/api/openapi.yaml`). When the backend API changes, update in the same change:

- `frontend/src/services/api.ts` — client methods and endpoints.
- `frontend/src/types/*.ts` — request/response types.

Do not add an endpoint, field or header in one place without the others.

## Conventions and invariants

- Backend uses `cmd/` + `internal/` layout; no business logic outside `internal/`.
- After any user / node / stealth change that affects generated configs, call `core.Reload()`.
- Frontend: on 401, clear the stored API key and redirect to `/login` (handled in `services/api.ts`).
- Nginx forwards `X-API-Key` to the backend.
- Generated core configs are written to `./data/xray/`, `./data/sing-box/`, `./data/skadi/`, `./data/awg/`.
- Secrets live in `backend/config.yaml` and `.env` — never commit them; use placeholders.
- Prefer `docker compose`, not `docker-compose` v1.

## Related agent context

- `backend/AGENTS.md` — Go backend rules.
- `frontend/AGENTS.md` — frontend rules.
- `docs/stealth.md`, `docs/multihop.md`, `docs/skadi.md` — design references (also wired via `opencode.jsonc` `instructions`).
