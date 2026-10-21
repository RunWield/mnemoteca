# opencode-mnemoteca

OpenCode plugin for **local persistent memory** using
[Mnemoteca](https://github.com/RunWield/mnemoteca). It gives your AI coding
agent memory that persists across sessions. It is offline and does not use cloud
APIs.

## Prerequisites

Install the `mnemoteca` binary first:

```bash
curl -fsSL https://raw.githubusercontent.com/RunWield/mnemoteca/main/install.sh | sh
mnemoteca setup
```

See the [Mnemoteca README](https://github.com/RunWield/mnemoteca#installation)
for detailed setup instructions. On first use, Mnemoteca downloads its ML models,
approximately 500 MB one time.

Make sure the `mnemoteca` binary is in your `PATH`.

## Installation

Add the plugin to your OpenCode configuration:

```json
{
  "plugin": ["opencode-mnemoteca"]
}
```

For local development, run these from the monorepo root:

```bash
npm ci
npm run build --workspace opencode-mnemoteca
```

## Upgrade from opencode-mnemosyne

If you already used the old OpenCode plugin, stop OpenCode before you change the
configuration.

1. Migrate CLI data first if needed. Use the
   [Mnemoteca migration guide](https://github.com/RunWield/mnemoteca/blob/main/docs/migrate-from-mnemosyne.md).
2. Add `opencode-mnemoteca` to the same OpenCode configuration scope that used
   `opencode-mnemosyne`.
3. Restart OpenCode and verify that the memory tools work. Store and recall a
   harmless test memory if needed.
4. Remove `opencode-mnemosyne` from that same configuration scope.
5. Restart OpenCode again.

Do not load the old and new plugins together for normal use. The agent-facing
`memory_*` tool names stay stable; only the plugin package and CLI command names
change.

Windows users must finish this replacement before restarting OpenCode. There is
no Windows `mnemosyne` compatibility shim, alias, copied executable, or renamed
executable.

## Memory tools

The agent-facing tool names stay stable. They describe memory capabilities, not
product branding.

| Tool | Purpose |
| --- | --- |
| `memory_recall` | Search project memory. |
| `memory_recall_global` | Search global memory. |
| `memory_store` | Store a project memory. Set `core=true` to tag it as core. |
| `memory_store_global` | Store a global memory. Set `core=true` to tag it as core. |
| `memory_delete` | Delete a memory by the numeric document ID shown in recall or list output. |

Project memory uses a collection name derived from the project directory name.
If that name is empty or `global`, the plugin uses `default`.

The project collection is initialized when the plugin loads. The global
collection is created on first use of `mnemoteca add -g` or the equivalent
global store tool.

## Commands taught to the agent

- Use `mnemoteca search -f plain [query]` and `mnemoteca search -g -f plain [query]` to recall relevant context before decisions.
- Core memories are strong guidance; other memories are useful, non-authoritative context. Neither overrides the user, current project docs, the applicable plan, or code as evidence of implemented behavior. Resolve conflicts against those authorities; distinguish intended requirements from delivered behavior.
- Use `mnemoteca add "memory content"` only for current durable decisions, preferences, constraints, rationale, and reusable lessons. Use `-g` for cross-project defaults. Honor explicit requests to remember something.
- Do not store routine release dates, commit hashes, completed PR inventories, one-off test counts, or task-completion receipts. Extract a durable lesson when one exists; otherwise store nothing. Completion alone does not require a memory.
- Keep history only when it explains a still-relevant decision. State the current rule directly, not an obsolete claim beside a correction. Do not present proposed work or unverified recollections as current facts.
- Correct outdated memories with `mnemoteca update [memory id] "current guidance"`, or add and verify a replacement before removing the source with `mnemoteca delete [memory id]`. Remove routine bookkeeping after retaining any durable lesson.
- Mark only critical, always-relevant guidance as core with `-t core`. Core changes injection priority, not authority. Other tags can be supplied with repeated `-t` flags.

## How it works

Mnemoteca is a local document store with hybrid search:

- SQLite storage on your machine.
- BM25 plus vector search.
- Local ONNX Runtime inference.
- No cloud API calls.

The plugin calls the `mnemoteca` executable with argument arrays. It does not
own data storage, select databases, or run migrations.
