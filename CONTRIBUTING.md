# Contributing

Thanks for your interest in contributing. This project is part of an active development portfolio; APIs and behavior may change between releases. Issues and PRs are welcome.

## Reporting issues

When opening an issue, please include:

- The version (or commit) you're on
- Your platform / language runtime version
- A minimal reproduction
- What you expected vs. what happened

If you have a fix or workaround, mention it — even partial information helps.

## Pull requests

1. **Fork** the repository and create a feature branch from `main`.
2. **Make focused changes**: keep each PR scoped to one logical change.
3. **Add tests** for new behavior or bug fixes when there's a reasonable place to put them.
4. **Run existing tests** locally and ensure they pass.
5. **Write a clear commit message** that explains *why* the change is needed, not just *what* changed.
6. **Open a PR** with a description that covers motivation, approach, and any tradeoffs.

Smaller, well-described PRs are merged faster than large multi-purpose ones.

## Code style

- Match the existing style in the file you're editing.
- If the repo has a formatter or linter configured (`rustfmt`, `black`, `prettier`, etc.), run it before pushing.
- Add type annotations where the language supports them.
- Avoid drive-by reformatting unrelated code in the same PR.

## Tests

- Add tests for new behavior when there's a reasonable place to put them.
- Update tests that the change breaks rather than deleting them; if behavior is genuinely deprecated, document why in the PR.

## Documentation

- Update the README or docs site (`documentation/`) when public behavior changes.
- New features that are reachable from the public API need at least a one-paragraph note.

## Areas that need help

- Documentation polish and missing examples
- Test coverage on edge cases
- Platform-specific bug reports
- Real-world usage notes

## Code of conduct

- Be respectful and constructive.
- Focus on technical merit.
- Help others learn and improve.
- Don't tolerate harassment.

## Questions

Open an issue tagged `question` if you're unsure about:

- Whether a contribution is in scope
- How to set up the development environment
- Architecture or design decisions
- Whether a feature is planned

For anything else, open an issue or start a thread in [Discussions](https://github.com/neul-labs/stratafs/discussions). Security reports go through [private vulnerability reporting](https://github.com/neul-labs/stratafs/security/advisories/new) (see `SECURITY.md`).

## Releasing

1. Move the `[Unreleased]` entries in `CHANGELOG.md` into a new `## [X.Y.Z] - YYYY-MM-DD` section and update the compare links at the bottom.
2. Tag `vX.Y.Z` and push the tag (`git tag vX.Y.Z && git push origin vX.Y.Z`).
3. The release workflow builds the binaries and the Docker image, creates the GitHub Release with that `CHANGELOG.md` section as its notes, then publishes to PyPI and npm. If the section is missing, the Docker and release jobs fail and nothing is published.

## Finding something to work on

Open work for this project is on the Neul Labs public roadmap board: https://github.com/orgs/neul-labs/projects/1 (filter by the `stratafs` repository). Each item has a priority (P0 to P2) and a size (S is under two hours, M is about a day, L is several days).

- `good first issue`: small and self-contained, a good way to learn the codebase
- `help wanted`: the maintainers would welcome a contribution
- `agent-ready`: names the files involved and has "Done when" criteria, so it suits a coding agent

Comment on an issue to claim it before you start, so nobody duplicates the work. Ask questions in this repository's [Q&A discussions](https://github.com/neul-labs/stratafs/discussions/categories/q-a).

If you'd like ongoing guidance while you contribute, see the [Open Source Mentorship Programme](https://github.com/orgs/neul-labs/discussions/1). The organization-wide [contributing guide](https://github.com/neul-labs/.github/blob/main/CONTRIBUTING.md) and [code of conduct](https://github.com/neul-labs/.github/blob/main/CODE_OF_CONDUCT.md) also apply.
