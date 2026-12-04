# Configuration

On the server, put variables in `/etc/roost-desk.env` and restart the service.

| Variable | Default | Meaning |
|---|---|---|
| `ROOST_DATA` | `$STATE_DIRECTORY` (set by systemd), else `data` | Folder of the database and the service files |
| `ROOST_ROOTS` | `/var/www:/srv` | Fixed folders of the file browser, colon separated, absolute paths; administrators add others in Server Settings |
| `ROOST_BREACH_CHECK` | on | `off` disables the check of new passwords against Have I Been Pwned |
| `ROOST_PORT` | the port saved in Server Settings, else 8080 | Port of the panel. It wins over the saved one, which can't be changed while it is set |

| Path on the server | Content |
|---|---|
| `/opt/roost-desk/` | The binary |
| `/var/lib/roost-desk/roost-desk.db` | Users, sessions, settings, service definitions and their secrets, DNS tokens, email passwords and the DKIM key |
| `/var/lib/roost-desk/services/` | Compose files, sources and logs of the services |
| `/var/lib/roost-desk/backups/` | Backups and snapshots |
| `/var/lib/roost-desk-certificates/` | Uploaded and DNS certificates, their keys and the ACME accounts of the panel (the data folder followed by `-certificates`) |
| `/etc/caddy/roost-desk.caddy` | Routes written by the panel for Caddy |
| `/etc/caddy/Caddyfile` | The panel adds the `import` of its routes and the certificate options |
| `/etc/nginx/conf.d/roost-desk.conf` | Routes for nginx |
| `/etc/apache2/sites-enabled/zz-roost-desk.conf` | Routes for Apache; the panel also enables the modules they need (`a2enmod`) |
| `/var/www/roost-desk-acme/` | Certificate challenges of nginx and Apache |
| `/etc/traefik/` | `traefik.yml` and `dynamic/roost-desk.yml`, written by the panel, and the certificates of Traefik (`acme.json`) |
| `/usr/local/bin/traefik`, `/etc/systemd/system/traefik.service` | Traefik installed by the panel; the downloaded files stay in `/var/tmp/` |
| `/etc/postfix/main.cf` | Changed with `postconf` |
| `/etc/postfix/roost-desk-relay` | Relay password for Postfix |
| `/etc/opendkim.conf`, `/etc/opendkim/keys/roost-desk/` | DKIM configuration (the original is saved as `opendkim.conf.roost-desk-backup`) and key |
| `/etc/letsencrypt/`, `/var/lib/caddy/.local/share/caddy/` | Certificates of certbot and Caddy; restoring a backup writes them |
| `.roost-trash/` in a listed folder | Trash of the file browser |
| `/etc/roost-desk.env` | Optional settings, written by you |

The database, services and backups are in the `ROOST_DATA` folder, and the certificates of the panel beside it. The file browser also changes the files of its listed folders and of service volumes, and a restore writes the volumes. The panel changes packages, system services and UFW rules through `apt`, `systemctl` and `ufw`. Cron jobs and the terminal can write anywhere.

| Port | Use |
|---|---|
| 8080 | The panel (HTTP); changeable in Server Settings or with `ROOST_PORT` |
| 80, 443 | The web server in use (Caddy, nginx, Apache or Traefik), for services with a domain |
| 20000–29999 | Published on `127.0.0.1` only; the web server in use forwards the domains to them |
| 25 | Postfix: loopback only, or every address when the services send mail through it |

With Podman and UFW the panel adds, for the bridge of each container network, `ufw route allow in on podman0` and `ufw allow in on podman0 to any port 53`, at each deploy and when the firewall is enabled from the panel. Without them containers and builds have no network (`EAI_AGAIN`) and containers can't resolve each other. With these rules containers can reach whatever the server can reach, including its local network and a cloud metadata address. A network created outside the panel gets its rules at the next deploy.
