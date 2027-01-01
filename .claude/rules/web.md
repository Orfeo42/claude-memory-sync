---
paths:
  - "web/**"
---

# Web SPA

`web/` is a Vite + React + TypeScript SPA with Mantine (`npm run lint|typecheck|test|build`); sigma.js + graphology draw the network. Synth serves the built files, and `npm run dev` proxies `/api` to `SYNTH_URL`.

## Sections, routes, loading

- Five sections in the left navbar: Overview, Inbox, Knowledge (tabs Files, Network, Insights, Cost), Activity, Settings (tabs General, Flows, Machines; a prompt page keeps the Flows tab active); the shell (`src/shell/`) renders the navbar, the colour scheme control, the "Log out" link and the tabs, pages never do.
- "Log out" shows below the colour scheme control only when `GET /api/session` sends a non-empty `logout_url`; it is a plain `<a href>` to that server path, not a hash route, so `beforeunload` still guards unsaved work. While loading or on a failed load there is no link and no error.
- On a 401 `src/api.ts` asks `src/session.ts`, which calls `GET /oauth2/auth` (oauth2-proxy, never the app). Only a 401 from it means the session ended: unsaved drafts are written to `sessionStorage` and the page reloads once, which leads to the login and back; failed calls stay pending. Any other answer keeps the normal problem message.
- A reload less than 10 seconds after the last one is not repeated (the time is kept in memory and in `sessionStorage`); the call fails with "Your session has ended. Log in again in a new tab, then retry here: reloading loses unsaved changes.". If a draft cannot be stored the call fails the same way, and the reload keeps the leave warning.
- A hidden tab does not leave: the check waits until the tab is visible and only then asks the proxy, so a login page never goes stale in the background.
- A restored chat whose last message is from the user returns that text to the input (`returnUnanswered`), so it does not look sent.
- The login drops the URL hash, and a page load with an ended session reaches it without any API call, so `useRoute` stores the hash of the page it renders (`rememberView`; not the address, which already holds the target while the discard question is open) and `restoreView()` puts it back before rendering when the address has none.
- An editor with a `LeaveGuard` also calls `ui/useSessionDraft` with a name unique within the page address (the hash is not part of the key, so add the record id), its unsaved value or `undefined`, and a restore function that checks the stored shape. An editor that is closed by default also opens itself when `hasDraft` finds its entry. Secrets are never stored.
- One folder per page with one named entry component: `overview/`, `inbox/`, `knowledge/{files,network,insights,cost}/`, `activity/`, `settings/{general,flows,machines,prompts}/`; only shared modules sit directly under `src/`.
- Every page is loaded with `React.lazy` in `App.tsx` behind one `Suspense` with `ui/Loading` as fallback; keep a new page lazy so the entry chunk stays under Vite's 500 kB warning, and do not raise the limit.
- `ui/PageBoundary` wraps that `Suspense` inside the shell: a page that cannot load (a stale chunk after a deploy, which synth answers with `index.html`) or throws shows "This page could not be loaded" with Reload, the navbar stays usable and a route change resets it. A stale chunk never reloads by itself; the boundary calls `checkSession()`, which reloads only when the session ended (the proxy then redirects `/assets/*` to the login).
- Hash routes live in `src/route.ts`: `#/overview`, `#/inbox[/<id>]`, `#/knowledge/{files[/<path>],network[/<id>],insights,cost}`, `#/activity[/<run id>]`, `#/activity/sessions[/<id>[/<log>/<entry>]]` (a place in a session; an invalid one opens the session without it), `#/activity/repeated[/<id>]`, `#/activity/habits[/<habit id>|none|not-corrections]`, `#/settings/{general,flows[/<flow>],machines,prompts/<name>}`.
- Every link is built with `hrefFor`, ids and paths are one encoded component, and `useRoute` replaces old or unknown hashes (`proposals`, `library`, `graph`, `footprint`, `runs`, `changes`, `prompts`, `settings/schedules`, `settings/prompts` without a name, `knowledge/<topic id>`) with their current form.
- `index.html` sets `data-mantine-color-scheme` before the app loads, so a dark user sees no white page; the inline script repeats Mantine's `ColorSchemeScript` with default `auto` and its localStorage key `mantine-color-scheme-value`, so change them together.

