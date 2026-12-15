---
paths:
  - "web/**"
---

# Web SPA

`web/` is a Vite + React + TypeScript SPA (pages: knowledge, library, proposals, changes, runs, prompts, settings, footprint, graph — sigma.js + graphology, lazy-loaded; `npm run lint|typecheck|test|build`).

- Settings params of kind `lines` (one pattern per line) render as a monospace textarea and save their text as is.
- The `sync_*` params sit in their own "Sync" section of the settings page, followed by the Machines table from `GET /api/sync/machines` (`SyncMachines.tsx`): per machine last push, whether its agent has lists, conflict mode, files sent, files received but not used, and, read-only per machine, one block per sync root (name, kind, path, send and receive lists) or "No roots configured"; saving or resetting a `sync_*` param reloads the table.
