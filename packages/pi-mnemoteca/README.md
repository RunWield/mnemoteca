# pi-mnemoteca

Pi extension for **local persistent memory** using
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

Install from npm:

```bash
pi install npm:pi-mnemoteca
```

Install from the monorepo root during development:

```bash
pi install ./packages/pi-mnemoteca
```

## Upgrade from pi-mnemosyne

If you already used the old Pi extension, stop Pi agents before you change
packages.

1. Migrate CLI data first if needed. Use the
   [Mnemoteca migration guide](https://github.com/RunWield/mnemoteca/blob/main/docs/migrate-from-mnemosyne.md).
2. Install the new extension at the same scope where the old extension was
   installed:
   ```bash
   pi install npm:pi-mnemoteca
   ```
3. Verify that Pi loads the new extension and that memory tools work:
   ```bash
   pi list
   ```
   Store and recall a harmless test memory if needed.
4. Remove the old package at the matching scope:
   ```bash
   pi remove npm:pi-mnemosyne
   ```
5. Restart Pi agents.

If your old installation was project-local, run the install and remove commands
from that project. If it was user-level, use the same user-level Pi context. Do
not keep `pi-mnemoteca` and `pi-mnemosyne` active together for normal use.

Windows users must finish this replacement before restarting Pi agents. There is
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
If that name is empty or `global`, the extension uses `default`.

The project collection is initialized on `session_start`. The global collection
is created on first use of `mnemoteca add -g` or the equivalent global store
tool.

## Session behavior

On session start, the extension:

1. Stores the project working directory.
2. Checks for `.mnemoteca-debug`.
3. Initializes the project collection with `mnemoteca init`.
4. Fetches project and global core memories.
5. Caches the core-memory block.

Before each agent start, including after compaction, the extension appends the
cached core-memory block and memory-use guidance to the system prompt. Project
core memories appear before global core memories. If one core-memory query
fails, the other can still appear.

A non-core store does not invalidate the core cache. A core store and any delete
operation invalidate it, because the core-tag state can change.

## Debug files

Create `.mnemoteca-debug` in the project directory before session start to enable
debug output. The extension writes:

- `.mnemoteca-debug.log`
- `.mnemoteca-debug-prompt.txt`

Debug writes are best effort and do not stop agent execution.

## Commands taught to the agent

- Use `mnemoteca search -f plain [query]` and `mnemoteca search -g -f plain [query]` to recall relevant context before decisions.
- Core memories are strong guidance; other memories are useful, non-authoritative context. Neither overrides the user, current project docs, the applicable plan, or code as evidence of implemented behavior. Resolve conflicts against those authorities; distinguish intended requirements from delivered behavior.
- Use `mnemoteca add "memory content"` only for current durable decisions, preferences, constraints, rationale, and reusable lessons. Use `-g` for cross-project defaults. Honor explicit requests to remember something.
- Do not store routine release dates, commit hashes, completed PR inventories, one-off test counts, or task-completion receipts. Extract a durable lesson when one exists; otherwise store nothing. Completion alone does not require a memory.
- Keep history only when it explains a still-relevant decision. State the current rule directly, not an obsolete claim beside a correction. Do not present proposed work or unverified recollections as current facts.
- Correct outdated memories with `mnemoteca update [memory id] "current guidance"`, or add and verify a replacement before removing the source with `mnemoteca delete [memory id]`. Remove routine bookkeeping after retaining any durable lesson.
- Mark only critical, always-relevant guidance as core with `-t core`. Core changes injection priority, not authority. Other tags can be supplied with repeated `-t` flags.

## How it works

```text
session_start
  ├─ save cwd and derive project collection
  ├─ mnemoteca init
  └─ fetch project and global core memories

before_agent_start
  └─ append cached core memories and guidance

memory tools
  ├─ mnemoteca search
  ├─ mnemoteca add [-t core]
  └─ mnemoteca delete
```

The extension calls the `mnemoteca` executable with argument arrays. It does not
own data storage, select databases, or run migrations.
