# RioNexGate backend

> Перевод `AGENTS.md` для людей. Активным источником правил для агента является англоязычный `backend/AGENTS.md`.

Сервис на Go 1.21. Путь модуля `rionexgate`. HTTP API через chi v5, конфиг через viper, хранилище GORM + SQLite (CGO), xray stats через grpc.

## Структура

- `cmd/main.go` — точка входа + subcommand `migrate`.
- `internal/api/` — chi-роутер, обработчики, `openapi.yaml`.
- `internal/api/middleware/` — middleware авторизации.
- `internal/core/` — CoreManager, генератор конфигов, шаблоны, ссылки, QR, статистика.
- `internal/config/` — загрузка и валидация viper-конфига.
- `internal/db/` — GORM-репозиторий.
- `internal/models/` — сущности.
- `internal/netutil/` — SSRF-безопасная работа с сетью.
- `internal/telegram/` — Telegram-бот.

## Команды

```bash
make -C backend dev      # go run ./cmd/main.go   (:8080)
make -C backend migrate  # go run ./cmd/main.go migrate
make -C backend test     # go test ./...
```

Из корня репозитория `make test` запускает `cd backend && CGO_ENABLED=1 go test ./...` (CGO нужен для sqlite-драйвера).

## Конфиг

- Шаблон: `backend/config.example.yaml`; реальный конфиг: `backend/config.yaml` (в `.gitignore`).
- Загружается через viper; env `CONFIG_PATH`, подстановка `${TELEGRAM_BOT_TOKEN}`.
- Плейсхолдерный / слабый `api_key` отклоняется при старте (fatal). `make init` генерирует случайный ключ.
- Чувствительные флаги: `server.allow_open_register`, `server.allow_private_probes`, `server.enable_docs`, `server.require_subscription_sig`.

## Middleware авторизации (`internal/api/middleware/`)

- `APIKeyAuth` / `APIKeyAuthDynamic` — `X-API-Key`, сравнение в константное время через `SecureEqual`. `APIKeyAuthDynamic` перечитывает ключ на каждый запрос (поддержка ротации).
- `DeviceTokenAuth` — `X-Device-Token` для клиентских эндпоинтов RioNexTunnel; проверяет active / не истёк / квота не превышена.
- `ClientRegisterAuth` / `ResolveRegisterAuth` — гейтит `POST /api/client/register` по `X-API-Key`, `X-Registration-Secret` или invite-токену. Не оставляй регистрацию открытой без явного `allow_open_register`.
- Любой новый эндпоинт `/api/client/*` должен гейтиться одним из перечисленных.

## Шаблоны конфигов (`internal/core/templates/*.tmpl`)

Шаблоны: `xray.json.tmpl`, `singbox.json.tmpl`, `skadi.toml.tmpl`, `awg0.conf.tmpl`.

- Относись как к security-sensitive: они отдают секреты (ключи, UUID).
- Экранируй каждое пользовательское значение через хелперы `encoding/json` (`jsonString` / `jsonStringList`), никогда не конкатенацией строк.
- Reality-поля (`dest`, `server_names`, `private_key`, `short_ids`, `fingerprint`) должны совпадать с `docs/stealth.md` и конфигом `core.stealth`.
- `mode` у XHTTP должен быть `stream-one`, не `auto`.

## SSRF-защита (`internal/netutil/ssrf.go`)

- `IsBlockedIP` / `ResolveAllowedIPs` / `ValidateHost` / `DialTCP` блокируют loopback / private / link-local / metadata-адреса, если не задан `allowPrivate`.
- Всегда резолви, затем dial конкретного IP (анти DNS rebinding); не dial сырой hostname.
- Любой новый исходящий запрос из бэкенда (health-чеки, тест dest) должен идти через эти хелперы с `allowPrivate` = `server.allow_private_probes`.

## Управление ядром

- После изменений user / node / stealth — перезагрузи активное ядро (`CoreManager.Reload()`).
- Статистика приходит из xray Stats API (grpc) и объединяется со статистикой от клиентов.

## Тесты

- `go test ./...` должен проходить. Интеграционные тесты — в `internal/api/integration_test.go`.
- Изменения конфига / шаблонов / SSRF должны добавлять или обновлять unit-тесты (`*_test.go` рядом с исходником).