## Shared parts and styling

- Shared presentational components and hooks live in `src/ui/`, one module per component, no barrel file; tests of components that use Mantine render through `ui/testRender.tsx`.
- `useLoad` returns `loading`, `error` with `retry`, or `ready` with `data`, `reloading`, `reloadError` and `reload`; a failed reload keeps the old data and sets `reloadError`, which the page shows with `ReloadAlert`; after a deps change the old data stays with `reloading` until the new load settles, and a failure then drops it.
- Anything typed or generated that leaving would lose renders `ui/LeaveGuard` with `unsaved`, plus `within` when moves inside one section keep it (the Inbox chats). While one is unsaved, a `hashchange` leaves `useRoute` on the hash it rendered and one `ui/DiscardModal` asks: Discard renders whatever the address holds by then, Keep (also Escape or a click outside) pushes the rendered hash as a new entry, and moving back to the rendered hash withdraws the question. `beforeunload` is set only while unsaved. There is no history index and no `history.go`: do not add one, moves between equal URLs fire no `hashchange`.
- `ui/BackLink` is the one back link (arrow icon and text), used by the flow page, the prompt page and the file view.
- `useAutoReload(reload, interval)` polls only while the tab is visible and reloads at once when an overdue tab becomes visible; passing `null` stops it.
- `ui/textDiff` builds a unified diff of two texts for `ui/Diff`; diffs the API already sends go to `ui/Diff` as they are.
- `ui/names` is the one place that turns flow names, keys and project keys into words (`flowName`, `flowDescription`, `keyInWords`, `projectLabel`).
- Destructive actions confirm in a modal (`ui/ConfirmButton`), never with `window.confirm`.
- `src/theme.ts` owns colours, sizes and the dimmed, placeholder and error overrides that keep WCAG AA; no text below 14px; there is no global stylesheet besides Mantine's, component styles are CSS modules next to the component.
- `src/theme.ts` also sets `keepMountedMode` `display-none` for all `Tabs`: Mantine's default pauses the effects of a hidden panel, which would switch off a `LeaveGuard` inside it.

## Binding rules

- The frontend only renders: no status derivation, filtering, sorting, counting or merging of business data; the user's choices go to the API.
- Presentation-only shaping is allowed on what the API sent: grouping settings by their `section`, collapsing a long step list to the failed and lossy steps, ranking projects for legend colours, ordering neighbour labels to hide overlaps.
- The SPA shows store paths as the API returns them and never builds one.
- Library and graph kind is `instructions`; the Cost page shows notes bytes per project and `instructions_bytes`; the graph has no index nodes and no `index` option.
- Secrets (the Claude token, an issued machine token) live only in component state: never write them to `localStorage`, the URL or the console.

## Pages

