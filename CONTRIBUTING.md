# Contributing

1. `git config core.hooksPath .githooks` — every push is then checked by `tools/ci.sh` (needs Bash; Git for Windows has it).
2. One branch and one small pull request per idea. [Conventional Commits](https://www.conventionalcommits.org).
3. A bug fix starts with a test that fails.
4. Texts go in both `internal/i18n/en.json` and `fr.json`; a test compares them.

To try without installing or touching your data: `alveole --root <empty folder> ui`.

**Most wanted**: people to test Linux with a real account ([what to confirm](docs/adr/0004-linux.md)), and macOS (`internal/platform/platform_other.go` lists what is missing).

Not accepted: sharing one account between people, going around usage limits, reading or moving sign-in tokens, the Claude or Anthropic logos.
