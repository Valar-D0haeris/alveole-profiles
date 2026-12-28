# Architecture

A **profile** is a separate data folder for Claude Desktop (`--user-data-dir`), with its own sign-in, icon and shortcut.

```
main.go            commands: (none) = window, launch, link, install, uninstall, version
internal/ui        local page and its server        ─┐
internal/app       what the user can do              ├─ common
internal/engine    projects shared between profiles  │
internal/profile   list of profiles, with a lock     │
internal/fsx       atomic writes, safe reads         │
internal/icon      hexagon icons   internal/i18n     ─┘
internal/platform  finding and starting Claude, windows, shortcuts, links, processes
```

## Data

By default `%LOCALAPPDATA%\Alveole`, or `~/.local/share/alveole` on Linux; `--root` chooses another folder.

| Path | Content |
|---|---|
| `profiles.json` (`.bak`) | list of profiles; no secret |
| `profiles/<id>/desktop` | data of Claude Desktop, sign-in included |
| `profiles/<id>/code` | Claude Code for a profile that shares nothing, and for the terminal |
| `profiles/<id>/web` | browser reserved for the profile |
| `launch.log` | openings and synchronizations; never a link |
| `app` | the installed program |

## Flows

- **Opening**: shared projects are updated if the profile is closed, then Claude starts. A failed update never prevents opening. The program stays a few seconds to give the window its icon.
- **`claude:` link** (sign-in): no profile open → usual Claude; otherwise the user chooses.
- **Synchronize**: the usual Claude is closed with the user's agreement, updated, reopened.

## Security

- The page listens on `127.0.0.1`, on a random port. It needs a ticket used once, then a `HttpOnly`, `SameSite=Strict` cookie. Host and Origin are checked. Strict content policy, no outside resource.
- `claude:` links may hold a sign-in code: they are checked against a strict list of characters, passed after `--`, never logged, never sent to the page.
- Alvéole never reads or moves the sign-ins of Claude. It sends nothing over the network.
- `CLAUDE*`, `ANTHROPIC*` and `ELECTRON*` variables are not passed on to the programs it starts.
