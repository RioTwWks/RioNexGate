# RioNexGate backend

Go 1.21 service. Module path `rionexgate`. HTTP API via chi v5, config via viper, storage via GORM + SQLite (CGO), xray stats via grpc.

## Layout

- `cmd/main.go` — entrypoint + `migrate` subcommand.
- `internal/api/` — chi router, handlers, `openapi.yaml`.
- `internal/api/middleware/` — auth middlewares.
- `internal/core/` — CoreManager, config generator, templates, links, QR, stats.
- `internal/config/` — viper config loading + validation.
- `internal/db/` — GORM repository.
- `internal/models/` — entities.
- `internal/netutil/` — SSRF-safe networking.
- `internal/telegram/` — Telegram bot.

## Commands

```bash
make -C backend dev      # go run ./cmd/main.go   (:8080)
make -C backend migrate  # go run ./cmd/main.go migrate
make -C backend test     # go test ./...
```

From the repo root, `make test` runs `cd backend && CGO_ENABLED=1 go test ./...` (CGO is required for the sqlite driver).

## Config

- Template: `backend/config.example.yaml`; real config: `backend/config.yaml` (gitignored).
- Loaded via viper; `CONFIG_PATH` env, `${TELEGRAM_BOT_TOKEN}` substitution.
- Placeholder / weak `api_key` is rejected at startup (fatal). `make init` generates a random key.
- Sensitive knobs: `server.allow_open_register`, `server.allow_private_probes`, `server.enable_docs`, `server.require_subscription_sig`.

## Auth middleware (`internal/api/middleware/`)

- `APIKeyAuth` / `APIKeyAuthDynamic` — `X-API-Key`, constant-time compare via `SecureEqual`. `APIKeyAuthDynamic` re-reads the key on every request (supports rotation).
- `DeviceTokenAuth` — `X-Device-Token` for RioNexTunnel client endpoints; enforces user active / not expired / quota not exceeded.
- `ClientRegisterAuth` / `ResolveRegisterAuth` — gates `POST /api/client/register` by `X-API-Key`, `X-Registration-Secret`, or invite token. Never leave registration open without an explicit `allow_open_register` decision.
- Any new `/api/client/*` endpoint must be gated by one of the above.

## Config templates (`internal/core/templates/*.tmpl`)

Templates: `xray.json.tmpl`, `singbox.json.tmpl`, `skadi.toml.tmpl`, `awg0.conf.tmpl`.

- Treat them as security-sensitive: they emit secrets (keys, UUIDs).
- Escape every user-controlled value through `encoding/json` helpers (`jsonString` / `jsonStringList`), never by string concatenation.
- Reality fields (`dest`, `server_names`, `private_key`, `short_ids`, `fingerprint`) must match `docs/stealth.md` and the `core.stealth` config.
- XHTTP `mode` must be `stream-one`, not `auto`.

## SSRF protection (`internal/netutil/ssrf.go`)

- `IsBlockedIP` / `ResolveAllowedIPs` / `ValidateHost` / `DialTCP` block loopback / private / link-local / metadata addresses unless `allowPrivate` is set.
- Always resolve then dial a concrete IP (anti DNS rebinding); never dial a raw hostname.
- Any new outbound request from the backend (health checks, dest tests) must go through these helpers with `allowPrivate` = `server.allow_private_probes`.

## Core management

- After user / node / stealth changes, reload the active core (`CoreManager.Reload()`).
- Stats come from the xray Stats API (grpc) and are merged with client-reported stats.

## Tests

- `go test ./...` must pass. Integration tests live in `internal/api/integration_test.go`.
- Config / template / SSRF changes must add or update unit tests (`*_test.go` next to the source).
