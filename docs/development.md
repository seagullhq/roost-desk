# Development

## Requirements

- Go, version in `go.mod`
- Node.js (`^22.22.2`, `^24.15.0` or 26 and later, required by the test environment) and [pnpm](https://pnpm.io/)
- [Task](https://taskfile.dev/)

## Commands

```sh
task run        # build everything and start the server on http://localhost:8080
task web:dev    # Vite dev server; start the API too: go run ./cmd/roost-desk
task test       # go vet, go test, web tests and lint
task web:test   # web tests only
task build      # build the roost-desk binary
task clean      # remove build output
```

> Run locally, the panel is a real panel: as `root` on Linux it can install packages, change the configuration of web servers, Postfix and the firewall, request and delete certificates, manage containers and system services, run commands and edit files. Try system features in a [test VM](vm.md).

Go commands work without a web build: by default the server reads `web/dist` from the working directory (run it from the project root; without a build the API works and pages answer 404).

With `-tags embed` the web app goes inside the binary and `web/dist` must exist, otherwise the build fails with `pattern dist: no matching files found`. `task build` and `task vm:deploy` build the web app and use the tag. A release built without it has no interface.

## Workflow

| What you change | Where you try it |
|---|---|
| UI | `task web:dev` on your machine |
| Go logic | `task test` on your machine |
| System commands | `task vm:deploy` |
| Installation from scratch | Restore the `clean` snapshot, then deploy |

Restoring the snapshot is done in your VM tool; it is the only step that is not automated.

## Integration tests

There are none yet. Tests that change the system must skip unless they run inside the VM:

```go
func TestCaddyReload(t *testing.T) {
	if os.Getenv("ROOST_VM_TEST") != "1" {
		t.Skip("runs only inside the test VM")
	}
	// ...
}
```

Compile on your machine, run in the VM:

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o vm.test ./internal/services
scp -P 22 vm.test dev@192.168.1.50:/tmp/
ssh -p 22 dev@192.168.1.50 'sudo ROOST_VM_TEST=1 /tmp/vm.test -test.v'
```

The `VAR=value command` form needs a POSIX shell; in PowerShell, set the variables with `$env:NAME="value"` first.
