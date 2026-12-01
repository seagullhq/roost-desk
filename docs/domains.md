# Domains and SSL

How domains and certificates work, and how to check that a service answers on its domain, with and without HTTPS.

Run everything that touches the system in a [test VM](vm.md) or on a disposable VPS. In the examples the VM is `192.168.1.50` and the VPS has the public address `203.0.113.10`; use your own.

## The Domains & SSL page

For administrators. It lists the domain of every service and the sites added there. The web server issues and renews the automatic certificates; the panel configures it, shows the result and retries.

- **Sites.** A service with its own domain can receive more domains. What else a site can do depends on the web server, see the table below: the server refuses to save what it cannot do.
- **Main domain.** The domain of a service is changed in the service form; its other options are set on this page. When it changes, the options follow it; the chosen certificate stays only if it covers all the new names, otherwise it becomes automatic. If you remove it and the service has additional domains, the first one in alphabetical order becomes the main domain: to leave a service without domains, delete the additional ones first.
- **Options.** Force HTTPS (on by default), HSTS, redirect to or from `www`, security headers, and the certificate: automatic, or one of the panel.
- **Saving** applies the change to the web server at once. If the web server rejects it, nothing is saved. A new domain typed in the service form is checked the same way. Traefik has no command to check a configuration, so a route it rejects may be saved: see `sudo journalctl -u traefik`.
- **Deleting** a domain or a service also deletes the certbot certificates that the panel requested for the names no longer used. Certificates that you created with certbot yourself, or that an earlier version of the panel requested, stay: see **Unused certbot certificates** below. If the web server cannot be updated, the removal happens after the next update that succeeds.
- **Status.** The panel asks `1.1.1.1` and `8.8.8.8` for the `A` and `AAAA` records, and reads the certificate really served on `127.0.0.1:443`. An address that is not one of the server (a CDN or proxy, or a wrong record) is a warning, never a block for saving. Behind NAT, set the **Public IP addresses** at the bottom of the page: they are compared together with the addresses of the network cards. They are not looked up on any external service, and a restored backup does not change them. **Expiring** means that less than a quarter of the lifetime is left. Served certificates are also checked every hour, and an expiring or expired one is notified once.
- **Failed.** For nginx and Apache the reason is the answer of certbot. For Caddy and Traefik the panel reads their journal of the last 7 days (at most 10,000 lines) and shows the last issuance error of each domain with an automatic certificate. This needs their JSON log format: the default of the Caddy service, and the one the panel configures for Traefik at the next change of a site. Custom log settings, for example in the Caddyfile, hide these errors. Traefik logs no success, so an error disappears when a certificate issued after it is served, or after **Retry certificate**.
- **Retry certificate** asks the web server again. It is refused while the DNS does not point to the server, unless you choose **Retry anyway**.
- The page warns when UFW is active and does not allow ports 80 and 443.

### What each web server supports

| | Caddy | nginx | Apache | Traefik |
|---|---|---|---|---|
| Service sites and security headers | Yes | Yes | Yes | Yes |
| Static and PHP sites, SPA | Yes | Yes | Yes | No: Traefik cannot serve files |
| Health check | Yes | No: open source nginx has no active checks | Yes | Yes |
| Extra Caddyfile lines | Yes | No | No | No |

After a change of web server, a service stays served without the options the new one lacks. A static or PHP site with extra lines is not served until you remove them, because they may restrict the access to it.

Static and PHP sites:

- The folder is an absolute path without quotes or symbols such as `$ ; { } * ? [ ] # % \`. The user of the web server (`www-data`, or `caddy`) must be able to read it.
- nginx and Apache never serve hidden files such as `.env` and `.git`, except `.well-known`. Apache ignores `.htaccess` files: every missing path of a PHP site goes to `index.php`.
- PHP needs a running php-fpm (see [Install php-fpm](#install-php-fpm)), as `127.0.0.1:9000` or `unix//run/php/php-fpm.sock`, which sees the files at the same path. The user of the web server must be able to open the socket. For Apache the panel enables the modules it needs, such as `proxy_fcgi` and `proxy_hcheck`, and restarts Apache when one was not enabled.

#### Install php-fpm

The panel does not install PHP. On Ubuntu and Debian:

```sh
sudo apt-get update
sudo apt-get install -y php-fpm
ls -l /run/php/
```

The packages listen on a Unix socket named after the PHP version, such as `/run/php/php8.3-fpm.sock`, and keep `/run/php/php-fpm.sock` as a link to it. Enter `unix//run/php/php-fpm.sock` in the site, or the versioned path if several PHP versions are installed and you want a specific one. The service is named after the version too, for example `php8.3-fpm`.

By default only the user and group `www-data` can open the socket. This suits nginx and Apache. For Caddy, add its user to that group, which also gives Caddy access to the files of that group, then restart it:

