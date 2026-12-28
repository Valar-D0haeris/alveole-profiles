# Alvéole

One separate Claude Desktop per account, side by side on the same computer. [Français](README.fr.md)

> Unofficial project, not affiliated with or endorsed by Anthropic. “Claude” is a trademark of Anthropic. Each account remains subject to its own terms; Alvéole does not share accounts and does not change their limits.

- **Separate**: each profile has its own sign-in, settings, icon and shortcut.
- **Same projects, if you wish**: choose the Claude Code projects to show in a profile. Conversations are not duplicated.
- **Everywhere**: desktop app, claude.ai in a browser window of its own, Claude Code in a terminal.
- **Light**: one program of about 9 MB. No service, no telemetry, nothing sent over the network.

| System | State |
|---|---|
| Windows 10, 11 | in development, usable |
| Ubuntu 22.04+, Debian 12+ | beta: tested without a signed-in account, [testers welcome](docs/adr/0004-linux.md) |
| macOS | planned; only the common engine compiles for now |

## Install (Windows)

With [Go](https://go.dev/dl/) and [Claude Desktop](https://claude.ai/download) installed:

```powershell
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/alveole.exe .
```

```powershell
.\dist\alveole.exe
```

Accept the installation, create a profile, open it and sign in. To sign in through the browser, first press **Connect links**.

## Install (Linux, beta)

With [Go](https://go.dev/dl/) and [Claude Desktop](https://code.claude.com/docs/en/desktop-linux) installed:

```bash
go build -trimpath -ldflags "-s -w" -o dist/alveole . && ./dist/alveole install
```

Then open Alvéole from the applications menu. On Linux, profiles share Claude's icon in the dock.

## Coming from the PowerShell version

Its profiles open unchanged:

```powershell
.\dist\alveole.exe --root C:\ClaudeProfiles
```

## Good to know

- Do not open the same session in two Claudes at once.
- Archive a shared session rather than deleting it: deleting probably erases the conversation everywhere.
- Projects are updated when a profile opens, not while it is open.

![Separate profiles, fictional data](docs/assets/schema-profils.svg)

> Binaries are not code-signed yet. Building from source (above) is the recommended path.
>
> Author portfolio: https://adam.digitaladams.eu — contact: portfolio@digitaladams.eu

More: [how it works](ARCHITECTURE.md) · [problems](RUNBOOK.md) · [contributing](CONTRIBUTING.md) · [security](SECURITY.md)

[MIT](LICENSE) license.
