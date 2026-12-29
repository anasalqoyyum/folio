# Development

Install the [build prerequisites](../self-hosting/#build-from-source) and run `pnpm install --frozen-lockfile`.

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

## Brand assets

Edit [the SVG favicon](../../public/favicon.svg) and run `pnpm icons` to regenerate the ICO, Apple touch icon and social preview. The script uses Playwright Chromium. Set `CHROME` to your Chromium executable if needed.

[Back to Folio](../../README.md)
