# iam-auth-portal

IAM 的登录 / 加入码 / 账号页。Vite + React + TypeScript + Tailwind v4；
控件按 shadcn/ui 结构（Radix Slot + cva），视觉按 Apple HIG。

```bash
npm ci
npm run dev      # :5173，代理 /api → :8080，/auth → :8081
npm run build    # 产物在 dist/
```

环境变量（构建期注入）：

- `VITE_AUTH_MODE` — `oidc`（默认）或 `dev`（`X-IAM-Dev-User` 模拟）
- `VITE_OIDC_ISSUER` — 默认 `/auth/realms/main`
- `VITE_OIDC_CLIENT_ID` — 默认 `iam-admin-web`
- `VITE_API_BASE` — 默认 `/api/v1`

结构与设计约定见 [`docs/guides/auth-portal.md`](../../docs/guides/auth-portal.md)。
