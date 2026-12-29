# <img src="public/favicon.svg" width="36" height="36" align="absmiddle" alt=""> Folio

Folio is a self-hosted library for HTML and Markdown artifacts. Publish from your terminal or an MCP agent, then share a frozen copy or a live link with optional password, date, and view limits.

![Signed-in gallery with six example artifacts](docs/images/gallery.png)

<details>
<summary>View the sign-in page</summary>

<img src="docs/images/sign-in.png" width="520" alt="Folio homepage with the CLI upload command and owner sign-in form">

</details>

## CLI setup

[Host Folio](docs/self-hosting.md) and [configure the CLI](docs/cli.md), then upload a file to get a private link.

```sh
folio upload ./plan.html
folio upload --title "Release notes" ./notes.md
```

## Guides

[Connect an MCP agent](docs/agents.md) · [Sharing and rendering](docs/sharing.md) · [Security and backups](docs/security.md) · [Development](docs/development.md)

[MIT license](LICENSE)
