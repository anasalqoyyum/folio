# Agents

Anyone with the agent token can read, change and delete all artifacts. [Keep it private](../security/).

Connect a Streamable HTTP MCP client to `https://folio.example.com/mcp` with the header `Authorization: Bearer <agent token>`. For local stdio clients, run the server binary with the argument `stdio` and put a single line `AGENT_TOKEN=<agent token>` in `~/.config/folio/agent.env` with permissions `0600`.

Agents fetch the injected CSS and authoring guide with `get_theme` or the resource `folio://theme`. Use `create_artifact` with `title`, `format` set to `html` or `markdown`, and `content`. Use `list_artifacts`, `get_artifact`, `update_artifact`, and `delete_artifact` to manage documents. Updates take `id` and all three document fields.

[Back to Folio](../../README.md)
