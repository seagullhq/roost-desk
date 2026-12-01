# Testing domains and SSL

How to check that a service answers on its domain, with and without HTTPS.

> This needs the services and web server support, which is in the branch `feat/basic-functionality` and not yet in `main`. The **Domains & SSL** page is a preview and applies nothing: test with the **Domain** field of a service.

Run everything that touches the system in a [test VM](vm.md) or on a disposable VPS. In the examples the VM is `192.168.1.50` and the VPS has the public address `203.0.113.10`; use your own.

## Which test to use

| Test | Needs | Checks |
|---|---|---|
| [Routing](#1-routing-only) | A VM | The domain reaches the container |
| [Local HTTPS](#2-https-with-the-local-ca-of-caddy) | A VM with Caddy | HTTPS and the redirect, without internet validation |
| [Let's Encrypt](#3-lets-encrypt-on-a-public-server) | A public server | Real certificate requests |

Let's Encrypt cannot reach a private address, so a local VM never gets a public certificate.

## Preparation

1. Install a web server (Caddy, nginx, Apache or Traefik) and a container engine from **Server Settings**, **Software**.
2. Create a service with a domain, for example a **Docker image** service with image `nginx` and port `80`.
3. Wait until the deploy ends and the service is running.

The panel stores domains in lowercase. Each service has at most one domain, and wildcards (`*.example.com`) are not supported.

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

With Caddy, HTTP redirects to HTTPS and a public name on a private address gets no certificate: use the next test.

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

Expected: the first request answers over HTTPS without certificate errors, the second redirects to HTTPS. A browser shows a warning unless you import `caddy-root.crt`; remove it when you are done, and remove the line from `/etc/hosts`.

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

```
https://acme-staging-v02.api.letsencrypt.org/directory
```

**Caddy.** Add this block at the very top of `/etc/caddy/Caddyfile` (if the file already starts with a `{ … }` block, add the line inside it), then run `sudo systemctl reload caddy`:

```
{
	acme_ca https://acme-staging-v02.api.letsencrypt.org/directory
}
```

To go to production, remove the line and reload.

**nginx and Apache.** Before saving the certificate email, add this line to `/etc/letsencrypt/cli.ini`:

```
server = https://acme-staging-v02.api.letsencrypt.org/directory
```

To go to production, remove the line, delete the staging certificate and redeploy the service:

```sh
sudo certbot delete --cert-name app.example.com
```

Between the deletion and the redeploy the web server configuration still names the deleted files, so do not reload or restart it by hand.

**Traefik.** Staging is not supported: roost-desk overwrites `/etc/traefik/traefik.yml`. Test with Caddy or nginx, or use production with care.

### Check the result

For nginx, Apache and Traefik, first set the **Certificate email** in **Server Settings**, **General**. Caddy does not use this setting: the panel does not pass the email to it.

Caddy retries a failed request by itself. For nginx and Apache the panel asks certbot again at the next deploy, or when the email is saved.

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
- HTTP redirects to HTTPS. With Traefik the redirect appears only after the configuration is written again with the certificate present: redeploy the service.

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

| Symptom | Check |
|---|---|
| Name does not resolve | DNS record or `/etc/hosts` |
| Connection refused or timeout | Web server running, ports 80 and 443 open |
| 502 or 503 | Service running, and its port is the one the application listens on |
| No certificate | DNS points to this server, port 80 reachable, certificate email set; also check for an `AAAA` record pointing elsewhere |
| Rate limit error | Wait, and use staging meanwhile |
| With Caddy, no domain change is applied anymore | Known issue: a domain that Caddy rejects is saved anyway and blocks later updates. Fix or remove that domain |
