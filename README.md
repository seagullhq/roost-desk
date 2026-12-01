# roost-desk

A self-hosted server control panel, inspired mainly by [Plesk](https://www.plesk.com/) and borrowing the best ideas from modern deploy platforms such as [Coolify](https://coolify.io/) and [Dokploy](https://dokploy.com/).

The goal is one panel for both worlds: classic hosting management (sites, domains, SSL) and Git or container based deployments.

## Fast and lightweight first

Speed, low weight and performance are the main focus of the project. A control panel should leave the server's resources to the apps it manages.

- **One file to run:** a single Go binary with the web app inside; the release build for servers is static. Few direct third-party modules: SQLite, PostgreSQL and MariaDB/MySQL drivers (all pure Go), WebSocket and pseudo-terminal for the terminal, [`lego`](https://github.com/go-acme/lego) for certificates validated through the DNS, and `golang.org/x`.
- **Small payload:** with Brotli, about 120 KB to open the panel and 434 KB for the whole web app; the code editor and the terminal load only when used.
- **No runtime compression cost:** assets are compressed at build time (Brotli q11, gzip q9).
- **Aggressive caching:** hashed assets are served as immutable.
- **Lean UI runtime:** [`@tanstack/redact`](https://www.npmjs.com/package/@tanstack/redact) and few dependencies.

New features and dependencies have to justify their cost.

## Status

Early stage. Users, services, the file browser, monitoring and logs work on the real server (system features are Linux only).

| Area | Inspiration | State |
|---|---|---|
| Domains and SSL ([details](docs/domains.md)), with a form and a Caddyfile editor | Plesk | Linux only; the editor needs Caddy |
| Sites: service, static, PHP | Plesk | Static and PHP need Caddy, nginx or Apache |
| Services from Git, a Docker image or Compose file, a template or a static folder, on Docker or Podman, with domains through Caddy, nginx, Apache or Traefik on the server ([details](docs/usage.md#services-and-containers)) | Coolify, Dokploy | Linux only, runs as root |
| Deploy history and rollback | Coolify, Dokploy | Not implemented |
| Command palette and keyboard shortcuts | | Working |
| Databases | | Database and cache services, created from templates |
| Database manager ([details](docs/usage.md#database-manager)) | phpMyAdmin, Prisma Studio | Tables, rows and SQL for PostgreSQL, MariaDB and MySQL |
| First setup, login, users and roles ([details](docs/usage.md#first-setup-and-users)) | | Working |
| File browser ([details](docs/usage.md#file-browser)) | Plesk | Browse, code editor, upload, trash |
| Monitoring (CPU and RAM of the last hour, uptime, load) and system logs ([details](docs/usage.md#monitoring-and-logs)) | Plesk | Read-only, Linux only |
| Backups and snapshots | Copies of services and of the panel, with restore | Implemented |
| Terminal | Shell on the server or inside a service (xterm.js) | Implemented |
| Firewall | Ports of the server, with UFW | Implemented |
| Email | Sending only, with Postfix and DKIM, directly or through a relay | Implemented |
| Cron jobs | Commands on the server or inside a service, with history | Implemented |

## Stack

- **Server:** Go standard library, plus SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), pure Go) for users, sessions, services and categories, and `golang.org/x/crypto` for Argon2id password hashing. [`pgx`](https://github.com/jackc/pgx) and [`go-sql-driver/mysql`](https://github.com/go-sql-driver/mysql) for the database manager, [`coder/websocket`](https://github.com/coder/websocket) and [`creack/pty`](https://github.com/creack/pty) for the terminal, and [`lego`](https://github.com/go-acme/lego) for certificates validated through the DNS. Serves precompressed assets (Brotli, gzip) with SPA fallback.
- **Web:** React, TypeScript, Vite, Tailwind CSS; CodeMirror for the editor, xterm.js for the terminal.

## Install on a server

On Ubuntu or Debian with systemd (x86_64 or arm64):

```sh
curl -fsSLO https://raw.githubusercontent.com/seagullhq/roost-desk/main/install.sh
sudo sh install.sh
```

The script installs the build dependencies, downloads the sources, builds the panel and runs it as a service. Run it again to upgrade ([details](docs/usage.md#installation)).

> The panel runs as root and uses plain HTTP. Read [security](docs/security.md) and open it only from a trusted network.

## Quick start

You need Go, Node.js, [pnpm](https://pnpm.io/) and [Task](https://taskfile.dev/) ([versions](docs/development.md#requirements)).

```sh
task run        # build and start the panel on http://localhost:8080
```

On first start the server log shows the setup code that creates the administrator.

> The panel runs as root on a server and uses plain HTTP. Read [security](docs/security.md) and try it on a [test VM](docs/vm.md).

## Documentation

See [docs/](docs/README.md): usage, security, configuration, development, architecture, test VM and [known issues](docs/known-issues.md).
