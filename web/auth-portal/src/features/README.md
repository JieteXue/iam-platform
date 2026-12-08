# Features

Self-contained product areas. A feature owns its views, its data hooks and any
feature-specific components; it imports the design system (`components/ui`),
the console primitives (`admin/ui`), the API clients (`admin/api`) and auth
helpers, but nothing imports a feature except the router.

Layout:

```
features/<name>/
  index.tsx        entry points consumed by admin/shell/routes.tsx
  *.tsx            screens and dialogs
  *.ts             pure logic, hooks, data access for this feature
```

Current features: `me` (account surfaces), `groups` (Finder, members, rules,
menus), `global-groups` (rule-driven groups), `platforms` (list, detail tabs,
email delivery, audit), `users` (people list and drawer), `onboarding` (platform
requests and review), `audit` (event log), `templates` (member-filter templates).

`admin/views/` now holds only compatibility shells (`groups.tsx`,
`global-groups.tsx`); everything else lives in a feature.

Rules:

- no relative import from one feature into another — move shared code to
  `admin/ui`, `admin/api` or `lib`;
- keep route wiring in `admin/shell/routes.tsx` (lazy import + Suspense);
- a feature may be split further into sub-directories once it grows, as
  `features/groups` does.
