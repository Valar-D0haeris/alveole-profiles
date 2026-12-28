# 0001 – One Go program with a local page

Date: 2026-12-23. Status: accepted.

**Context.** A first version for Windows was written in PowerShell and WPF. The aim is now a free tool for Windows, Linux and macOS that takes little space.

**Decision.** One Go program per system, with nothing else to install.
- `internal/engine` and `internal/profile` are common. Everything that depends on the system is in `internal/platform`.
- The interface is a page embedded in the program and opened in a browser window. The server listens on `127.0.0.1` only, stops with its window, and needs a one-time ticket.
- The files keep the format of the PowerShell version, so its profiles open unchanged.

**Rejected.** PowerShell everywhere (to install on Linux and macOS, interface to redo). Electron (over 100 MB for one small window). One application per system (each fix done three times).

**Consequences.** Windows comes first, then Linux, then macOS. The last two only compile and test the engine for now. A Chromium browser is preferred for the window.
