# Development and testing with a VM

roost-desk is meant to manage a server, so anything that touches the system (services, packages, users, firewall) must run inside a virtual machine, never on your development machine.

Use whatever tool you already have: VirtualBox, VMware, Hyper-V, libvirt (GNOME Boxes, virt-manager), Incus, Multipass or Vagrant. The project only requires a VM that you can reach over SSH.

On your machine, `vm:deploy` needs [Task](https://taskfile.dev/) 3.47.0 or later (for the interactive prompt, enabled by `.taskrc.yml`) and the OpenSSH client (`ssh`, `scp`).

## VM requirements

1. A supported Linux distribution (see below), Ubuntu Server 26.04 LTS by default
2. OpenSSH server (key-based login recommended)
3. Passwordless `sudo`
4. Port 8080 reachable from your machine
5. A snapshot named `clean`, taken once the setup is done

If the VM is ARM (for example on Apple Silicon), change `GOARCH=amd64` to `GOARCH=arm64` in the `vm:deploy` task.

## Linux distributions

These are the distributions commonly recommended for a VPS. None of them has been tested with roost-desk yet.

| Distribution | Role in the project | Notes |
|---|---|---|
| Ubuntu Server LTS (26.04, 24.04) | Primary target | The usual default on VPS providers; use 26.04 unless you need to check 24.04 |
| Debian 13 | Secondary target | Stable and light on RAM, good for small servers; `apt` and systemd like Ubuntu. A minimal install may not include `sudo` |
| AlmaLinux, Rocky Linux | Later | For RHEL compatibility; `dnf`, SELinux (may block the service) and firewalld (open port 8080) |
| Fedora, Arch Linux | Not a target | Recent packages, less suited to long-lived servers |
| Alpine Linux | Not supported | No systemd, so `vm:deploy` does not work |

On firewalld systems, open the port inside the VM:

```sh
sudo firewall-cmd --permanent --add-port=8080/tcp
sudo firewall-cmd --reload
```

## Setup

### 1. Create the VM

Create it with your tool and install the distribution (Ubuntu Server 26.04 LTS by default), with the OpenSSH server.

Networking depends on the tool:

- **Bridged or host-reachable network** (the usual choice with Hyper-V, VMware, libvirt, Incus, Multipass): use the VM's IP address (`hostname -I` inside the VM).
- **NAT** (VirtualBox default): forward host port 2222 to guest port 22, and host port 8080 to guest port 8080.

### 2. Note the SSH address

You need your user in the VM and the VM address, for example `dev@192.168.1.50`. With the NAT forwarding above it is `dev@127.0.0.1`, port 2222. `task vm:deploy` asks for the address, so there is nothing to configure.

### 3. Install your SSH key

A key avoids typing the password at every `ssh` and `scp` step. Run `ssh-keygen` if you do not have one yet, then, with your own values:

```sh
ssh-copy-id -p 22 dev@192.168.1.50
```

Windows has no `ssh-copy-id`: append the content of your public key (`.pub` file) to `~/.ssh/authorized_keys` inside the VM.

### 4. Enable passwordless sudo

Inside the VM:

```sh
echo "$USER ALL=(ALL) NOPASSWD:ALL" | sudo tee /etc/sudoers.d/roost-dev
```

### 5. Take the snapshot

Take a snapshot named `clean` with your VM tool.

## Deploy

From the project root:

```sh
task vm:deploy                            # asks for user@ip
task vm:deploy VM_PORT=2222               # SSH on another port (NAT)
task vm:deploy VM=dev@192.168.1.50        # no prompt, for scripts
```

The task builds the web app and a Linux binary, copies them to the VM, installs [`roost-desk.service`](../roost-desk.service) and starts it. Then open `http://<VM-IP>:8080` (`http://localhost:8080` with NAT forwarding).

> **Warning:** the task deletes and replaces `/opt/roost-desk` and restarts the service on the target host. Point it only at disposable test machines, never at a production server.

### What `vm:deploy` does

| Step | Where it runs | What happens |
|---|---|---|
| 1 | Your machine | Installs the web dependencies and builds `web/dist`, with the precompressed files (skipped if nothing changed) |
| 2 | Your machine | Builds the `roost-desk` binary for Linux amd64, statically linked (`CGO_ENABLED=0`) |
| 3 | VM, over `ssh` | Empties the temporary folder `/tmp/rd` |
| 4 | Over `scp` | Copies the binary, `roost-desk.service` and `web/dist` to `/tmp/rd` |
| 5 | VM, over `ssh` with `sudo` | Stops the service if it is running |
| 6 | VM | Replaces `/opt/roost-desk` with the new files and sets their permissions |
| 7 | VM | Copies the service file to `/etc/systemd/system/` and reloads systemd |
| 8 | VM | Enables the service at boot and restarts it |

If a step fails, the task stops there. A failure after step 5 can leave the service stopped: fix the problem and run the task again.

The task does not create the VM, install packages in it, open firewall ports or take and restore snapshots.

To see the commands without running them:

```sh
task --dry vm:deploy VM=dev@192.168.1.50
```

Service logs:

```sh
ssh -p 22 dev@192.168.1.50 'sudo journalctl -u roost-desk -f'
```

## Example

A VM with user `dev` and address `192.168.1.50`, set up once as described above.

Find the address, inside the VM:

```console
$ whoami
dev
$ hostname -I
192.168.1.50
```

Deploy, on your machine. At the prompt, type `user@address` and press Enter:

```console
$ task vm:deploy
? Enter value for VM: > dev@192.168.1.50
```

Then open `http://192.168.1.50:8080`.

The same with VirtualBox in NAT mode (ports 2222 and 8080 forwarded): run the command below, answer `dev@127.0.0.1`, then open `http://localhost:8080`.

```console
$ task vm:deploy VM_PORT=2222
```

## First setup and users

On the first start there are no users, and the service writes a setup code to its log. Read it on the VM:

```sh
sudo journalctl -u roost-desk | grep 'setup code' | tail -1
```

Open the panel, enter the code and create the administrator. The code changes at every restart until the first user exists. Further users are managed in **Server Settings**.

| Role | Can do |
|---|---|
| `admin` | Everything, including adding and deleting users |
| `user` | Use the panel and change their own password |

These are users of the panel, not Linux users. They are stored in `/var/lib/roost-desk/roost-desk.db` (SQLite), which deploys don't touch. If every password is lost, delete that file and restart the service to run the setup again: **all users are removed**.

## File browser

The Files page is read-only and available to every user. By default it shows `/var/www` and `/srv`. To change the folders, put this line in `/etc/roost-desk.env` and restart the service:

```ini
# colon separated
ROOST_ROOTS=/var/www:/srv
```

The service runs as root, so the listed folders are readable in full by every panel user.

The panel uses plain HTTP, so passwords and the session cookie are not encrypted in transit. Use it on a trusted network or through an SSH tunnel (`ssh -L 8080:localhost:8080 dev@192.168.1.50`).

## Services and containers

> **Warning:** the service runs as **root**. A panel administrator can run any container, including one that reads or changes the whole machine, so an administrator password is equivalent to root access. The panel uses plain HTTP: keep port 8080 closed to the internet and reach it through an SSH tunnel. Use disposable test machines only.

If neither Docker nor Podman (with Compose) is available, the **Services** page offers to install one with `apt` (Ubuntu and Debian only), together with `git`. Likewise it offers to install **Caddy** on the server (from the distribution packages), which is **required** to create or deploy any service. Installing Docker or Podman from the panel installs Caddy too.

Every service is a Compose project named `rd-<name>-<environment>`, with its files in `/var/lib/roost-desk/services/`.

| Type | What runs |
|---|---|
| Git | The repository is cloned and built from the `Dockerfile` in its root; the app gets the `PORT` variable |
| Docker image | One container from the image |
| Raw Compose | Your file; with a domain, the chosen service joins the shared `roost-desk` network |
| Template | Official images, with random passwords shown in the service page |
| Static site | Caddy serving a folder of the server, read-only |

A service with a domain publishes its web port on `127.0.0.1` only (ports 20000 to 29999). The server's Caddy forwards the domain to it on ports 80 and 443 and requests the certificates: the domain must resolve to the server and both ports must be reachable. Services without a domain publish nothing (a raw Compose file can). Other containers reach a service by the name `rd-<name>-<environment>`.

roost-desk writes its routes to `/etc/caddy/roost-desk.caddy` and adds one `import` line to `/etc/caddy/Caddyfile`, keeping the rest of your configuration. A configuration that `caddy validate` rejects is rolled back.

Services created by an earlier version, which ran Caddy in a container, need a **Redeploy** to get their route.

A service can be edited from its page: project, domain, port and source. Name, environment, type and template are fixed, so its data and passwords are kept. Saving deploys it again.

Deleting a service removes its containers **and its volumes**, so its data is lost.

Private repositories need an SSH key of the `root` user already accepted by the host.

**Server Settings** lists what is installed (Docker, Podman, Caddy, Git), with versions and service states.

## Monitoring and logs

CPU and RAM are sampled every 10 seconds and kept in memory for one hour: a restart clears the history.

The log viewer reads the systemd journal with `journalctl` and is limited to administrators.

## Workflow

| What you change | Where you try it |
|---|---|
| UI | `task web:dev` on your machine |
| Go logic | `go test ./...` on your machine |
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
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o vm.test .
scp -P 22 vm.test dev@192.168.1.50:/tmp/
ssh -p 22 dev@192.168.1.50 'sudo ROOST_VM_TEST=1 /tmp/vm.test -test.v'
```

The `VAR=value command` form needs a POSIX shell; in PowerShell, set the variables with `$env:NAME="value"` first.

## Privileges

The service runs as `root` to manage the container engine. Everything that executes commands is limited to panel administrators. Moving the privileged work to a separate agent, apart from the web server, is still the safer design.
