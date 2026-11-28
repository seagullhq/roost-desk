# roost-desk

A self-hosted server control panel, inspired mainly by [Plesk](https://www.plesk.com/) and borrowing the best ideas from modern deploy platforms such as [Coolify](https://coolify.io/) and [Dokploy](https://dokploy.com/).

The goal is one panel for both worlds: classic hosting management (sites, domains, SSL) and Git or container based deployments.

## Fast and lightweight first

Speed, low weight and performance are the main focus of the project. A control panel should leave the server's resources to the apps it manages.

- **No server dependencies:** a single static Go binary. The only direct third-party module is the embedded SQLite driver.
- **Small payload:** about 60 KB for the whole web app with Brotli.
- **No runtime compression cost:** assets are compressed at build time (Brotli q11, gzip q9).
- **Aggressive caching:** hashed assets are served as immutable.
- **Lean UI runtime:** [`@tanstack/redact`](https://www.npmjs.com/package/@tanstack/redact) and few dependencies.

New features and dependencies have to justify their cost.

## Status

Early stage. Users, services, the file browser, monitoring and logs work on the real server (system features are Linux only). The **Domains & SSL** editor still shows a preview that is not applied.

| Area | Inspiration | State |
|---|---|---|
| Domains and SSL, with a form and a live Caddyfile editor | Plesk | UI only, changes are not sent to Caddy |
| Sites: service, static, PHP | Plesk | UI only |
| Services from Git, a Docker image or Compose file, a template or a static folder, on Docker or Podman, with domains through the server's Caddy ([details](docs/vm.md#services-and-containers)) | Coolify, Dokploy | Linux only, runs as root |
| Deploy history and rollback | Coolify, Dokploy | Not implemented |
| Command palette and keyboard shortcuts | | Working |
| Databases | | Database and cache services, created from templates |
| First setup, login, users and roles ([details](docs/vm.md#first-setup-and-users)) | | Working |
| File browser ([details](docs/vm.md#file-browser)) | Plesk | Read-only |
| Monitoring (CPU and RAM of the last hour, uptime, load) and system logs ([details](docs/vm.md#monitoring-and-logs)) | Plesk | Read-only, Linux only |
| Backups, server settings | | Not implemented |

## Stack

- **Server:** Go standard library, plus SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), pure Go) for the users. Serves precompressed assets (Brotli, gzip) with SPA fallback.
- **Web:** React, TypeScript, Vite, Tailwind CSS.

## Requirements

- Go (version in `go.mod`)
- Node.js and [pnpm](https://pnpm.io/)
- [Task](https://taskfile.dev/)

## Usage

```sh
task run        # build the web app and start the server on http://localhost:8080
task web:dev    # Vite dev server, needs the Go server too (go run .)
task web:test   # run web tests
task build      # build the roost-desk binary
task clean      # remove build output
```

On first start the server log shows the setup code that creates the administrator. Locally the database is in `data/` (override with `ROOST_DATA`).

The binary reads `web/dist` relative to the working directory, so run it from the project root.

To try the panel on a test virtual machine (`task vm:deploy`), see [docs/vm.md](docs/vm.md).
