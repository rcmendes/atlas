---
topology: single
isolation: worktree
verify: go test ./...
glossary: GLOSSARY.md
adr: docs/adr/
standards:
  - language: go
    source: preset
design: []
---
Single Go repo; glossary at the root, ADRs in docs/adr/.
