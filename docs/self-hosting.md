# Self-hosting

Folio runs as a single Go binary that listens on `127.0.0.1:4545`. Browsers need HTTPS because the owner session uses a `__Host-folio` cookie with the `Secure` flag. Host Folio on a local machine behind a named Cloudflare Tunnel or on a server behind an HTTPS reverse proxy such as Caddy.

[Cloudflare Tunnel](#local-service-with-a-cloudflare-tunnel) · [Caddy](#server-deployment-with-caddy) · [Health checks and updates](#health-checks-and-updates)

## Build from source

Install Go 1.27.4 or later, Node.js 22 or later, and pnpm 10. Clone the repository and build the web assets and server binary:

```sh
git clone https://github.com/anasalqoyyum/folio.git
cd folio
pnpm install --frozen-lockfile
pnpm build
```

Keep the checkout directory intact at runtime. The `./folio` binary reads `public/` and the Geist font from `node_modules/` relative to its working directory.

## Configuration

Store server environment variables in an environment file outside the checkout. Use two separate, randomly generated secrets for `MASTER_PASSWORD` and `AGENT_TOKEN`.

| Variable | Purpose |
| --- | --- |
| `MASTER_PASSWORD` | Required. Owner sign-in password. |
| `AGENT_TOKEN` | Required. Bearer token for the CLI and MCP. Must differ from `MASTER_PASSWORD`. |
| `DB` | Required. Absolute path to a writable SQLite database file. |
| `OWNER_URL` | Required. Primary HTTPS origin, used when `PUBLIC_URL` is unset, without a trailing slash. |
| `PUBLIC_URL` | Optional. HTTPS origin used for returned artifact and guest links, without a trailing slash. Defaults to `OWNER_URL`. |
| `LAN_IP` | Optional. Local IP address for a second HTTPS listener on port 4546. |
| `TLS_DIR` | Required when `LAN_IP` is set. Directory containing `cert.pem` and `key.pem`. |

Folio rejects requests whose `Host` header does not match `OWNER_URL`, `PUBLIC_URL`, `https://<LAN_IP>:4546`, `127.0.0.1:4545`, or `localhost:4545`. Preserve the original `Host` header in your tunnel or reverse proxy. If you configure a separate `PUBLIC_URL`, route both origins to `127.0.0.1:4545`. Both origins expose the full service, including sign-in, uploads, and MCP.

## Local service with a Cloudflare Tunnel

Use this setup to run Folio on your own machine and reach it over HTTPS without opening inbound firewall ports.

1. Create private directories and generate initial secrets. This command exits without writing if either file already exists:

```sh
(
  set -eu
  umask 077
  mkdir -p ~/.config/folio ~/.local/share/folio ~/.config/systemd/user
  if [ -e ~/.config/folio/service.env ] || [ -e ~/.config/folio/agent.env ]; then
    echo "Existing env files found. Skipping generation." >&2
    exit 1
  fi
  MASTER_PASSWORD=$(openssl rand -hex 32)
  AGENT_TOKEN=$(openssl rand -hex 32)
  printf 'MASTER_PASSWORD=%s\nAGENT_TOKEN=%s\nDB=%s\nOWNER_URL=https://folio.example.com\n' \
    "$MASTER_PASSWORD" "$AGENT_TOKEN" "$HOME/.local/share/folio/folio.db" \
    > ~/.config/folio/service.env
  printf 'AGENT_TOKEN=%s\n' "$AGENT_TOKEN" > ~/.config/folio/agent.env
)
```

Edit `~/.config/folio/service.env` and replace `https://folio.example.com` with your hostname.

2. Run Folio as a background service. On Linux with systemd, create `~/.config/systemd/user/folio.service` and replace `/path/to/folio` with your checkout path:

```ini
[Unit]
Description=Folio artifact library
After=network.target

[Service]
Type=simple
WorkingDirectory=/path/to/folio
EnvironmentFile=%h/.config/folio/service.env
ExecStart=/path/to/folio/folio
UMask=0077
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
```

Enable and start the service:

```sh
systemctl --user daemon-reload
systemctl --user enable --now folio
```

Run `loginctl enable-linger "$USER"` if the service should stay active after you sign out. On macOS or systems without systemd, run `./folio` from the checkout directory in your process manager with the variables from `~/.config/folio/service.env`.

3. Create a named remotely managed tunnel in Cloudflare Zero Trust. Open **Networks**, select **Tunnels**, and create a `Cloudflared` tunnel. Install `cloudflared` on your machine and connect it with the connector command shown by Cloudflare. For a user service, save just the tunnel token in `~/.config/folio/tunnel.token` with permissions `0600`. Use `cloudflared tunnel run --token-file %h/.config/folio/tunnel.token` as the systemd command, with the absolute path to `cloudflared`.

4. In the tunnel settings, add a published application route that maps your hostname from `OWNER_URL` to service type `HTTP` and URL `127.0.0.1:4545`. Add a second route to `127.0.0.1:4545` if you also set `PUBLIC_URL`. Cloudflare terminates HTTPS, preserves the `Host` header, and sets `CF-Connecting-IP` for login and guest rate limiting. If you enable Cloudflare Access, account for CLI, MCP and guest traffic in your policies. A second hostname exposes the same application, so protect both hostnames consistently.

5. Verify the local listener and public URL, then open `https://folio.example.com` in a browser and sign in with `MASTER_PASSWORD`:

```sh
curl -fsS http://127.0.0.1:4545/healthz
curl -fsS https://folio.example.com/healthz
```

## Server deployment with Caddy

Use this setup to run Folio on a Linux server with DNS pointed at `folio.example.com` and ports 80 and 443 open.

1. Clone and build Folio in `/opt/folio`, then create a dedicated `folio` system user and private directories:

```sh
sudo useradd --system --no-create-home --shell /usr/sbin/nologin folio
sudo install -d -m 750 -o folio -g folio /var/lib/folio
sudo install -d -m 750 -o root -g folio /etc/folio
```

2. Generate `/etc/folio/service.env` without overwriting an existing file:

```sh
sudo sh -c '
  set -eu
  umask 077
  if [ -e /etc/folio/service.env ]; then
    echo "/etc/folio/service.env already exists. Skipping generation." >&2
    exit 1
  fi
  MASTER_PASSWORD=$(openssl rand -hex 32)
  AGENT_TOKEN=$(openssl rand -hex 32)
  printf "MASTER_PASSWORD=%s\nAGENT_TOKEN=%s\nDB=/var/lib/folio/folio.db\nOWNER_URL=https://folio.example.com\n" \
    "$MASTER_PASSWORD" "$AGENT_TOKEN" > /etc/folio/service.env
  chown root:folio /etc/folio/service.env
  chmod 640 /etc/folio/service.env
'
```

Edit `/etc/folio/service.env` and set your `OWNER_URL` and optional `PUBLIC_URL`. Copy the generated `AGENT_TOKEN` to any workstation or agent client that uploads to this server.

3. Create `/etc/systemd/system/folio.service`:

```ini
[Unit]
Description=Folio artifact library
After=network.target

[Service]
Type=simple
User=folio
Group=folio
WorkingDirectory=/opt/folio
EnvironmentFile=/etc/folio/service.env
ExecStart=/opt/folio/folio
UMask=0077
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

Enable and start the service:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now folio
```

4. Install Caddy and add a site block to `/etc/caddy/Caddyfile`:

```caddyfile
folio.example.com {
    reverse_proxy 127.0.0.1:4545 {
        header_up -CF-Connecting-IP
        header_up -Tailscale-User-Login
    }
}
```

Reload Caddy with `sudo systemctl reload caddy`. Caddy provisions TLS certificates and preserves the `Host` header. Stripping `CF-Connecting-IP` and `Tailscale-User-Login` prevents clients from spoofing rate-limit keys when Folio is not behind Cloudflare or Tailscale. Add a second site block if you set a separate `PUBLIC_URL`. With both headers stripped, all clients share the loopback rate limit. For per-client limits on a directly exposed Caddy server, replace `header_up -CF-Connecting-IP` with `header_up CF-Connecting-IP {remote_host}`. Folio uses this header on the public origin.

5. Verify the server, then open `https://folio.example.com` in a browser and sign in with `MASTER_PASSWORD`:

```sh
curl -fsS http://127.0.0.1:4545/healthz
curl -fsS https://folio.example.com/healthz
```

## Sign in

Open your `OWNER_URL` and enter the `MASTER_PASSWORD` you set during configuration. The gallery starts empty until you [upload your first artifact](cli.md).

<img src="images/sign-in.png" width="520" alt="Folio homepage before sign-in, with the CLI upload command and master password form">

## Health checks and updates

The unauthenticated endpoints `GET /healthz` and `GET /healtz` return HTTP 200 with `{"status":"ok"}` when SQLite can read the `artifacts` table, or HTTP 503 on a storage failure.

To update a self-hosted instance, pull the latest commits in the checkout directory, run `pnpm install --frozen-lockfile && pnpm build`, and restart the `folio` service. Your environment files and SQLite database remain untouched.

After editing the environment file, run `systemctl --user restart folio` for the local user service or `sudo systemctl restart folio` for the system service. A restart signs the owner out. See [security and backups](security.md) for token rotation.

[Back to Folio](../README.md)
