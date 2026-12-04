# Known issues

From a code review of 28 November 2026. "Reproduced" means a test showed it; the others come from reading the code and need confirmation before or while fixing.

## Bugs

| Priority | Problem | Where | Fix idea |
|---|---|---|---|
| Low | Traefik routes can't be checked before saving, so a rejected one is saved and only logged | `internal/services/traefik.go` | Check `journalctl -u traefik` |
| High | A restart during an installation or deploy kills it silently; an interrupted `apt` needs manual repair | `cmd/roost-desk`, `engine`, `services` | Graceful shutdown, mark jobs as interrupted |
| High | A stopped engine looks not installed, so a second one can be installed over it | `internal/engine` | Check the version command, report "not ready" |
| High | One failed poll shows "Service not found" | `web/src/lib/use-api.ts` | Keep the last data on errors |
| Medium | Password checks run one at a time and the breach lookup holds the same lock, so logins can stall | `internal/auth` | Bounded queue; look up outside the lock |
| Medium | The breach check is skipped if the client disconnects (reproduced) | `internal/auth/auth.go` | `context.WithoutCancel` |
| Medium | "Redeploy" doesn't pull newer images | `internal/services` | `compose pull` |
| Medium | Engine errors show services as "stopped"; later actions clear a failed deploy | `internal/services` | "Unknown" state; clear only on deploy |
| Medium | A fresh server with automatic updates running makes installation fail on the `apt` lock | `internal/engine` | `DPkg::Lock::Timeout` |
| Medium | The login button can stay disabled if the session cookie is not kept | `web/src/app/auth-gate.tsx` | Reset and show a message |
| Medium | The command palette offers service actions to non-administrators and confirms differently from the pages | `web/src/app/app-layout.tsx` | One shared definition of the actions |
| Medium | Failed items in the dashboard feed are always dated "now" | `pages/dashboard.tsx` | Use the stored notifications |
| Low | Whole `deploy.log` is read into memory | `internal/services` | Read the tail |
| Low | No body read timeout | `cmd/roost-desk` | `ReadTimeout` |
| Low | A commented `import` line in the Caddyfile counts as present (reproduced) | `internal/services/proxy.go` | Compare whole lines |
| Low | Web server installation removes the old proxy container before `apt` succeeds | `internal/engine` | Remove it afterwards |
| Low | The engine isn't stored per service; deleting can leave volumes behind | `internal/services` | Store it; check volumes |
| High | Every user can read and change all files of the file browser as root | `internal/files` | Roles and permissions |
| Low | Non-administrators see repository URLs | `services` | Reject query strings in URLs |
| Low | Password forms allow double submission; failed logout isn't handled | `web/src` | Busy state, error messages |
| Low | Database errors look like "not logged in" | `internal/auth` | Answer 500 |
| Low | `vm:deploy` uses a fixed temporary folder | `Taskfile.yml` | `mktemp -d` |
| Low | `pnpm lint` reports 30 warnings | `web/src` | — |

## Missing

- HTTPS for the panel, and the client address behind a reverse proxy
- Versioned database migrations
- Continuous integration
- Releases, version number, production install and upgrade
- DNS providers other than Cloudflare for DNS certificates
- Remote backups
- Integration tests in a VM
- A license, `SECURITY.md`, `CONTRIBUTING.md`
- Privilege separation: the whole server runs as `root`
