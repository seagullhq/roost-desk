# Configuration

On the server, put variables in `/etc/roost-desk.env` and restart the service.

| Variable | Default | Meaning |
|---|---|---|
| `ROOST_DATA` | `$STATE_DIRECTORY` (set by systemd), else `data` | Folder of the database and the service files |
| `ROOST_ROOTS` | `/var/www:/srv` | Folders shown by the file browser, colon separated |
| `ROOST_BREACH_CHECK` | on | `off` disables the check of new passwords against Have I Been Pwned |

| Path on the server | Content |
|---|---|
| `/opt/roost-desk/` | The binary |
| `/var/lib/roost-desk/roost-desk.db` | Users, sessions, service definitions and their secrets |
| `/var/lib/roost-desk/services/` | Compose files, sources and logs of the services |
| `/etc/caddy/roost-desk.caddy` | Routes written by the panel |
| `/etc/roost-desk.env` | Optional settings |

| Port | Use |
|---|---|
| 8080 | The panel (HTTP); changeable in Server Settings or with `ROOST_PORT` |
| 80, 443 | Caddy, for services with a domain |
| 20000–29999 | Loopback only, between Caddy and the containers |
