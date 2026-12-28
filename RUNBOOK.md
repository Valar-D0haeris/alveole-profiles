# Runbook

First look at `launch.log` in the data folder (`%LOCALAPPDATA%\Alveole`, or `~/.local/share/alveole` on Linux).

| Symptom | Cause and remedy |
|---|---|
| Signing in opens another Claude | Links are not connected: **Connect links**, then choose Alvéole for `claude`. |
| Projects do not show in a profile | They are added while it is closed: quit it, also near the clock, then open it again. A new profile must be signed in once first. |
| “Unknown way: nothing was written” | Claude Desktop changed its files. Nothing is damaged; an update of Alvéole is needed. |
| Synchronization brought unwanted sessions | **Undo last synchronization**. |
| “Still used by …” when deleting | Quit the named programs, including the icon near the clock. |
| The Chrome extension talks to the wrong Claude | Open any profile again: Alvéole gives the extension back to the usual Claude. |
| Linux: Claude asks to sign in at each start | No unlocked keyring: install `gnome-keyring` ([Claude help](https://code.claude.com/docs/en/desktop-linux)). |
| `profiles.json` is damaged | Replace it with `profiles.json.bak`. |

**Going back to an earlier version**: run the earlier `alveole.exe` and accept the installation. The profiles are kept.

**Removing**: `alveole.exe uninstall`, then delete the data folder if the profiles are no longer needed (this erases their sign-ins).

**Release** (Windows): `go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=X.Y.Z" -o dist/alveole.exe .`
