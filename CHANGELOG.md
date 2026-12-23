# Changelog

All notable changes to StrataFS are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Indexed files are exposed to native MCP clients as tools and resources over stdio and HTTP; the daemon owns the index so MCP clients share current search results ([#27](https://github.com/neul-labs/stratafs/pull/27)).

### Fixed
- Search `sort_by=created` now sorts by creation time instead of falling back to relevance, and ascending sorts use a strict comparator with score as the tie-breaker ([#58](https://github.com/neul-labs/stratafs/issues/58)).
- The server listens on the configured API and MCP ports ([#13](https://github.com/neul-labs/stratafs/pull/13)).
- Queue worker startup, and an ambiguous column error in hybrid search ([#2](https://github.com/neul-labs/stratafs/pull/2)).

### Changed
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
