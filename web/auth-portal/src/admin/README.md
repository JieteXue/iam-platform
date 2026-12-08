# admin/ — console structure

```text
AdminApp.tsx        15 lines: mounts the shell, nothing else
shell/              AdminShell, Sidebar, Overview, CommandPalette, routes, session hook
views/              one folder/file per screen (users, groups, platform/, self, audit, …)
finder/             reusable Finder primitives: selection, keyboard, columns, pane
api/                typed HTTP client split by domain (client, users, platforms, groups, …)
ui/                 shared presentational atoms (card, row, badges, buttons, fields, skeletons)
filter/             rule-builder wrapper for member filters
hooks.ts shared.ts  cross-view hooks and small helpers
api.ts ui.tsx       re-export shells kept for old `../api` / `../ui` imports
```

## Where does new code go?

- **A new screen** → `views/<name>/index.tsx` plus per-tab files; register it in `shell/routes.ts` and `AdminApp`'s lazy import map.
- **A reusable list/selection behaviour** → `finder/` (never re-implement marquee/cmd-click in a view).
- **An API call** → `api/<domain>.ts`; types in `api/types.ts`; re-export from `api/index.ts`.
- **A visual atom used twice** → `ui/`.
- **Wiring only** → `shell/`; keep files here free of business rules.

Rules: `.tsx` files stay under ~450 lines, imports always go through `../api` / `../ui`
(so re-export shells can be removed later without touching every call site), and
the Apple-style design vocabulary from the `apple-glass-ui` skill applies
unchanged.
