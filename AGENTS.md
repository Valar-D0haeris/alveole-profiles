# Instructions for agents

- Check: `tools/ci.sh` (committed work only), or `go vet ./... && go test ./...`. Also vet with `GOOS=linux` and `GOOS=darwin`.
- Trials: `alveole --root <empty folder> ui`. Never on the real data, never by closing the user's Claude.
- Never log or display a `claude:` link: it may hold a sign-in code. Never write the Windows `UserChoice` key.
- Never write into the data of an open Claude, never copy a conversation (ADR 0003).
- Anything that depends on the system goes in `internal/platform`, with its counterpart in `platform_other.go`.
- Texts: both languages in `internal/i18n`. In the page, only `textContent`, never `innerHTML`.
- Console programs start with `console`, not `os/exec`, which cuts them from the keyboard.
- Never `--no-verify`, never publish the `ci-local` status by hand (ADR 0002).
