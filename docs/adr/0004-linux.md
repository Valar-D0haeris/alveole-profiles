# 0004 – What the Linux version does, and does not

Date: 2026-12-23. Status: accepted.

**Observed** with the official package 19.56994.1 on Ubuntu 24.04 (WSL 2), without a signed-in account:

- `--user-data-dir` gives a separate Claude, and a second start with the same folder joins the first. The usual data is in `~/.config/Claude`.
- Claude rewrites its command line, with spaces between the arguments, and its environment is no longer readable from outside.
- It gives its windows the identity `com.anthropic.Claude` whatever `--class` or `CHROME_DESKTOP` say.
- It leaves the user's choice for `claude:` links alone.

**Decisions.**

- Profiles have their own entry and icon in the menu, but share Claude's icon in the dock. Wayland does not let another program change it, and patching Claude is out of the question.
- A `.desktop` file that names a link type is enough to receive its links when nothing else is chosen. Ours names it only once the user presses **Connect links**; uninstalling gives them back to Claude.
- The terminal gets its environment from a small script: some terminals are started by a service that ignores ours.
- Browsers installed by snap cannot write in our folder: they are not used for profiles.

**To confirm by users, with a real account**: sharing projects, sign-in links, the Chrome extension with several Claudes open, GNOME and KDE desktops. Until then the Linux version is a beta.