```sh
sudo usermod -aG www-data caddy
sudo systemctl restart caddy
```

### Unused certbot certificates

The page lists the certificates of certbot that the panel does not own, that no site uses, and that no file in `/etc/nginx`, `/etc/apache2`, `/etc/caddy`, `/etc/traefik`, `/etc/postfix` or `/etc/dovecot` names. **Delete** runs `certbot delete` after a confirmation. Files included from other folders and other programs are not searched: check them before deleting. If a configuration chooses the certificate with a variable, nothing is listed.

### Certificates of the panel

The **Certificates** card holds the certificates you upload and those requested through the DNS. A site can use one only if it covers all the names the site serves, including the `www` one when redirected.

- **Upload:** the certificate chain and its private key in PEM format, the key not encrypted. The key must match, and the certificate must name its domains and not be expired. Uploaded certificates are not renewed: upload the new one, choose it in the sites, then delete the old one.
- **Request through DNS:** Cloudflare only, with an API token that has the permissions **Zone Read** and **DNS Edit** on the zone. Wildcards such as `*.example.com` are allowed. Set the **Certificate email** first. The panel requests the certificate from Let's Encrypt (staging if enabled), renews it when less than a third of its lifetime is left, and then reloads the web server if a site uses it. It checks every hour, the first time one hour after it starts. A failed request is repeated after 12 hours and notified once; **Renew** asks at once. Changing the staging setting does not replace an issued certificate: use **Renew**.
- A certificate used by a site can't be deleted. A second DNS request for the same domains is refused: use **Renew**, or delete the certificate first, for example to change the token.
- While a backup or snapshot is being restored, domains, services and certificates can't be changed.
- The files are in `/var/lib/roost-desk-certificates/` (the data folder followed by `-certificates`). Each key has mode `0600` and belongs to `root`, or to `caddy` once a Caddy site uses it; nginx, Apache and Traefik read keys as `root`. The `caddy` user must be able to pass through every parent folder, so don't put the data folder under a private one such as `/root`.
- The panel never shows keys or tokens again. Tokens are stored unencrypted in the database.
- **Backups contain the private keys and the Cloudflare tokens**, together with the ACME accounts. Whoever has a backup file can use them: protect it as carefully as the server itself.

## Which test to use

