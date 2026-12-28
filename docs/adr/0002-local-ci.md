# 0002 – Checks run on the developer's computer

Date: 2026-12-23. Status: accepted, until the repository is public.

**Context.** GitHub Actions is not available to this private repository (billing). It is free for public ones.

**Decision.** The `pre-push` hook runs `tools/ci.sh` on a clean copy of the commit. A failure stops the push; a success is shown on GitHub as `ci-local`. The same script runs on GitHub Actions, by hand for now.

**Consequences.** On Windows, the Linux tests also run in WSL when it is available; otherwise the check says they were skipped. Before a release, or once public, tests must also pass on macOS. Never use `--no-verify`, never publish `ci-local` by hand.
