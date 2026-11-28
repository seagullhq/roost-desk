# Using the panel

## First setup and users

On the first start there are no users, and the service writes a setup code to its log. Read it on the VM:

```sh
sudo journalctl -u roost-desk | grep 'setup code' | tail -1
```

Open the panel, enter the code and create the administrator. The code changes at every restart until the first user exists. Further users are managed in **Server Settings**; each user changes their own password in **My profile**, from the user menu.

After the administrator, the setup offers to install the main services: Docker or Podman, Caddy, and Git if it is missing. Each one is installed only when you choose it. Automatic installation works on Ubuntu and Debian. The step can be skipped: anything required that is still missing can be installed later from **Server Settings**.

| Role | Can do |
|---|---|
| `admin` | Everything, including adding and deleting users |
| `user` | See the dashboard, the service list, files, monitoring and installed software; change their own password. Service details and actions, logs, installations and users are for administrators |

These are users of the panel, not Linux users. They are stored in `/var/lib/roost-desk/roost-desk.db` (SQLite), which deploys don't touch. If every password is lost, deleting that file and restarting the service runs the setup again, but **everything in it is lost: users, sessions and the definitions of all services**. Their containers keep running without the panel knowing them. Back the file up first.

## Services and containers

> The service runs as **root**: read [security](security.md) first.

Services need Docker or Podman (with Compose) and **Caddy**, which is **required** to create or deploy any service. `git` is needed for services from a repository. While an engine or Caddy is missing, the pages show a short notice that links to **Server Settings**, where an administrator installs each one with `apt` (Ubuntu and Debian only). Each installation is separate: installing Docker or Podman does not install Caddy or Git.

**New service** opens a searchable catalog (your code, apps, databases), then a form with only the fields of that choice. The name is suggested from the repository, image or template; an empty port uses 3000 for Git and 80 for images.

### Pinned services

The dashboard shows only what you pinned, in the order you pinned it: first the categories, with all their services, then the single services. Use the pin button on a category header or on a row of the list of services; click it again to remove it. Pins are personal: every user, administrator or not, has their own. A line above the list reports failed services that are not on your dashboard.

### Sub-services

A service made of more containers, such as WordPress with its database, shows a **sub-services** button next to its name, in the list of services and on the dashboard. It opens one row for each container besides the main one, which the service row already represents: `app` for templates, the container that receives the domain for a Compose file (without a domain, all are listed). The status of the service follows the main container. Actions apply to the whole service. Sub-services appear after the first deploy.

### Categories

The API and the database call them `projects`.

Categories are folders for services, one level deep. Administrators create them from the list of services (**New category**), rename or delete them from their header, and move a service with the folder button on its row; a service can also be placed in a category while it is created. Services without a category are listed as **Uncategorized**.

A category is only a label: moving, renaming or deleting one never stops or deploys a service. Deleting a category keeps its services, which become uncategorized. Project names typed in earlier versions become categories automatically.

Every service is a Compose project named `rd-<name>`, with its files in `/var/lib/roost-desk/services/`.

| Type | What runs |
|---|---|
| Git | The repository is cloned and built from the `Dockerfile` in its root; the app gets the `PORT` variable |
| Docker image | One container from the image |
| Raw Compose | Your file; with a domain, the chosen service joins the shared `roost-desk` network |
| Template | Official images, with random passwords shown in the service page |
| Static site | Caddy serving a folder of the server, read-only |

A service with a domain publishes its web port on `127.0.0.1` only (ports 20000 to 29999). The server's Caddy forwards the domain to it on ports 80 and 443 and requests the certificates: the domain must resolve to the server and both ports must be reachable. Services without a domain publish nothing (a raw Compose file can). Other containers reach a service by the name `rd-<name>`. Services created by an earlier version keep their old name, which ends with the former environment (for example `rd-shop-production`).

roost-desk writes its routes to `/etc/caddy/roost-desk.caddy` and adds one `import` line to `/etc/caddy/Caddyfile`, keeping the rest of your configuration. A configuration that `caddy validate` rejects is rolled back.

Services created by an earlier version, which ran Caddy in a container, need a **Redeploy** to get their route.

A service can be edited from its page: domain, port and source. Name, type and template are fixed, so its data and passwords are kept. Saving deploys it again.

Deleting a service removes its containers **and its volumes**, so its data is lost.

Private repositories need an SSH key of the `root` user already accepted by the host.

**Server Settings** has three sections: **General** (resources, uptime and, for administrators, the details of the installation), **Software** and **Users** (administrators). **Software** lists what is installed (Docker, Podman, Caddy, Git), with versions and service states. Administrators get an **Install** button next to what is missing; once an engine is ready, the other one is not offered. The list is split into **Required** (one engine and Caddy, with how many are ready) and **Optional** (Git). Required software that is missing has an amber icon and label, and a highlighted **Install** button.

## File browser

The Files page is read-only and available to every user. By default it shows `/var/www` and `/srv`. To change the folders, put this line in `/etc/roost-desk.env` and restart the service:

```ini
# colon separated
ROOST_ROOTS=/var/www:/srv
```

The service runs as root, so the listed folders are readable in full by every panel user.

## Monitoring and logs

CPU and RAM are sampled every 10 seconds and kept in memory for one hour: a restart clears the history.

The log viewer reads the systemd journal with `journalctl` and is limited to administrators.