| Test | Needs | Checks |
|---|---|---|
| [Routing](#1-routing-only) | A VM | The domain reaches the container |
| [Local HTTPS](#2-https-with-the-local-ca-of-caddy) | A VM with Caddy | HTTPS and the redirect, without internet validation |
| [Let's Encrypt](#3-lets-encrypt-on-a-public-server) | A public server | Real certificate requests |

Let's Encrypt cannot reach a private address, so a local VM gets no automatic certificate. A certificate requested through the DNS does not need the server to be reachable.

## Preparation

1. Install a web server (Caddy, nginx, Apache or Traefik) and a container engine from **Server Settings**, **Software**.
2. Create a service with a domain, for example a **Docker image** service with image `nginx` and port `80`.
3. Wait until the deploy ends and the service is running.

The panel stores domains in lowercase. A service has one main domain and can receive more from the **Domains & SSL** page. A site domain can't be a wildcard (`*.example.com`); a certificate can.

If the panel enables the firewall, it opens ports 80 and 443. If the firewall was already enabled by other means, or a rule closed those ports, open them before testing.

## 1. Routing only

With nginx, Apache or Traefik, leave the **Certificate email** empty and use a [sslip.io](https://sslip.io) name, which resolves to the address written in it:

```
app.192.168.1.50.sslip.io
```

```sh
curl -i http://app.192.168.1.50.sslip.io
```

Expected: the answer of your service. A notification saying that the certificate email is missing is normal for nginx and Apache. Traefik only writes that warning to the output of the operation.

If the name does not resolve, your router or DNS resolver may block public names pointing to private addresses. Send the name by hand:

```sh
curl -i -H 'Host: app.192.168.1.50.sslip.io' http://192.168.1.50
```

With Caddy and **Force HTTPS** on, HTTP redirects to HTTPS and a public name on a private address gets no certificate: turn **Force HTTPS** off, or use the next test.

## 2. HTTPS with the local CA of Caddy

For names ending in `.internal`, Caddy signs the certificate with its own local authority.

1. Create the service with the domain `app.internal`.
2. On your machine, point the name to the VM:

   ```sh
   echo '192.168.1.50 app.internal' | sudo tee -a /etc/hosts
   ```

3. Copy the root certificate of Caddy and use it to verify the connection:

   ```sh
   ssh dev@192.168.1.50 'sudo cat /var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt' > caddy-root.crt
   curl -i --cacert caddy-root.crt https://app.internal
   curl -i http://app.internal
   ```

Expected: the first request answers over HTTPS without certificate errors, the second redirects to HTTPS. A browser shows a warning unless you import `caddy-root.crt`; remove it when you are done, and remove the line from `/etc/hosts`. The status on the page reports the DNS as not ready, because public resolvers do not know the name.

## 3. Let's Encrypt on a public server

Requirements:

- Ports 80 and 443 reachable from the internet, also in the firewall of the provider
- A domain whose DNS record points to the server, or `app.203.0.113.10.sslip.io`
- No proxy in front of the server (for example the Cloudflare proxy) during the first test

Check the DNS before creating the service. Requests count against the [rate limits](https://letsencrypt.org/docs/rate-limits/), for example (as of December 2026):

- 5 failed validations per domain and account in an hour
- 5 certificates for the same set of domains in 7 days
- 50 certificates per registered domain in 7 days

```sh
dig +short A app.example.com      # must print the IPv4 address of the server
dig +short AAAA app.example.com   # empty, or the IPv6 address of the server
```

`sslip.io` is shared by many people, so its limits may be reached by others. Use your own domain if requests are refused for that reason.

### Use the staging environment first

Staging has much higher limits. Its certificates are **not trusted**, so use `curl -k` and expect a browser warning.

Turn on **Staging** in **Server Settings**, **General**, **HTTPS certificates**, and save. It applies to Caddy, certbot, Traefik and the certificates requested through the DNS. An `email` or `acme_ca` option that you wrote in the global block of the Caddyfile wins over the panel.

To go to production, turn **Staging** off and save, then replace the staging certificates:

- **Caddy:** nothing else to do.
- **nginx and Apache:** certbot keeps an existing certificate. Delete it, then press **Retry certificate** on the page:

  ```sh
  sudo certbot delete --cert-name app.example.com
  ```

  Between the deletion and the retry the web server configuration still names the deleted files, so do not reload or restart it by hand.
- **Traefik:** it keeps the certificates stored in `/etc/traefik/acme.json`. Empty that file, then press **Retry certificate**. Every domain is requested again.
- **DNS certificates:** press **Renew**.

### Check the result

Set the **Certificate email** in **Server Settings**, **General**. nginx, Apache and Traefik request no certificate without it; Caddy receives it too.

nginx and Apache need certbot. The panel installs it with them. If it is missing, for example because the web server was installed outside the panel, the panel runs `apt-get install -y certbot` before requesting a certificate. If that fails, the domain reports `certbot is not installed`: install it by hand, then press **Retry certificate**.

Caddy retries a failed request by itself. For nginx and Apache the panel asks certbot again at the next deploy or domain change, when the certificate settings are saved, and with **Retry certificate**.

```sh
curl -i https://app.example.com
curl -i http://app.example.com
echo | openssl s_client -connect app.example.com:443 -servername app.example.com 2>/dev/null \
  | openssl x509 -noout -issuer -subject -dates
```

The last command shows the certificate that is actually served. To skip DNS and any proxy in front of the server, run it on the server with `-connect 127.0.0.1:443`.

Do not expect a validity of 90 days: Let's Encrypt [shortens it](https://letsencrypt.org/2025/12/02/from-90-to-45) to 64 days on 10 February 2027 and to 45 days on 16 February 2028.

Expected:

- HTTPS answers with your service (`-k` needed on staging).
- The issuer is Let's Encrypt; on staging it contains `(STAGING)`.
- HTTP redirects to HTTPS when **Force HTTPS** is on. With Traefik the redirect of an automatic certificate appears only after the configuration is written again with the certificate present: redeploy the service.

For nginx and Apache, test the renewal too:

```sh
sudo certbot renew --dry-run
```

## When it fails

| Web server | Logs |
|---|---|
| Caddy | `sudo journalctl -u caddy -e` |
| nginx | `sudo journalctl -u nginx -e`, `/var/log/letsencrypt/letsencrypt.log` |
| Apache | `sudo journalctl -u apache2 -e`, `/var/log/letsencrypt/letsencrypt.log` |
| Traefik | `sudo journalctl -u traefik -e` |

Requests through the DNS are logged by the panel (`sudo journalctl -u roost-desk -e`), and the last error is shown next to the certificate.

| Symptom | Check |
|---|---|
| Name does not resolve | DNS record or `/etc/hosts` |
| Connection refused or timeout | Web server running, ports 80 and 443 open |
| 502 or 503 | Service running, and its port is the one the application listens on |
| `certbot is not installed` | `sudo apt-get update && sudo apt-get install -y certbot`, then **Retry certificate** |
| No certificate | DNS points to this server, port 80 reachable, certificate email set; also check for an `AAAA` record pointing elsewhere |
| DNS request fails | Permissions of the token, and that it covers the zone of every domain |
| Rate limit error | Wait, and use staging meanwhile |
