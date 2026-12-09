# The Catalog is plain files committed to a catalog repository

Atlas writes the Catalog as Markdown and JSON files committed to a dedicated catalog repository, rebuilt by a scheduled CI job, instead of keeping it in a local index served over MCP. Agents run in different harnesses (Claude Code, Codex, Devin), and Devin runs remotely, so it cannot reach an MCP server on a developer's laptop. Files in git are something every harness can read, and they are versioned and reviewable. A CLI or MCP server, if added, reads these files and never replaces them.
