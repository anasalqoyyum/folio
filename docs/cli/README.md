# CLI setup

First [set up a server](../self-hosting/) or get the HTTPS origin and agent token from its owner.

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

[Back to Folio](../../README.md)
