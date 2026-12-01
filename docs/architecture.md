# Architecture

One Go binary serves a JSON API under `/api` and the web app, embedded in it by release builds. It runs the container engine, the web server (Caddy, nginx, Apache or Traefik), certbot, `apt`, `systemctl`, UFW, Postfix and `journalctl` on the same machine, and keeps its data in SQLite.

## Folders

```
cmd/roost-desk/     main: reads the environment, connects the packages, starts the server; installation details for Server Settings
internal/
  auth/             users, passwords, sessions, login limits
  engine/           detection and installation of software: Docker or Podman, web servers, certbot, Postfix, UFW, Git
  services/         services as Compose projects, web server routes, domains, certificates (certbot, DNS validation
                    with lego), backups and schedules, cron jobs, notifications, email
  metrics/          CPU, memory, disks and their history
  logs/             systemd journal
  databases/        database manager: sign in with database credentials, tables, rows, SQL
  files/            file browser: browse, edit, upload, trash, folders (the code editor is web/src/features/editor, loaded on demand)
  httpx/            JSON helpers, security headers, the Guard interface
  static/           serves the web app
  firewall/         ports of the server with UFW
  panel/            port of the panel
  terminal/         shell on the server or inside a service, over WebSocket
web/
  embed.go          with -tags embed: web/dist inside the binary
  disk.go           without it: web/dist read from disk
  src/
    app/            root component, layout, sign-in
    pages/          one file per route
    features/       backups, dashboard, databases, domains, editor, email, files, monitoring,
                    notifications, services, settings, terminal
    components/     shared: layout/ and ui/
    lib/            shared logic and hooks
    config/ types/  navigation, shared types
    testing/        data used only by tests
docs/
```

## Go dependencies

```
cmd/roost-desk → all packages
databases      → services, httpx
services       → engine, httpx
firewall       → engine, httpx
auth, engine, files, logs, metrics, panel, terminal → httpx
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
