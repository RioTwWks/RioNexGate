# RioNexGate frontend

> Перевод `AGENTS.md` для людей. Активным источником правил для агента является англоязычный `frontend/AGENTS.md`.

React 18 + TypeScript 5 + Vite 5 + Tailwind 3 + axios + recharts.

## Команды

```bash
cd frontend
npm run dev       # vite dev server :5173, /api проксируется на backend :8080
npm run build     # tsc --noEmit && vite build  (проверка типов + сборка)
npm run preview
```

## Безопасность типов

- `npm run build` сначала запускает `tsc --noEmit` — строгая проверка типов является частью сборки. Держи её зелёной.
- Типы лежат в `frontend/src/types/*.ts` и должны зеркалить `backend/internal/api/openapi.yaml`.
- Не используй `any`, чтобы «заглушить» компилятор; добавь или обнови тип.

## API-клиент (`frontend/src/services/api.ts`)

- Axios-инстанс с `baseURL: '/api'`.
- Request-интерцептор подставляет `X-API-Key` из `localStorage`.
- Response-интерцептор: при 401 очищает ключ и редиректит на `/login`.
- Все вызовы к бэкенду идут через этот модуль — никаких голых `fetch` / `axios` в компонентах.

## Соглашения по UI

- Стили — на Tailwind (без CSS-in-JS; избегай ad-hoc inline-стилей за пределами Tailwind-утилит).
- Страницы в `src/pages/`, общие компоненты в `src/components/`.
- Защищённые маршруты используют `ProtectedRoute` (редирект на `/login` без авторизации).
- UI stealth-настроек показывает предупреждения о небезопасных конфигах (см. `docs/stealth.md`).
