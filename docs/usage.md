# Using the panel

## Installation

On an Ubuntu or Debian server with systemd (x86_64 or arm64), copy `install.sh` to the server and run:

```sh
sudo sh install.sh
```

The script installs the needed packages with `apt`, downloads the sources, Go, Node.js and pnpm into `/var/cache/roost-desk-build`, builds the panel and installs it. The Go and Node.js of the system are not touched. It takes the `main` branch; for another branch or tag run `sudo ROOST_REF=<branch> sh install.sh`.

In a source checkout the script builds that checkout instead. To install without building, run `sudo sh install.sh <path to the binary>`, or keep `install.sh` and a `roost-desk` binary in one folder outside a checkout.

Run it again to upgrade: the data stays, and the previous binary comes back if the new one does not start.

## First setup and users

On the first start there are no users, and the service writes a setup code to its log. Read it on the VM:

```sh
sudo journalctl -u roost-desk | grep 'setup code' | tail -1
```

Open the panel, enter the code and create the administrator. The code changes at every restart until the first user exists. Further users are managed in **Server Settings**; each user changes their own password in **My profile**, from the user menu.

After the administrator, the setup offers to install the main services: Docker or Podman, a web server (Caddy, nginx, Apache or Traefik), and Git if it is missing. Each one is installed only when you choose it. Automatic installation works on Ubuntu and Debian. The step can be skipped: anything required that is still missing can be installed later from **Server Settings**.

| Role | Can do |
|---|---|
| `admin` | Everything, including adding and deleting users |
| `user` | See the dashboard, the service list, files, monitoring and installed software; change their own password. Service details and actions, logs, installations and users are for administrators |

These are users of the panel, not Linux users. They are stored in `/var/lib/roost-desk/roost-desk.db` (SQLite), which deploys don't touch. If every password is lost, deleting that file and restarting the service runs the setup again, but **everything in it is lost: users, sessions and the definitions of all services**. Their containers keep running without the panel knowing them. Back the file up first.

## Services and containers

> The service runs as **root**: read [security](security.md) first.

