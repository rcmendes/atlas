---
status: superseded in part by ADR-0006 (the Map can also live inside a Workspace Repository)
---

# The Map is plain files committed to a Map repository

Atlas writes the Map as Markdown and JSON files committed to a dedicated Map repository, rebuilt by a scheduled CI job, instead of each developer building a local index served over MCP. Agents run in different harnesses (Claude Code, Codex, Devin), and every one of them can read files, while MCP setup differs per harness. A shared, versioned Map means it is built once rather than on every machine, Unit profiles written by one person's agent reach everyone, and changes are reviewable in git history. A CLI or MCP server, if added, reads these files and never replaces them.

A solo user may use the same plain-file layout without a git remote. That local-only mode does not replace the shared Map repository decision for a team: it trades sharing, reviewable history and CI refresh for a zero-setup personal Map. The installed skill must say the Map is local-only, skip clone/pull and commit/push, and use the scan-time marker recorded beside the Map for freshness. The marker keeps constant content and carries the time as its file modification time, preserving deterministic Map diffs.
