# Folio

Folio is a self-hosted library for HTML and Markdown artifacts. Publish a file with the Go CLI or connect an agent over MCP. The owner signs in to search the gallery, read documents and create guest links.

## CLI setup

Download the binary for your operating system and architecture from [GitHub Releases](https://github.com/anasalqoyyum/folio/releases). Compare its SHA-256 hash with the entry in `SHA256SUMS`. On Linux x86-64, install it into a directory on your PATH.

```sh
install -Dm755 folio-linux-amd64 ~/.local/bin/folio
folio --version
```

On macOS, choose the Darwin binary and run `chmod +x` before installing it. On Windows, rename the matching executable to `folio.exe` and put it on PATH.

For a remote server, set `FOLIO_URL` to its HTTPS origin and `FOLIO_TOKEN` to the server's agent token. For example, in Bash:

```bash
export FOLIO_URL=https://folio.example.com
read -rs -p 'Agent token: ' FOLIO_TOKEN
export FOLIO_TOKEN
folio upload ./plan.html
folio upload --title "Release notes" ./notes.md
```

Each upload creates a private artifact and prints its owner URL. The CLI accepts UTF-8 files up to 4 MiB with the extensions .html, .htm, .md or .markdown. By default the filename without its extension becomes the title.

With no FOLIO_URL, the CLI connects to http://127.0.0.1:4545. For this local connection it can read AGENT_TOKEN from `~/.config/folio/agent.env` if FOLIO_TOKEN is unset.

## Run the server

Use Go 1.27.4 or later, Node.js 22 or later and pnpm 10. The server reads the built web assets and the Geist font from the project directory at runtime.

```sh
pnpm install --frozen-lockfile
pnpm build
umask 077
mkdir -p ~/.config/folio ~/.local/share/folio
```

Set the following environment variables in your service manager. Keep secrets outside the checkout. Use two different, randomly generated secrets.

| Variable | Purpose |
| --- | --- |
| MASTER_PASSWORD | Owner sign-in password |
| AGENT_TOKEN | Bearer token for the CLI and MCP |
| DB | Absolute path to a writable SQLite database |
| OWNER_URL | HTTPS origin used for owner links, without a trailing slash |
| PUBLIC_URL | Optional HTTPS origin for guests, defaults to OWNER_URL |
| LAN_IP | Optional local address for a second HTTPS listener on port 4546 |
| TLS_DIR | When LAN_IP is set, the directory containing cert.pem and key.pem |

Run `./folio` in the project directory. The server listens on 127.0.0.1:4545. Forward your HTTPS origin to that listener and preserve the Host header. The browser needs HTTPS for the secure owner cookie. Set up both origins if you use separate owner and public URLs. Each exposes the whole service, including login and authenticated APIs.

The unauthenticated endpoints `GET /healtz` and `GET /healthz` return HTTP 200 with `{"status":"ok"}` when SQLite can read the artifact table, or HTTP 503 on a storage failure.

## Agents

Connect a Streamable HTTP client to `https://folio.example.com/mcp` with the header `Authorization: Bearer <agent token>`. For local stdio clients, run the server binary with the argument `stdio` and put a single line `AGENT_TOKEN=<agent token>` in `~/.config/folio/agent.env` with permissions 0600.

Agents can fetch the injected CSS and authoring guidance with `get_theme` or the resource `folio://theme`. Use `create_artifact` with title, format and content. Format is `html` or `markdown`. Use `list_artifacts`, `get_artifact`, `update_artifact` and `delete_artifact` to manage documents. Updates take the ID and all three fields.

Every holder of the agent token can read, change and delete **all artifacts**. Only the owner can create and revoke links through the web interface. A process with unrestricted access to the server account can also read its secrets and database.

## Sharing and rendering

Choose **Share** in the reader. A frozen link stores a snapshot. A live link shows the latest revision on each open. Guest passwords, view limits and deadlines are optional. A landing page request or wrong password consumes no views. Opening the document counts once. The first limit reached closes the link. Deleting an artifact revokes its links and deletes its snapshots. Expiry cannot erase copies guests saved.

Folio renders GitHub Flavored Markdown with raw HTML disabled. Gallery previews run without scripts. The full reader allows inline JavaScript in a sandboxed iframe with restricted network access. Use self-contained HTML with inline assets. Documents that depend on scripts for initial rendering should include a static preview. Open interactive content only from sources you trust.

Keep the database and its backups private. Use the SQLite online backup API for backups of a running instance. Owner sessions expire after 12 hours or a server restart.

## Development

```sh
pnpm build
go test ./...
go vet ./...
go build -o dist/folio ./cmd/folio
```

The server binary is `./folio`. The standalone uploader builds from `./cmd/folio`. Run `./release.sh` on Linux to cross-compile six CLI binaries and their checksums into dist.

The optional Playwright check `node check.mjs` uses a running local server, the local agent file and `~/.config/folio/service.env` with MASTER_PASSWORD, OWNER_URL and optionally PUBLIC_URL. It creates a temporary artifact and guest links, then deletes the artifact. Set CHROME to a Chromium executable if Playwright has no compatible browser installed.
