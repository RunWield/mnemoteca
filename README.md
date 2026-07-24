# pi-mnemosyne

Pi extension for **local persistent memory** using [Mnemosyne](https://github.com/gandazgul/mnemosyne). Gives your AI coding agent memory that persists across sessions — entirely offline, no cloud APIs.

## Prerequisites

Install the mnemosyne binary first:

```bash
# From source (requires Go 1.21+, GCC, Task)
git clone https://github.com/gandazgul/mnemosyne.git
cd mnemosyne
task install
```

See the [mnemosyne README](https://github.com/gandazgul/mnemosyne#quick-start) for detailed setup instructions. On first use, mnemosyne will automatically download its ML models (~500 MB one-time).

## Install

```bash
# From npm (when published)
pi install npm:pi-mnemosyne

# From local path (for development)
pi install ./pi-mnemosyne
```

## What it does

### Core Memories

Core memories are tagged with `core` and **automatically injected into the system prompt** at the start of every session (and after compaction). They work like `AGENTS.md` — always-available context that the agent can reference without explicitly searching.

Use core memories for:
- Project architecture and key conventions
- Important user preferences
- Critical decisions that should never be forgotten

**Keep core memories lean** — they're injected into every prompt and consume context tokens.

### Tools

The extension registers five tools available to the AI agent:

| Tool | Description |
|------|-------------|
| `memory_recall` | Search project memory for relevant context and past decisions |
| `memory_recall_global` | Search global memory for cross-project preferences |
| `memory_store` | Store a project-scoped memory (optionally as `core`) |
| `memory_store_global` | Store a cross-project memory (optionally as `core`) |
| `memory_delete` | Delete an outdated memory by its document ID |

### Memory Scoping

| Scope | Collection | Persists across |
|-------|-----------|-----------------|
| Project | `<directory-name>` | Sessions in the same project |
| Global | `global` | All projects |
| Core (project) | `<directory-name>` (tagged `core`) | Sessions + injected into system prompt |
| Core (global) | `global` (tagged `core`) | All projects + injected into system prompt |

The project collection is auto-initialized when the extension loads. The global collection is created on first use of `mnemosyne add -g` or the equivalent global store tool.

## Memory System (recommended)

For best results, add this to your project or global agent instructions so the agent uses memory proactively from the start of each session:

```markdown
## Memory System

- Use `mnemosyne search -f plain [query]` and `mnemosyne search -g -f plain [query]` to search relevant memories. Use this before making any decisions or taking any actions.
- After significant decisions, use `mnemosyne add "memory content"` to save a concise fact you want to remember. Also do this if the user explicitly asks you to remember something. Use `mnemosyne add -g "memory content"` for cross-project preferences.
- Delete contradicted memories with `mnemosyne delete [memory id]` after storing updated ones with `mnemosyne add ...` or `mnemosyne add -g ...`.
- Mark critical, always-relevant context as core with `-t core`, but use it sparingly. You can also use other tags with repeated `-t` flags, such as `mnemosyne add "database is sqlite" -t core -t tech-stack`.
- When you are done with a session, store any memories that you think are relevant to the user and the project. This will help you recall important information in future sessions.
```

## How it works

Mnemosyne is a local document store with hybrid search:
- **Full-text search** (SQLite FTS5, BM25 ranking)
- **Vector search** (sqlite-vec, cosine similarity with snowflake-arctic-embed-m-v1.5)
- **Reciprocal Rank Fusion** combines both for best results

All ML inference runs locally via ONNX Runtime. Your memories never leave your machine.

### Architecture

```
Session start
  │
  ├─► Auto-init project collection (mnemosyne init)
  └─► Fetch core memories (local + global, tagged "core")
      │
      ▼
  Cached in memory
      │
Each turn (before_agent_start)
  │
  └─► Append cached core memories to system prompt
      (provider-cached, survives compaction)

Agent uses memory commands
  │
  ├─► Search project/global memory → mnemosyne search / mnemosyne search -g
  ├─► Store project/global memory → mnemosyne add / mnemosyne add -g [-t core]
  │     └─► If core memory changes → invalidate cache (re-fetched next turn)
  └─► Delete memory → mnemosyne delete
        └─► Invalidate cache (re-fetched next turn)
```

## Development

```bash
# Link locally for development
pi install ./pi-mnemosyne

# Check it's installed
pi list

# Start pi — the extension loads automatically
pi
```

The extension uses TypeScript with pi's built-in jiti loader — no build step required.

## License

MIT
