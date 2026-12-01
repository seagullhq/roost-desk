# Architecture

One Go binary serves a JSON API under `/api` and the web app, embedded in it by release builds. It runs the container engine, Caddy, `apt` and `journalctl` on the same machine, and keeps its data in SQLite.

## Folders

```
cmd/roost-desk/     main: reads the environment, connects the packages, starts the server
internal/
  auth/             users, passwords, sessions, login limits
  engine/           software of the server: Docker or Podman, Caddy, Git
  services/         services as Compose projects, Caddy routes
  metrics/          CPU, memory, disks and their history
  logs/             systemd journal
  databases/        database manager: sign in with database credentials, tables, rows, SQL
  files/            file browser: browse, edit, upload, trash, folders (the code editor is web/src/features/editor, loaded on demand)
  httpx/            JSON helpers, security headers, the Guard interface
  static/           serves the web app
web/
  embed.go          with -tags embed: web/dist inside the binary
  disk.go           without it: web/dist read from disk
  src/
    app/            root component, layout, sign-in
    pages/          one file per route
    features/       dashboard, domains, files, monitoring, services
    components/     shared: layout/ and ui/
    lib/            shared logic and hooks
    config/ types/  navigation, shared types
    testing/        data used only by tests
docs/
```

## Go dependencies

```
cmd/roost-desk → all packages
services       → engine, httpx
auth, engine, metrics, logs, files → httpx
httpx, static  → nothing internal
```

- `roost-desk.service` uses `KillMode=process`, so stopping or updating the panel leaves containers running.
- A package protects its routes through `httpx.Guard`, so it doesn't import `auth`.
- Each package registers or exposes its own handlers; there are no separate "handlers" or "models" layers.
- Tests live next to the code. `services` tests use a fake guard: real sessions and roles are tested in `auth`.

## Web rules

- Import other folders with `@/…`; use `./…` inside the same folder. No `index.ts` barrels.
- Direction: `components`, `lib`, `types`, `config` → `features` → `pages` → `app`. Not enforced by a tool.
- File names in kebab-case.
- Form rules in `features/services/new-service.ts` repeat those of `internal/services/compose.go`: change them together.
