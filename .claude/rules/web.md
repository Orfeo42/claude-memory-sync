---
paths:
  - "web/**"
---

# Web SPA

`web/` is a Vite + React + TypeScript SPA with Mantine (`npm run lint|typecheck|test|build`); sigma.js + graphology draw the network and load lazily.

- Five sections in the left navbar: Overview, Inbox, Knowledge (tabs Files, Network, Insights, Cost), Activity, Settings (tabs General, Schedules, Machines, Prompts); the shell (`src/shell/`) renders the navbar and the tabs, pages never do.
- One folder per page with one named entry component: `overview/`, `inbox/`, `knowledge/{files,network,insights,cost}/`, `activity/`, `settings/{general,schedules,machines,prompts}/`.
- Shared presentational components and the `useLoad` data hook live in `src/ui/`, one module per component, no barrel file; tests of components that use Mantine render through `ui/testRender.tsx`.
- Hash routes live in `src/route.ts`: every link is built with `hrefFor`, ids and paths are one encoded component, and `useRoute` replaces old or unknown hashes with their current form.
- `src/theme.ts` owns colours, sizes and the dimmed, placeholder and error overrides that keep WCAG AA; no text below 14px.
- Old components keep their class rules under `.legacy` in `index.css`; only a page that still shows an old component wraps it in that class.
- The frontend only renders: no status derivation, filtering, sorting, counting or merging of business data; the user's choices go to the API.
- The SPA shows store paths as the API returns them and never builds one. Library and graph kind is `instructions`; the footprint page shows notes bytes per project and `instructions_bytes`; the graph has no index nodes and no `index` option; the Prompts page lists the warnings of a prompt override that still uses old terms.
- Settings params of kind `lines` (one pattern per line) render as a monospace textarea and save their text as is.
- The `sync_*` params sit in their own "Sync" section of the settings page, followed by the Machines table from `GET /api/sync/machines` (`SyncMachines.tsx`): per machine last push, whether its agent has lists, conflict mode, files sent, files received but not used, and, read-only per machine, one block per sync root (name, kind, path, send and receive lists) or "No roots configured"; saving or resetting a `sync_*` param reloads the table.
- The Machines table also shows per machine "Never" when `last_push` is `null`, an Access column (`No token`, `Active since <date>` using the rotation date when present, `Revoked <date>`), and the buttons "New token" and "Revoke" (revoke only for an active token); replacing or revoking an active token asks for confirmation first (inline `confirm` panel, never `window.confirm`), and an "Add machine" form issues a token for a new name.
- An issued token is shown once in `IssuedTokenPanel` (copy button, set as `MEMORY_TOKEN` on the machine) and lives only in component state: closing the panel discards it; never write it to `localStorage`, the URL or the console.