Services need Docker or Podman (with Compose) and a [web server](#web-server), which is **required** to create or deploy any service. `git` is needed for services from a repository. While an engine or web server is missing, the pages show a short notice that links to **Server Settings**, where an administrator installs each one with `apt` (Ubuntu and Debian only). Each installation is separate: installing Docker or Podman does not install a web server or Git.

**New service** opens a searchable catalog (your code, apps, databases), then a form with only the fields of that choice. The name is suggested from the repository, image or template; an empty port uses 3000 for Git and 80 for images.

### Pinned services

The dashboard shows only what you pinned, in the order you pinned it: first the categories, with all their services, then the single services. Use the pin button on a category header or on a row of the list of services; click it again to remove it. Pins are personal: every user, administrator or not, has their own. A line above the list reports failed services that are not on your dashboard.

### Sub-services

A service made of more containers, such as WordPress with its database, shows a **sub-services** button next to its name, in the list of services and on the dashboard. It opens one row for each container besides the main one, which the service row already represents. The status of the service follows the main container. Actions apply to the whole service. Sub-services appear after the first deploy.

For templates the main container is `app`. A Compose file doesn't say which one it is: the panel takes the container that receives the domain, otherwise it guesses (databases, workers and proxies are set aside, then the name of the service, `app`, `web`, `server`, `frontend`). When in doubt none is chosen and all containers are listed. Change it with **Set as main** on a sub-service, or **Main service** on the page of the service; nothing is deployed again.

### Databases

**Database** lists the services that are a database and, under **Inside services**, the database servers that run within another one, such as MariaDB for WordPress or the Postgres of a Compose file. They are recognised by the name of their image, after the first deploy; actions are on the service they belong to.

### Database manager

The database button on the row of a database, also when it is a sub-service, or **Database manager** on the **Database** page, opens a separate page at `/db`, in a new tab, for PostgreSQL, MariaDB and MySQL containers of the services. It needs the panel session of an administrator, then a user and password **of the database**: what you can read and change is decided by that user. Passwords of templates are on the page of the service; WordPress and Ghost use the user `app`.

- Tables and views on the left; their rows 50 at a time, with sorting by column and filters.
- Open a row to see it whole, change or delete it, or add one with **New row**. Rows are changed only in tables with a primary key, and a save is refused if the value changed meanwhile.
- **SQL** runs one statement (**Ctrl+Enter**). Without **Allow changes** it runs read-only and is rolled back; this protects against mistakes, while the real limit is the database user. Results stop at 500 rows, long values at 64 KB, queries after 30 seconds. **Cancel** stops waiting; MariaDB and MySQL may still finish the statement.
- The session ends after 30 minutes without use or when the panel restarts. The password stays in the memory of the panel; sign ins, queries and row changes are logged without their values.

The panel connects to the address of the container, so the database checks the password. A database that accepts any password is refused. Redis, MongoDB, import, export and structure editing are not available: use SQL.

### Categories

The API and the database call them `projects`.

Categories are folders for services, one level deep. Administrators create them from the list of services (**New category**), rename or delete them from their header, and move a service with the folder button on its row; a service can also be placed in a category while it is created. Services without a category are listed as **Uncategorized**.

A category is only a label: moving, renaming or deleting one never stops or deploys a service. Deleting a category keeps its services, which become uncategorized. Project names typed in earlier versions become categories automatically.

Every service is a Compose project named `rd-<name>`, with its files in `/var/lib/roost-desk/services/`.

| Type | What runs |
|---|---|
| Git | The repository is cloned, then built from what it holds, chosen at each deploy: a `Dockerfile` (it wins), else a Compose file (checked first: no privileged mode, host network, devices, extra capabilities, or mounts outside the repository), else a Node.js project (`package.json`): dependencies from the lockfile without install scripts, `npm run build` if present, then the start script, `main`, or `index.js`, as user `node`, with 1 GB of memory and 512 processes. The Node.js version comes from `.nvmrc`, then `engines.node`, then defaults to 26. Variables `NEXT_PUBLIC_*` also reach the build, as build arguments. A **persistent folder** (such as `/app/storage`) is kept in a named volume across deploys. A Prisma project runs `npx prisma migrate deploy` before it starts, unless a command before start is set. |
| Docker image | One container from the image |
| Raw Compose | Your file; with a domain, the chosen service joins the shared `roost-desk` network |
| Template | Official images, with random passwords shown in the service page |
| Static site | Caddy serving a folder of the server, read-only |

A service with a domain publishes its web port on `127.0.0.1` only (ports 20000 to 29999). The server's web server forwards the domain to it on ports 80 and 443 and requests the certificates: the domain must resolve to the server and both ports must be reachable. More domains and their options are on the [Domains & SSL page](domains.md). Services without a domain publish nothing (a raw Compose file can). Other containers reach a service by the name `rd-<name>`. Services created by an earlier version keep their old name, which ends with the former environment (for example `rd-shop-production`).

With Caddy, roost-desk writes its routes to `/etc/caddy/roost-desk.caddy` and adds one `import` line to `/etc/caddy/Caddyfile`, keeping the rest of your configuration. A configuration that `caddy validate` rejects is rolled back.

Services created by an earlier version, which ran Caddy in a container, need a **Redeploy** to get their route.

A service can be edited from its page: domain, port and source. Name, type and template are fixed, so its data and passwords are kept. Saving deploys it again.

Deleting a service removes its containers **and its volumes**, so its data is lost.

For a Git service, choose **Build with**: a Dockerfile (default `Dockerfile`; the build context is always the repository root) or a Docker Compose file (default `docker-compose.yml`). With a domain, a Compose file also needs the service that receives it. A Compose file of a repository has full control of the server, so deploy only repositories you trust. Every deploy replaces the repository folder: data in relative bind mounts such as `./data` is **lost**, so keep data in named volumes.

Docker image, Raw Compose and Git services accept **environment variables**, one `NAME=value` per line. For a single container they are passed as written. For a Compose file they are saved as `.env` next to it (replacing the one of the repository): reference them as `${NAME}` or with `env_file: .env`, and Compose rules for quotes and `$` apply. They are not available while an image is built. Only administrators can read them; they are stored unencrypted on the server.

After the first clone, **Edit** shows the Dockerfile or Compose file of a Git service (text up to 64 KB). **Edit file** asks for confirmation: your version is stored on the server and replaces the repository's file at every deploy, until you choose **Use the repository version** and save. Changing repository, branch, build type or file path also drops it. The file must still exist in the repository.

The page of a Compose service (written in the panel or from a repository) lets administrators upload files and use them as `./files/<name>`; redeploy after changing them. For a repository, every deploy copies them into `files/` next to its Compose file, replacing files with the same name: what containers write there is **lost**. Deleting the service deletes the uploads. Files have no size limit unless an administrator sets **Maximum upload size** in **Server Settings**, **General** (0: no limit).

Private repositories need an SSH key of the `root` user already accepted by the host.

**Server Settings** has three sections: **General** (resources, uptime and, for administrators, the details of the installation), **Software** and **Users** (administrators). **Software** lists what is installed (Docker, Podman, Caddy, nginx, Apache, Traefik, Postfix, UFW, Git), with versions and service states. Administrators get an **Install** button next to what is missing; once an engine is ready, the other one is not offered. The list is split into **Required** (one engine and one web server, with how many are ready) and **Optional** (Postfix, UFW, Git). Required software that is missing has an amber icon and label, and a highlighted **Install** button.

## Backups and snapshots

The **Backups & Snapshots** page is for administrators.

| | Contains | Where |
|---|---|---|
| Snapshot | One service: configuration, variables, passwords, uploads and named volumes | On the server only |
| Backup | Every service, plus users, categories, pins, settings, schedules, cron jobs, domains and certificates | On the server; can be downloaded as `.tar` and uploaded |

- Each running service is **stopped** while it is copied or restored, then started again. If the panel is restarted meanwhile, start the service by hand.
- A restore **replaces** the current data and can't be undone. Restoring a backup also logs everyone out. Services created after the backup are kept.
- Not included: bind mounts (also the folder of a static site), external and anonymous volumes, images, and the Caddy configuration you wrote yourself. Volumes with another driver or a `device` option make the operation fail.
- A backup also copies the certificates and ACME accounts that exist: `/etc/letsencrypt`, Traefik's `acme.json`, the data of Caddy and the certificates of the panel. A restore writes them over the current files.
- Archives are in `/var/lib/roost-desk/backups/`, **not encrypted**, with passwords and private keys inside. They use disk space until deleted.
- On a new server: create a temporary administrator, install the required software, upload the backup and restore it.
- `tar` is required. For each copy and schedule choose the compression: **zstd** (default; the server needs the `zstd` package), **gzip** or none. The downloaded `.tar` holds the archives compressed that way.

**Schedules** create snapshots or backups every few hours, daily, weekly, monthly or with a cron expression (`minute hour day month weekday`), in the time zone chosen in **Server Settings**, **General** (default: that of the server; the clock of the server is not changed). Each one can be paused, and keeps the last N copies it made (0: all); copies made by hand or uploaded are never deleted. Only one operation runs at a time: the others wait. Runs missed while the panel was off happen once when it starts. Scheduled runs stop services like manual ones. Restored schedules continue from their next time.

## Cron jobs

The **Cron jobs** page is for administrators. A job is a command run with `sh`, either on the server **as root** or inside a running container of a service or of one of its sub-services (which needs `sh`); sub-services are listed after the first deploy. Choose an interval, a daily, weekly or monthly time, or a cron expression; times follow the time zone of the panel. Jobs can be paused, edited and run immediately. The last 20 runs are kept with the end of their output (32 KB), stored unencrypted.

- The panel runs the jobs itself: the system crontab is not read or changed.
- A job never runs twice at the same time. A run that can't start is recorded as failed. Runs missed while the panel was off are skipped.
- On the server, the time limit stops the command. Inside a container, the process may continue after it.
- Jobs of a deleted service are deleted. Backups include the jobs, not their history.

## Notifications

The bell lists the outcomes of service operations (deploy, start, stop, restart, delete), backups, snapshots, restores and cron jobs, for administrators. Each user has their own unread count; **Clear all** empties the list for everyone. The last 200 are kept. For cron jobs only failures, manual runs and the first success after a failure are listed. Failures can also be sent by [email](#email).

## Terminal

The **Terminal** page gives administrators a shell, after their password is entered again: on the server **as root**, or inside a running service or sub-service. It closes after 15 minutes without input, on logout, or when the page is left. At most 10 are open at once. Openings are written to the service log; what is typed is not recorded. The server runs it only on Linux. A reverse proxy in front of the panel must allow WebSocket connections.

The page of a service has the same terminal, for its containers only.

## Web server

The domains of the services go through **Caddy, nginx, Apache or Traefik**: install them from **Server Settings**, **Software**. Several can be installed and one is used at a time: a second one is installed stopped, and **Use this** switches to it. The switch stops and disables the others, writes the routes of the services and starts the chosen one; if it fails, the previous one takes over again, and a notification reports the result. Only the routes of roost-desk move: sites you configured yourself in another web server stop answering.

| | HTTPS | Configuration written by roost-desk |
|---|---|---|
| Caddy | Automatic | `/etc/caddy/roost-desk.caddy`, imported by the Caddyfile |
| nginx | certbot | `/etc/nginx/conf.d/roost-desk.conf` |
| Apache | certbot | `/etc/apache2/sites-enabled/zz-roost-desk.conf` |
| Traefik | Automatic, with the certificate email | `/etc/traefik/traefik.yml`, `/etc/traefik/dynamic/roost-desk.yml` |

For nginx and Apache, set the **Certificate email** in **Server Settings**, **General** (this accepts the Let's Encrypt terms). certbot then requests a certificate for each domain, with challenges served from `/var/www/roost-desk-acme`; the domain must point to the server and port 80 must be reachable. A domain without a certificate stays on **HTTP** and a notification explains why; the request is repeated at the next deploy or domain change, and with **Retry certificate** on the Domains & SSL page. Let's Encrypt limits failed attempts. Renewal is done by the timer of the certbot package. Automatic installation is for Ubuntu and Debian. After changing web server by hand, redeploy a service with a domain to write all the routes again.

## Firewall

Open **Firewall** (administrators) to manage the ports of the server with **UFW**. Install it from **Server Settings**, **Software**; it stays disabled until you enable it.

- Enabling opens the ports of SSH (read from `sshd -T`), of the panel, 80 and 443, and refuses every other incoming connection. Confirm within 90 seconds, after checking that a new SSH session opens: otherwise a systemd timer disables the firewall again. A reboot before the confirmation loses the timer and keeps the firewall on.
- Rules allow, deny or limit a port or a range, from anywhere or from an address or subnet. The panel refuses to deny the ports of SSH and of the panel, or to remove the last rule that opens them to everybody; do that from a terminal if you restrict them to some addresses.
- **Listening ports** shows what is waiting for connections on the server.
- **Ports published by Docker ignore UFW.** Don't publish a port that must stay private, or bind it to `127.0.0.1`.
- Containers reaching the server itself are filtered too: if the services send mail through Postfix, allow port 25 from their subnet. With Podman, check that the services still resolve each other.
- **Firewalls of the system** shows UFW, firewalld, nftables and iptables, whether they are installed and active. Only UFW is managed; with `firewalld` running, it is not enabled. Firewalls of the hosting provider are not detected.

## Theme

The button in the top bar switches between the theme of the system, light and dark. The choice is saved in the browser.

## Panel port

**Server Settings**, **General**, **Panel port** (administrators) moves the panel to a port from 1024 to 65535; SSH ports and ports browsers refuse are rejected.

1. The panel also answers on the new port, and with UFW that port is opened to everybody.
2. The browser is taken to the new port: confirm there within 3 minutes. If the page does not load, go back to the old address. Otherwise the new port is closed again.
3. After the confirmation the old port stops answering, and the UFW rules opening it to everybody are removed. Rules for some addresses only are kept.

Other firewalls, the firewall of the provider, SSH tunnels and reverse proxies are not changed. A restored backup keeps the port of the server. If the saved port can't be used, set `ROOST_PORT=8080` in `/etc/roost-desk.env`, open it in the firewall and restart the service.

## Email

The panel only **sends** mail: it creates no mailboxes and receives nothing. Open **Email** (administrators) and choose how to send:

| Send with | Needs |
|---|---|
| Postfix, on this server | Postfix installed from **Server Settings**, **Software** (Ubuntu and Debian: `postfix` and `opendkim`) |
| SMTP server | Host, port, user and password; encryption is required (STARTTLS, or TLS on port 465) |
| Resend | An API key and a sender domain verified in Resend; messages go through its HTTPS API |

DNS records, checks, queue and sending from the services are only for Postfix:

- Enter domain and sender, and choose a **relay** (host, port, user, password; the connection must be encrypted, port 465 uses TLS from the start) or **direct** delivery, which needs outgoing port 25 and a reverse DNS name.
- **Save and apply** changes `/etc/postfix/main.cf` with `postconf` and replaces `/etc/opendkim.conf` (the original is saved next to it). Do not use it on a server whose Postfix already does other work.
- Create the **DNS records** shown, then **Check now**. The check connects to a public mail server to test port 25.
- **Let the services send mail** lets every container of the `roost-desk` network send through the gateway address shown, without a password. Postfix then listens on every address and refuses all other clients: close port 25 in your firewall too. A raw Compose service without a domain is not on that network.
- **Send failures to** receives by mail every failed operation listed in the notifications.
- The relay password is stored unencrypted, in the database and in a file readable by root; the DKIM key is in the database, so backups include both. After restoring a backup, save the page again.

## File browser

The Files page is available to every user, who can read **and change** the files of the listed folders; roles and permissions are not implemented yet. The service runs as root, so file permissions on the server don't restrict anyone.

By default it shows `/var/www` and `/srv`. Administrators add or remove other folders in **Server Settings** (**File browser folders**), confirming with their password. System folders (`/etc`, `/root`, `/usr`, `/var/lib` and so on), the data of the panel and any folder that contains one of them are refused. The folders of `ROOST_ROOTS` are fixed there; change them in `/etc/roost-desk.env` and restart the service:

```ini
# colon separated
ROOST_ROOTS=/var/www:/srv
```

Administrators also see, with Docker or Podman, one row for each service with files in named volumes; the **Files** button of a service (in the list, the dashboard and its page) leads there. These volumes can hold passwords and other private data, so other users can't see or open them. Bind mounts are not listed.

**Database data is never shown**, because changing it while the database runs corrupts it: use **Backups** or the terminal of the container. It is recognised for the templates, and for other services by the files inside the volume (PostgreSQL, MariaDB, MySQL, Redis and alike, MongoDB, ClickHouse, InfluxDB 1 and 2, Elasticsearch, OpenSearch, CouchDB, Cassandra, Neo4j, Meilisearch, Qdrant, RabbitMQ, etcd, CockroachDB). A volume without any file stays hidden until something writes one.

**SQLite files** in any listed folder appear as locked: they can't be opened, downloaded, changed, renamed or deleted, nor can a folder that contains one (or with more than 100,000 entries, which isn't checked). They are recognised by their content, or by the extension `.db`, `.sqlite`, `.sqlite3`, `.db3` and its journals, so other files with those names are locked too. Not recognised: a database engine not listed above, and encrypted SQLite files with another extension.

- **Browse:** choose a folder from the menu or the path above the list, sort by name, size or date, filter the names of the open folder. Files starting with a dot are hidden until you ask for them.
- **Preview:** a text file (UTF-8, up to 1 MB) opens beside the list. **Edit** opens it in the editor.
- **Editor:** a tree of the folders, up to 20 files open in tabs, syntax colors for the common web and configuration languages, line numbers, find and replace (**Ctrl+F**), undo, and **Save** or **Ctrl+S**. **Esc** then **Tab** moves the focus out of the text. Text that isn't saved stays while you use other pages or sign in again, and the browser asks before closing or reloading; it is kept in memory only, so a reload discards it. If the file changed on the server meanwhile, you choose whether to overwrite it or reload it. Line endings are preserved; a file that mixes them opens read-only. A file with several names (hard links) can't be saved. There is no search across files and no history of versions.
- **Upload:** use **Upload** or drop files on the list, up to 1 GB each. An existing file is replaced only after you agree. Folders can't be uploaded.
- **New folder, rename:** inside the open folder. Moving, copying, archives and permissions are not available.
- **Trash:** deleting moves the item to `.roost-trash` inside its listed folder, readable only by root. Restore it or delete it for good from **Trash**. The trash is never emptied automatically and uses disk space.

New files belong to the owner of the folder; a replaced file keeps its owner, permissions (without setuid and setgid), access lists and other extended attributes. Saving through a symbolic link changes the file it points to. The folder of the panel's own program is never shown. `.ssh` folders are never shown. Reads and changes are written to the log of the service with the user name.

## Monitoring and logs

CPU and RAM are sampled every 10 seconds and kept in memory for one hour: a restart clears the history.

The log viewer reads the systemd journal with `journalctl` and is limited to administrators.
