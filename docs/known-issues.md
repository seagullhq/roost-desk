# Known issues

From a code review of 28 November 2026. "Reproduced" means a test showed it; the others come from reading the code and need confirmation before or while fixing.

## Bugs

| Priority | Problem | Where | Fix idea |
|---|---|---|---|
| High | Deleting a service and creating the same name before the deletion ends removes the new service's files (reproduced) | `internal/services/services.go` | Refuse creation while the id is busy |
| High | A domain that Caddy rejects is saved anyway and blocks every later proxy update (rejection reproduced) | `internal/services` | Validate routes before saving; skip the offending one |
| High | A restart during an installation or deploy kills it silently; an interrupted `apt` needs manual repair | `cmd/roost-desk`, `engine`, `services` | Graceful shutdown, mark jobs as interrupted |
| High | A stopped engine looks not installed, so a second one can be installed over it | `internal/engine` | Check the version command, report "not ready" |
| High | One failed poll shows "Service not found" and discards Domains edits | `web/src/lib/use-api.ts` | Keep the last data on errors |
| High | Fixed element ids give confirmation dialogs the wrong accessible description | `web/src/components/ui/confirm-dialog.tsx` | `useId` |
| Medium | Command timeouts don't end commands whose children keep the output open (reproduced) | `internal/engine` | `cmd.WaitDelay` |
| Medium | Password checks run one at a time and the breach lookup holds the same lock, so logins can stall | `internal/auth` | Bounded queue; look up outside the lock |
| Medium | The breach check is skipped if the client disconnects (reproduced) | `internal/auth/auth.go` | `context.WithoutCancel` |
| Medium | "Redeploy" doesn't pull newer images | `internal/services` | `compose pull` |
| Medium | Engine errors show services as "stopped"; later actions clear a failed deploy | `internal/services` | "Unknown" state; clear only on deploy |
| Medium | A fresh server with automatic updates running makes installation fail on the `apt` lock | `internal/engine` | `DPkg::Lock::Timeout` |
| Medium | The login button can stay disabled if the session cookie is not kept | `web/src/app/auth-gate.tsx` | Reset and show a message |
| Medium | The command palette offers service actions to non-administrators and confirms differently from the pages | `web/src/app/app-layout.tsx` | One shared definition of the actions |
| Medium | Notifications have no list; failed items in the feed are always dated "now" | `app-layout.tsx`, `pages/dashboard.tsx` | Store events with their time |
| Low | Whole `deploy.log` is read into memory | `internal/services` | Read the tail |
| Low | No body read timeout | `cmd/roost-desk` | `ReadTimeout` |
| Low | A commented `import` line in the Caddyfile counts as present (reproduced) | `internal/services/proxy.go` | Compare whole lines |
| Low | Caddy installation removes the old proxy container before `apt` succeeds | `internal/engine` | Remove it afterwards |
| Low | The engine isn't stored per service; deleting can leave volumes behind | `internal/services` | Store it; check volumes |
| Low | Non-administrators can download every file in the listed folders and see repository URLs | `internal/files`, `services` | Restrict downloads; reject query strings in URLs |
| Low | Password forms allow double submission; failed logout and 401 on file preview aren't handled | `web/src` | Busy state, error messages |
| Low | Database errors look like "not logged in" | `internal/auth` | Answer 500 |
| Low | `vm:deploy` uses a fixed temporary folder | `Taskfile.yml` | `mktemp -d` |
| Low | `pnpm lint` reports 10 warnings | `web/src` | — |

## Missing

- HTTPS for the panel, and the client address behind a reverse proxy
- Database backup and versioned migrations
- Continuous integration
- Releases, version number, production install and upgrade
- Applying the Domains page to Caddy; backups and server settings
- Integration tests in a VM
- A license, `SECURITY.md`, `CONTRIBUTING.md`
- Privilege separation: the whole server runs as `root`
