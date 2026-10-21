# Repository and package maintenance

The Go CLI stays at the repository root. Agent integrations live in ordinary
directories under `packages/`; there are no submodules or separate checkouts to
initialize.

| Directory | Distribution |
| --- | --- |
| Root (`main.go`, `cmd/`, `internal/`) | Mnemoteca CLI releases and Homebrew |
| `packages/claudecode-mnemoteca` | Claude Code skill; private npm workspace, not published to npm |
| `packages/opencode-mnemoteca` | Existing `opencode-mnemoteca` npm package |
| `packages/pi-mnemoteca` | Existing `pi-mnemoteca` npm package |

## Development

Use Go and Task for the CLI as before. Use Node.js 24 or later and npm for the
integration workspaces:

```sh
npm ci
task ci
```

The root `package-lock.json` owns the JavaScript dependency graph. Do not create
package-level lockfiles. `npm run ci` checks types, builds OpenCode, runs both
plugin test suites, checks npm package contents, and tests the Claude installer
with a disposable home directory. `task ci` includes the CLI and package checks.
CI runs the existing CLI platform matrix and a separate integration job.

For a single integration, use `npm test --workspace pi-mnemoteca` or
`npm run build --workspace opencode-mnemoteca` from the root.

## Releases

The CLI keeps its `v*` release tags and existing binary release workflow. npm
package versions remain independent. Publishing a CLI release does not publish
either npm package or change its version.

To release a plugin, update its `package.json` version and the root lockfile,
validate, commit, and push to `main`. Run the **Publish npm plugin** workflow
(`npm-publish.yml`) from `main` and select the package. The workflow validates
the complete integration suite and publishes only the selected workspace with
provenance. An already published version cannot be replaced; increment its
version for new bytes. No plugin GitHub Release or tag is required.

Before the first npm publication from this repository, add a GitHub trusted
publisher to **each** existing npm package:

- Organization: `RunWield`
- Repository: `mnemoteca`
- Workflow filename: `npm-publish.yml`
- Environment: leave unset

This is configured in npm package settings by a package maintainer. Repository
transfers do not update npm trust automatically. Once the new publisher is
verified, remove the old standalone repository's publisher. See
[npm trusted publishing](https://docs.npmjs.com/trusted-publishers/).

## Moving existing users

The CLI executable, config locations, database, and existing npm package names
are unchanged. `opencode-mnemoteca` and `pi-mnemoteca` installations keep using
their existing npm names. Existing CLI releases retain their original tags and
assets when the repository moves to `RunWield/mnemoteca`; GitHub redirects old
repository and Git URLs.

Claude skill users should reinstall from the monorepo at the same agent and
scope so their saved update source changes. For an existing global Claude Code
installation:

```sh
npx skills@latest add https://github.com/RunWield/mnemoteca/tree/main/packages/claudecode-mnemoteca/skills/mnemoteca --agent claude-code --global
```

Omit `--global` for a project installation. Local development references to
standalone plugins should point to the corresponding `packages/*` directory.
Repository history retains the imported plugin ancestry. The old repositories
are historical sources, not dependencies of the monorepo.

The external Context7 listing has its own registration. Its existing
`context7.json` registration is retained until the listing is transferred there;
changing the GitHub owner alone does not establish a new Context7 registration.
