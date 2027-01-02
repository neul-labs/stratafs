# Changelog

All notable changes to StrataFS are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Indexed files are exposed to native MCP clients as tools and resources over stdio and HTTP; the daemon owns the index so MCP clients share current search results ([#27](https://github.com/neul-labs/stratafs/pull/27)).

### Fixed
- Native MCP `get_document` now limits `file.content` to 20,000 Unicode characters by default, accepts a `max_chars` override, flags clipped text with `truncated`, and returns chunks only when `include_chunks` is enabled ([#72](https://github.com/neul-labs/stratafs/issues/72)).
- Separator, sentence and token chunks report byte ranges in the original source, including whitespace between parts ([#8](https://github.com/neul-labs/stratafs/issues/8)).
- Faceted search counts matching files once across indexed sources, correcting total results and pagination ([#55](https://github.com/neul-labs/stratafs/issues/55)).
- HTML indexing decodes entities and excludes comments and hidden script, style, and noscript content ([#67](https://github.com/neul-labs/stratafs/issues/67)).
- Hybrid, vector and weighted search now apply `SearchFilters` (extension, directory, size and modification date), not just faceted and full-text search ([#87](https://github.com/neul-labs/stratafs/issues/87)).
- `stratafs search --mode` accepts `faceted` and `weighted`, and rejects an unknown mode instead of running a hybrid search ([#62](https://github.com/neul-labs/stratafs/issues/62)).
- `ChunkerFactory.AvailableStrategies` and `ParserRegistry.GetSupportedExtensions` now return their results sorted, so output is stable across calls.
- Full-text search now filters chunks by file extension, size and modification time, and counts only matching chunks ([#56](https://github.com/neul-labs/stratafs/issues/56)).
- Sentence chunks preserve their original ending punctuation ([#54](https://github.com/neul-labs/stratafs/issues/54)).
- The extensions filter accepts extensions without a dot and in any case, so `extensions=go,md` from the docs finds files ([#50](https://github.com/neul-labs/stratafs/issues/50)).
- The simple chunker no longer repeats the same chunk forever when `overlap_size` is not smaller than `chunk_size` ([#52](https://github.com/neul-labs/stratafs/issues/52)).
- Failed embeddings no longer leave a blocked chunk producer holding the parsed file in memory ([#75](https://github.com/neul-labs/stratafs/issues/75)).
- The server listens on the configured API and MCP ports ([#13](https://github.com/neul-labs/stratafs/pull/13)).
- `stratafs search --json` prints only the JSON document, so it can be piped into `jq` ([#61](https://github.com/neul-labs/stratafs/issues/61)).
- Queue worker startup, and an ambiguous column error in hybrid search ([#2](https://github.com/neul-labs/stratafs/pull/2)).

### Changed
- Docs and README no longer present the GCS and Azure backends as working; they are marked planned and not implemented.
- The Documentation workflow no longer deploys to GitHub Pages ([#28](https://github.com/neul-labs/stratafs/pull/28)).

## [0.2.1] - 2026-05-16

### Fixed
- Windows build (WinFsp mount options).
- `docker run` arguments are passed to `stratafs` (the image uses `ENTRYPOINT` instead of `CMD`).
- Release builds for macOS (ONNX Runtime download) and Docker.

## [0.2.0] - 2026-05-14

### Added
- First tagged release: a local semantic filesystem that indexes files from local and remote sources into per-source SQLite databases with FTS5 and `sqlite-vec`, and answers natural-language queries with hybrid search.
- Modular parsers and chunking, remote filesystems, an HTTP API and an MCP server.
- Desktop UI, installers, and npm and PyPI packages.

[Unreleased]: https://github.com/neul-labs/stratafs/compare/v0.2.1...HEAD
[0.2.1]: https://github.com/neul-labs/stratafs/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/neul-labs/stratafs/releases/tag/v0.2.0