- Overview reads `GET /api/overview`: what needs attention, flows, machines, store figures and latest changes, with run now per flow.
- Inbox lists proposals by the status chosen (sent to the API) beside the open one, as two steps on a narrow screen; a proposal is approved, rejected with an optional reason, retried, discussed in a chat and given the chat's revision; a running one is polled.
- Files searches through `POST /api/graph/search` (text, filters, sort, pages); a file view shows content, facts and links, edits with a diff preview and a reason, or drafts a revision in a chat, and saves with the base hash; files the library answers 422 for, such as topics, are read only.
- Insights shows the graph report as lists with links to Files and Network; Cost shows the footprint: what every session loads, the rules by when they load, and figures per project.
- Activity switches between Runs, Changes, Sessions, Repeated and Habits; a run, a session, a repeated item or a habit opens beside its list, the run and change lists, the session list and a running run refresh by themselves, and a change is undone after a confirmation.
- Sessions (`#/activity/sessions`) lists the cleaned LLM tool sessions the machines sent (`GET /api/extracts`, project and machine filters, older pages by offset); a session and its row name the tool when the API sends one, a session shows its entries (a failed one says so) per log (main session or subagent) a page at a time, and one session, or every session of the filtered project, is deleted after a confirmation that says its corrections under Habits are deleted too.
- Repeated (`#/activity/repeated`) lists the errors and command sequences that came back in several sessions (`GET /api/repeats`, filters kind, project and current or dismissed); one shows the newest place of each session, each with a link that opens the session at that entry, and is dismissed or restored without a confirmation.
- Habits (`#/activity/habits`) shows how often the assistant repeated each bad habit per week (`GET /api/habits`; a week with no message read shows "–", read out as "no messages read", instead of a count), with the rates of the two newest complete weeks as the server sends them (`null` is shown as too few messages or commands; the command rate is labelled "Commands with an error in the output, per 100") and no judgement of the trend; a habit shows its editable text and its cases (`GET /api/habit-cases`, older pages by the `at` and `id` of the last case as `before` and `before_id`), each with a link to its session by `session_id`, and a case is moved to another habit, to no habit, or marked as not a correction. Case texts can be very long: `ui/LongText` shows the first 1,000 characters as plain text until "Show all" (user and assistant messages on the session page use it with 4,000).
- Session text is untrusted: it is shown only as React text nodes or through `ui/Markdown` with `imagesAsText`, so no raw HTML renders and no remote image loads.
- General shows the params grouped by the `section` the API sends (the sync include and exclude lists are one of them) with one Save and Discard per section and a per-param reset, plus the Claude token card; params of kind `lines` (one pattern per line) render as a monospace textarea and save their text as is.
- Flows (`settings/flows/`) shows one card per flow with its schedule in words, next and last run, run now, a cron editor with common choices and a link to the flow page (also on the Overview flow cards), then the chat prompts (`GET /api/prompts?used_by=chat`, rendered as sent) with their own loading and error state.
- A flow page shows the name and description once in the page header, the same flow card without them (same auto refresh) and the flow chart from `GET /api/flows/<name>/chart`: stages top to bottom; a lane is one row or one column by its own width (CSS container query, never wrapping); a step with `back_to` is not on the main line but a branch nested under its target, with its `when` on the arrow down and `back` on the arrow up; a step with a prompt is one link to that prompt; a name the API does not know shows Unknown flow.
- Machines reads `GET /api/sync/machines` and shows one card per machine (token state `No token`, `Active`, `Revoked`; last push or `never`; files sent and not used; conflict mode; send and receive lists per root or "No roots configured"), an "Add a machine" form and the server's own lists.
- "New token" and "Revoke" (revoke only for an active token) confirm in a modal when the token is active, also when "Add machine" names such a machine.
- An issued token is shown once in `IssuedTokenDialog`, which closes only by its Close button and gives the env file lines and the `systemctl` command (enable and restart for a machine that never pushed, restart otherwise); closing discards the token.
- A prompt page (reached from a flow chart or the chat prompts, no prompt list page) has tabs Read (rendered Markdown, opened first; only this view passes `keepLineBreaks` to `ui/Markdown`, which adds `remark-breaks`), Edit (the plain text), Changes from default and History (restore goes into the editor, not to the server) and lists the warnings of an override that still uses old terms.
- Network loads the whole graph without project nodes, or the neighbourhood of one item; search, filters (project, kinds, connection kinds, without links, broken) go to the API; a side panel shows the selected note or topic page.
- Network layout settings live in `knowledge/network/layout.ts` (ForceAtlas2 in a worker, a spreading phase then an overlap-removal phase, each bounded by iterations and time) and the Sigma settings in `NetworkCanvas.tsx`; the canvas is mocked in page tests.
