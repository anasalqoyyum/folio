# Security and backups

Every holder of `AGENT_TOKEN` can read, update, and delete **all artifacts**. Only the owner can create and revoke guest links through the web interface. A process with unrestricted access to the server user account can read its secrets and SQLite database.

Owner sessions expire after 12 hours or a server restart. `/login` and `/open` allow a burst of 25 requests and refill at one request every 3 seconds per client key.

## Rotate credentials

Change `MASTER_PASSWORD` in the server environment and restart Folio. To rotate `AGENT_TOKEN`, set the same new value in the server environment and the local `agent.env` file. Update remote clients, restart Folio and reconnect MCP clients.

## Back up SQLite

Keep environment files, the SQLite database, and backups private. Use the SQLite online backup API to back up a running instance:

```sh
sqlite3 /path/to/folio.db ".backup '/path/to/folio-backup.db'"
```

[Back to Folio](../../README.md)
