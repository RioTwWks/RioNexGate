# RioNexGate

> Перевод `AGENTS.md` для людей. Активным источником правил для агента является англоязычный `AGENTS.md`; этот файл — справочный.

Панель управления прокси на **Xray-core**, **sing-box**, **SkadiCore** (с резервным профилем AmneziaWG). Go-бэкенд, фронтенд на React (Vite + TypeScript + Tailwind), Nginx reverse proxy, Docker Compose.

## Назначение и область

RioNexGate управляет пользователями, узлами и прокси-ядрами, генерирует клиентские конфиги, ссылки и подписки. Поддерживает:

- **VLESS + Reality stealth-пресеты** (XHTTP / Vision / опционально TLS + фрагментация) — см. `docs/stealth.md`.
- **Multi-hop цепочки entry→exit** — см. `docs/multihop.md`.
- **SkadiCore** как третье ядро — см. `docs/skadi.md`.

MVP реализован и работает. Этот файл — верхнеуровневый контекст агента; `docs/` содержит глубокие проектные описания.

## Структура репозитория

| Путь | Назначение |
|------|-----------|
| `backend/cmd/` | Точка входа, subcommand `migrate` |
| `backend/internal/api/` | chi-роутер, обработчики, OpenAPI-спека, middleware авторизации |
| `backend/internal/api/middleware/` | Авторизация по API-ключу / device-токену / регистрации |
| `backend/internal/core/` | CoreManager, генератор конфигов, шаблоны, ссылки, QR, статистика |
| `backend/internal/core/templates/` | Шаблоны конфигов xray / sing-box / skadi / awg0 |
| `backend/internal/config/` | viper-конфиг, stealth / fragmentation / awg |
| `backend/internal/db/` | GORM-репозиторий |
| `backend/internal/models/` | User, Node, Device, Invite, Traffic, ClientStatsReport, WireGuardPeer |
| `backend/internal/netutil/` | SSRF-безопасная валидация хостов и dial |
| `backend/internal/telegram/` | Telegram-бот |
| `frontend/src/` | React-страницы, компоненты, `services/api.ts`, `types/` |
| `nginx/` | Reverse proxy (`nginx.conf`) + SPA (`default.conf`) |
| `scripts/` | backup / restore / letsencrypt, обёртка docker-compose, docker-doctor |
| `e2e/` | Playwright-тесты |
| `docs/` | Проектные доки (multi-hop, stealth, skadi) |
| `data/` | SQLite + сгенерированные конфиги ядер (в `.gitignore`) |

## Стек

- **Go 1.21** — chi v5, viper, gorm + sqlite (CGO в Docker), grpc (xray stats).
- **TypeScript 5** — React 18, Vite 5, Tailwind 3, axios, recharts.
- **Docker Engine** + `docker compose` v2 (не legacy `docker-compose` v1).

## Команды (из корня репозитория)

```bash
make init              # config.yaml, .env, каталоги data/, случайный api_key
make dev               # docker compose up --build (foreground)
make up                # detached
make down
make build
make dev-cores         # xray-core (profile cores)
make dev-cores-singbox
make dev-cores-skadi   # SkadiCore
make dev-local         # без Docker
make migrate           # миграция БД в контейнере backend
make docker-check      # предварительная проверка Docker
make docker-doctor     # диагностика Docker
make test              # backend go test + frontend npm test
make test-e2e          # Playwright
make logs
make clean             # compose down -v + rm -rf data/
```

Локальная разработка без Docker:

```bash
make -C backend migrate
make -C backend dev            # API на :8080
cd frontend && npm run dev     # UI на :5173, /api проксируется на :8080
```

## URL и порты (Docker)

| URL | Сервис |
|-----|--------|
| http://localhost:8888 | Панель (nginx), `HTTP_PORT` в `.env` |
| http://localhost:8888/api/* | Backend API |
| http://localhost:3000 | Фронтенд напрямую (без API-прокси) |
| http://localhost:8080 | Бэкенд напрямую |

Авторизация API и панели: заголовок `X-API-Key` = `server.api_key` из `backend/config.yaml`.

## Контракт API (держи в синхроне)

`backend/internal/api/openapi.yaml` — источник истины для API (отдаётся по `/api/openapi.yaml`). При изменении backend API в том же изменении обновляй:

- `frontend/src/services/api.ts` — клиентские методы и эндпоинты.
- `frontend/src/types/*.ts` — типы запросов/ответов.

Не добавляй эндпоинт, поле или заголовок только в одном месте.

## Соглашения и инварианты

- Бэкенд использует layout `cmd/` + `internal/`; бизнес-логика — только внутри `internal/`.
- После любого изменения user / node / stealth, влияющего на сгенерированные конфиги, вызывай `core.Reload()`.
- Фронтенд: при 401 — очистить сохранённый API-ключ и редирект на `/login` (реализовано в `services/api.ts`).
- Nginx пробрасывает `X-API-Key` на бэкенд.
- Сгенерированные конфиги ядер пишутся в `./data/xray/`, `./data/sing-box/`, `./data/skadi/`, `./data/awg/`.
- Секреты лежат в `backend/config.yaml` и `.env` — не коммитить, использовать плейсхолдеры.
- Использовать `docker compose`, не `docker-compose` v1.

## Связанный контекст агента

- `backend/AGENTS.md` — правила Go-бэкенда.
- `frontend/AGENTS.md` — правила фронтенда.
- `docs/stealth.md`, `docs/multihop.md`, `docs/skadi.md` — проектные описания (также подключены через `instructions` в `opencode.jsonc`).
