# roost-desk

A self-hosted server control panel, inspired mainly by [Plesk](https://www.plesk.com/) and borrowing the best ideas from modern deploy platforms such as [Coolify](https://coolify.io/) and [Dokploy](https://dokploy.com/).

The goal is one panel for both worlds: classic hosting management (sites, domains, SSL) and Git or container based deployments.

## Fast and lightweight first

Speed, low weight and performance are the main focus of the project. A control panel should leave the server's resources to the apps it manages.

- **No server dependencies:** a single Go binary built on the standard library.
- **Small payload:** about 60 KB for the whole web app with Brotli.
- **No runtime compression cost:** assets are compressed at build time (Brotli q11, gzip q9).
- **Aggressive caching:** hashed assets are served as immutable.
- **Lean UI runtime:** [`@tanstack/redact`](https://www.npmjs.com/package/@tanstack/redact) and few dependencies.

New features and dependencies have to justify their cost.

## Status

Early stage. The UI runs on **demo data**: nothing is executed on a real server yet. The Go binary only serves the web app.

| Area | Inspiration | State |
|---|---|---|
| Domains and SSL, with a form and a live Caddyfile editor | Plesk | UI only, changes are not sent to Caddy |
| Sites: service, static, PHP | Plesk | UI only |
| Services, environments, deploy history, rollback | Coolify, Dokploy | UI only, simulated |
| Command palette and keyboard shortcuts | | Working |
| Databases | | Listed with demo data |
| Files, backups, monitoring, server settings | | Not implemented |

## Stack

- **Server:** Go, standard library only. Serves precompressed assets (Brotli, gzip) with SPA fallback.
- **Web:** React, TypeScript, Vite, Tailwind CSS.

## Requirements

- Go (version in `go.mod`)
- Node.js and [pnpm](https://pnpm.io/)
- [Task](https://taskfile.dev/)

## Usage

```sh
task run        # build the web app and start the server on http://localhost:8080
task web:dev    # Vite dev server
task web:test   # run web tests
task build      # build the roost-desk binary
task clean      # remove build output
```

The binary reads `web/dist` relative to the working directory, so run it from the project root.

To try the panel on a test virtual machine (`task vm:deploy`), see [docs/vm.md](docs/vm.md).
