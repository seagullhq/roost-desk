# Security

> **Warning:** the service runs as **root**. A panel administrator can run any container, including one that reads or changes the whole machine, so an administrator password is equivalent to root access. The panel uses plain HTTP: keep port 8080 closed to the internet and reach it through an SSH tunnel. Use disposable test machines only.

## Login and sessions

- After 5 wrong passwords for a user from the same address, or 20 from one address, further attempts are refused for 1 minute, doubling up to 15 minutes. A restart clears the count. Behind a reverse proxy or an SSH tunnel all clients share one address.
- Sessions are stored on the server (the database keeps only a hash of each secret) and survive restarts. Every login and password change issues a new one.
- Sessions end after about 1 hour without requests (an open panel tab keeps sending them) and in any case after 12 hours.
- **My profile** offers **Sign out everywhere**; changing the password closes the other sessions unless you untick the option.
- Adding or deleting a user asks for your password again.
- Passwords are hashed with Argon2id. Hashes of earlier versions (PBKDF2) are upgraded at the next login; after that, an older version of the panel can't verify them.
- New passwords are checked against [Have I Been Pwned](https://haveibeenpwned.com/API/v3): the server sends only the first 5 characters of the password's SHA-1, never the password. If the service is unreachable the password is accepted. To turn the check off, set `ROOST_BREACH_CHECK=off` in `/etc/roost-desk.env`.
- The terminal gives a root shell to administrators after the password is entered again. Without HTTPS in front of the panel it travels unencrypted.
- Requests that change something are refused when a browser sends them from another site.
- Logins, failures and password changes are written to the service log (`task vm:logs`).

The panel uses plain HTTP, so passwords and the session cookie are not encrypted in transit. Use it on a trusted network or through an SSH tunnel (`ssh -L 8080:localhost:8080 dev@192.168.1.50`).

## Privileges

The service runs as `root` to manage the container engine. Actions that change the server are limited to panel administrators; some pages also run read-only commands (engine and software detection) for every user. Moving the privileged work to a separate agent, apart from the web server, is still the safer design.

## File browser

Every user of the panel can read, change and delete the files of the [listed folders](usage.md#file-browser) as root. A user who can change a site or a script in them can run code with the rights of whatever executes it, so give accounts only to people trusted with the server until roles exist. Paths are confined with `os.Root`; `.ssh` and the data of the panel are never opened. Mounts inside a listed folder are followed, including when the trash is emptied.

## Database manager

`/db` is for panel administrators, who then sign in with a user of the database; its grants are the real limit, so prefer a user with only what is needed. The password is kept in memory for the session (30 minutes without use). The panel connects over the container network of the server without TLS. As everywhere in the panel, use it only over HTTPS or an SSH tunnel.

## Stored secrets

- The database holds, **unencrypted**, the passwords and variables of the services, the Cloudflare API tokens of DNS certificates, the mail relay password or Resend API key, and the DKIM private key. The output of cron jobs is stored there too.
- Private keys of uploaded and DNS certificates, and the keys of the panel's ACME accounts, are files in `/var/lib/roost-desk-certificates/`. certbot, Caddy and Traefik keep their own keys.
- **Backups are not encrypted.** They contain the database, so also the tokens, together with the certificates, their private keys and the ACME accounts. Whoever has a backup file can use them: protect it as carefully as the server itself.

See [domains and SSL](domains.md#certificates-of-the-panel).

## Outgoing connections

| Destination | When |
|---|---|
| `api.pwnedpasswords.com` | A new password is checked (see above) |
| `1.1.1.1`, `8.8.8.8` | DNS status of the domains |
| Let's Encrypt and the Cloudflare API, with DNS lookups | Certificates requested through the DNS |
| Let's Encrypt | Certificates of Caddy, certbot and Traefik |
| `api.resend.com` or your SMTP server | Email sent with that method |
| DNS resolver of the server; `gmail-smtp-in.l.google.com:25` with direct delivery | **Check now** on the Email page |
| `apt` repositories, `github.com` (Traefik) | Software installation |
| Git hosts, image registries, package registries | Cloning, pulling and building services |

Postfix delivers mail to the relay or to the servers of the recipients. Services, cron jobs and terminal commands can connect anywhere.

## Network

The server listens on every interface, on port 8080 unless another one is chosen. Close the port in the firewall and reach the panel through an SSH tunnel. Open problems are listed in [known issues](known-issues.md).
