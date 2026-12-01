# Configuration

On the server, put variables in `/etc/roost-desk.env` and restart the service.

| Variable | Default | Meaning |
|---|---|---|
| `ROOST_DATA` | `$STATE_DIRECTORY` (set by systemd), else `data` | Folder of the database and the service files |
| `ROOST_ROOTS` | `/var/www:/srv` | Fixed folders of the file browser, colon separated, absolute paths; administrators add others in Server Settings |
| `ROOST_BREACH_CHECK` | on | `off` disables the check of new passwords against Have I Been Pwned |

| Path on the server | Content |
|---|---|
| `/opt/roost-desk/` | The binary |
| `/var/lib/roost-desk/roost-desk.db` | Users, sessions, service definitions and their secrets |
| `/var/lib/roost-desk/services/` | Compose files, sources and logs of the services |
| `/var/lib/roost-desk-certificates/` | Uploaded and DNS certificates, their keys and the ACME accounts of the panel (the data folder followed by `-certificates`) |
| `/etc/caddy/roost-desk.caddy` | Routes written by the panel |
| `/etc/traefik/` | Traefik configuration and certificates (`acme.json`) written by the panel, when Traefik is the web server |
| `/etc/roost-desk.env` | Optional settings |

| Port | Use |
|---|---|
| 8080 | The panel (HTTP); changeable in Server Settings or with `ROOST_PORT` |
| 80, 443 | The web server in use (Caddy, nginx, Apache or Traefik), for services with a domain |
| 20000–29999 | Loopback only, between Caddy and the containers |

With Podman and UFW the panel adds, for the bridge of each container network, `ufw route allow in on podman0` and `ufw allow in on podman0 to any port 53`, at each deploy and when the firewall is enabled from the panel. Without them containers and builds have no network (`EAI_AGAIN`) and containers can't resolve each other. With these rules containers can reach whatever the server can reach, including its local network and a cloud metadata address. A network created outside the panel gets its rules at the next deploy.
