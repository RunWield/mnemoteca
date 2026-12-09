# Changelog

## v0.4.0 (2026-12-09)

### Added

- Add FTS-only mode configured via `embedding.enabled: false` in config YAML or
  `MNEMOTECA_FTS_ONLY=1` in the environment so `setup`, `add`, `update`, `search`,
  `export`, `import`, and `--agent claude` run on SQLite FTS5 without ONNX
  Runtime or embedding model downloads.

### Changed

- Rename active documentation, installer examples, configuration paths, benchmark
  reproduction commands, and integration links to Mnemoteca.
- Add an authoritative migration guide for moving from Mnemosyne to Mnemoteca,
  including macOS/Linux installer prompts, manual export/import, Windows ZIP
  migration with no compatibility shim, partial-import recovery, cleanup safety,
  and integration replacement order.
- Rename release artifacts and installer defaults to Mnemoteca. The POSIX
  installer now installs `mnemoteca` and owns the guided Mnemosyne export/import
  transition.

## v0.3.4 (2026-10-06)

### Fixed

- Allow `import --global` / `import -g` with exported JSONL files and directory
  imports without requiring `--agent`. Imported documents retain their metadata
  and vectors and are appended to the global collection.
- Download Jina's external ONNX weights alongside its model graph and detect
  incomplete model installations during setup.

### Changed

- Make the Jina v5 nano retrieval benchmark settings the fresh-install defaults:
  768-dimensional embeddings, last-token pooling, vector-BM25 fusion with a
  lexical weight of 0.10, 300 candidates, and cross-encoder reranking disabled.
- Align the example configuration, development model downloads, and setup
  documentation with Jina.
- Automatically update the Homebrew formula after release archives are verified
  and published.

Existing configuration files continue to override defaults. To switch an Arctic
embedding database to Jina, export with `--no-embeddings` and import into a fresh
database to regenerate compatible vectors.

## v0.3.3 (2026-09-16)

### Fixed

- Publish a complete `checksums.txt` covering all five macOS, Linux, and Windows
  archives. This fixes Linux installer failures caused by missing checksums.
- Keep releases in draft until every platform build, archive check, and combined
  checksum manifest succeeds, so `latest` never points at a partial release.

### Changed

- Build with Go 1.26.8 instead of 1.26.0.
- Replace the deprecated Windows MINGW64 toolchain with UCRT64 and explicitly
  statically link native compiler support libraries. Windows system DLLs and
  the separately provisioned ONNX Runtime remain runtime dependencies.
- Use `-trimpath` and `-s -w` consistently for published executables.
- Run Windows Go tests in CI, with portable home/data-directory and invalid-path
  fixtures, in addition to the extracted-binary startup and SQLite smoke test.
- Expand Windows troubleshooting guidance for Defender ASR reputation blocks.

These build and packaging changes are not a confirmed fix for Defender ASR rule
`01443614-cd74-433a-b99e-2ecdc07bfc25`. Windows releases remain unsigned unless
maintainers configure signing; acceptance on managed devices requires a retry
under the device's existing policy. `version` and `--help` do not require ONNX
Runtime or models.

## v0.2.3 (2026-06-23)

Historical entries below refer to the product name, paths, and repository links
that existed at the time of release.

### New Features

- **YAML config loading and JSON search output** — Load config from `~/.config/mnemosyne/config.yaml` with env override support. Add `-f json` output format for search. Support custom `onnx_file` in reranker config and `task_id` ONNX input for embedding models. ([c9b75a3](https://github.com/gandazgul/mnemosyne/commit/c9b75a3))
- **Vector-first BM25 fusion search** — Default search now retrieves vector candidates first, then applies in-memory BM25 reranking with blended scores. Add `--fusion`, `--bm25-weight`, `--fts-only`, `--vector-only` CLI flags. ([dc960dc](https://github.com/gandazgul/mnemosyne/commit/dc960dc))

### Bug Fixes and Improvements

- Fix unchecked `fmt.Fprintf` return values in `version.go`. ([d1ee2d7](https://github.com/gandazgul/mnemosyne/commit/d1ee2d7))
- Add logo to README header and ignore `.history/` directory. ([7298683](https://github.com/gandazgul/mnemosyne/commit/7298683))
- Publish LongMemEval full 500-question results and prune stale smoke test runs. ([80c3273](https://github.com/gandazgul/mnemosyne/commit/80c3273))
