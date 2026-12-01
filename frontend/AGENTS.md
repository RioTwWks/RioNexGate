# RioNexGate frontend

React 18 + TypeScript 5 + Vite 5 + Tailwind 3 + axios + recharts.

## Commands

```bash
cd frontend
npm run dev       # vite dev server :5173, /api proxied to backend :8080
npm run build     # tsc --noEmit && vite build  (type-check + bundle)
npm run preview
```

## Type safety

- `npm run build` runs `tsc --noEmit` first — a strict type-check is part of the build. Keep it green.
- Types live in `frontend/src/types/*.ts` and must mirror `backend/internal/api/openapi.yaml`.
- Do not use `any` to silence the compiler; add or update a type instead.

## API client (`frontend/src/services/api.ts`)

- Axios instance with `baseURL: '/api'`.
- Request interceptor injects `X-API-Key` from `localStorage`.
- Response interceptor: on 401, clears the key and redirects to `/login`.
- All backend calls go through this module — no raw `fetch` / `axios` calls in components.

## UI conventions

- Tailwind for styling (no CSS-in-JS; avoid ad-hoc inline styles beyond Tailwind utilities).
- Pages in `src/pages/`, shared components in `src/components/`.
- Protected routes use `ProtectedRoute` (redirect to `/login` when unauthenticated).
- The stealth settings UI surfaces warnings for unsafe configs (see `docs/stealth.md`).
