# 0003 – Share projects without copying conversations

Date: 2026-12-23. Status: accepted (taken over from the PowerShell version).

**Context.** Claude Desktop keeps a small record per session; the conversation itself is stored by Claude Code in its own folder.

**Decision.**
- Profiles that share projects use the usual Claude Code folder, so conversations exist once. Only the small records and the environments travel, without their caches.
- The most recent record wins. A session deleted in one place does not come back.
- Nothing is ever written into the data of a Claude that is open.
- Each write to the usual Claude is backed up, and can be undone in one step.

**Consequences.** The same session must not be used in two Claudes at once. These files are internal to Claude Desktop: an unknown format stops the operation before any write.
