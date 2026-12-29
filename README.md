# Folio

Folio is a self-hosted web library for HTML and Markdown artifacts. Publish files with the Go CLI or connect an agent over MCP. The owner signs in to search the gallery, read documents, and create guest links.

## Self-hosting

Folio runs as a single Go binary that listens on `127.0.0.1:4545`. Browsers need HTTPS because the owner session uses a `__Host-folio` cookie with the `Secure` flag. Host Folio on a local machine behind a named Cloudflare Tunnel or on a server behind an HTTPS reverse proxy such as Caddy.

### Build from source

Install Go 1.27.4 or later, Node.js 22 or later, and pnpm 10. Clone the repository and build the web assets and server binary:

```sh
git clone https://github.com/anasalqoyyum/folio.git
cd folio
pnpm install --frozen-lockfile
pnpm build
```

Keep the checkout directory intact at runtime. The `./folio` binary reads `public/` and the Geist font from `node_modules/` relative to its working directory.

### Configuration

Store server environment variables in an environment file outside the checkout. Use two separate, randomly generated secrets for `MASTER_PASSWORD` and `AGENT_TOKEN`.

| Variable | Purpose |
| --- | --- |
| `MASTER_PASSWORD` | Required. Owner sign-in password. |
| `AGENT_TOKEN` | Required. Bearer token for the CLI and MCP. Must differ from `MASTER_PASSWORD`. |
| `DB` | Required. Absolute path to a writable SQLite database file. |
| `OWNER_URL` | Required. HTTPS origin used for owner links, without a trailing slash. |
| `PUBLIC_URL` | Optional. HTTPS origin used for guest links, without a trailing slash. Defaults to `OWNER_URL`. |
| `LAN_IP` | Optional. Local IP address for a second HTTPS listener on port 4546. |
| `TLS_DIR` | Required when `LAN_IP` is set. Directory containing `cert.pem` and `key.pem`. |

Folio rejects requests whose `Host` header does not match `OWNER_URL`, `PUBLIC_URL`, `https://<LAN_IP>:4546`, `127.0.0.1:4545`, or `localhost:4545`. Preserve the original `Host` header in your tunnel or reverse proxy. If you configure a separate `PUBLIC_URL`, route both origins to `127.0.0.1:4545`. Both origins expose the full service, including sign-in, uploads, and MCP.

### Local service with a Cloudflare Tunnel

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

### Server deployment with Caddy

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

### Health checks and updates

The unauthenticated endpoints `GET /healthz` and `GET /healtz` return HTTP 200 with `{"status":"ok"}` when SQLite can read the `artifacts` table, or HTTP 503 on a storage failure.

To update a self-hosted instance, pull the latest commits in the checkout directory, run `pnpm install --frozen-lockfile && pnpm build`, and restart the `folio` service. Your environment files and SQLite database remain untouched.

## CLI setup

Download the binary for your operating system and architecture from [GitHub Releases](https://github.com/anasalqoyyum/folio/releases). Compare its SHA-256 hash with the entry in `SHA256SUMS`. On Linux x86-64, install it into a directory on your `PATH`:

```sh
install -Dm755 folio-linux-amd64 ~/.local/bin/folio
folio --version
```

On macOS, choose the Darwin binary, run `chmod +x`, and move it to a directory on `PATH`. On Windows, rename the matching executable to `folio.exe` and add it to `PATH`.

For a remote server, set `FOLIO_URL` to its HTTPS origin and `FOLIO_TOKEN` to the server's agent token. In Bash:

```bash
export FOLIO_URL=https://folio.example.com
read -rs -p 'Agent token: ' FOLIO_TOKEN
export FOLIO_TOKEN
folio upload ./plan.html
folio upload --title "Release notes" ./notes.md
```

Each upload creates a private artifact and prints its owner URL. The CLI accepts UTF-8 files up to 4 MiB with the extensions `.html`, `.htm`, `.md`, or `.markdown`. By default the filename without its extension becomes the title.

With no `FOLIO_URL`, the CLI connects to `http://127.0.0.1:4545`. For this local connection, the CLI reads `AGENT_TOKEN` from `~/.config/folio/agent.env` if `FOLIO_TOKEN` is unset.

## Agents

Connect a Streamable HTTP MCP client to `https://folio.example.com/mcp` with the header `Authorization: Bearer <agent token>`. For local stdio clients, run the server binary with the argument `stdio` and put a single line `AGENT_TOKEN=<agent token>` in `~/.config/folio/agent.env` with permissions `0600`.

Agents fetch the injected CSS and authoring guide with `get_theme` or the resource `folio://theme`. Use `create_artifact` with `title`, `format` set to `html` or `markdown`, and `content`. Use `list_artifacts`, `get_artifact`, `update_artifact`, and `delete_artifact` to manage documents. Updates take `id` and all three document fields.

## Sharing and rendering

Choose **Share** in the reader. A frozen link stores a snapshot. A live link shows the latest revision on each open. Guest passwords up to 72 bytes, view limits, and deadlines are optional. A landing page request or wrong password consumes no views. Opening the document counts once. The first limit reached closes the link. Deleting an artifact revokes its links and deletes its snapshots. Expiry cannot erase copies guests saved.

Folio renders GitHub Flavored Markdown with raw HTML disabled. Gallery previews run without scripts. The full reader allows inline JavaScript in a sandboxed iframe with restricted network access. Use self-contained HTML with inline assets. Documents that depend on scripts for initial rendering should include a static preview. Open interactive content only from sources you trust.

## Security and backups

Every holder of `AGENT_TOKEN` can read, update, and delete **all artifacts**. Only the owner can create and revoke guest links through the web interface. A process with unrestricted access to the server user account can read its secrets and SQLite database.

Owner sessions expire after 12 hours or a server restart. `/login` and `/open` allow a burst of 25 requests and refill at one request every 3 seconds per client key.

Keep environment files, the SQLite database, and backups private. Use the SQLite online backup API to back up a running instance:

```sh
sqlite3 /path/to/folio.db ".backup '/path/to/folio-backup.db'"
```

## Development

Run `pnpm format` to apply oxfmt and gofmt. Leave a blank line between functions. Both formatters preserve that spacing.

```sh
pnpm format:check
pnpm build
go test ./...
go vet ./...
go build -o dist/folio ./cmd/folio
```

The server binary is `./folio`. The standalone uploader builds from `./cmd/folio`. Run `./release.sh` on Linux to cross-compile six CLI binaries and `SHA256SUMS` into `dist/`.

The optional Playwright check `node check.mjs` uses a running local server, `~/.config/folio/agent.env`, and `~/.config/folio/service.env` with `MASTER_PASSWORD`, `OWNER_URL`, and an optional `PUBLIC_URL`. It creates a temporary artifact and guest links, then deletes the artifact. Set `CHROME` to a Chromium executable if Playwright has no compatible browser installed.

## License

MIT. See [LICENSE](LICENSE).
