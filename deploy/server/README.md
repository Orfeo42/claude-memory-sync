# memory-server deploy

Start: `docker compose up -d memory-server`. Each machine has its own access token, stored hashed in the registry file `/data/state/machines.json` (`MEMORY_MACHINES_FILE`); there is no shared server token.

## Machine tokens

Issue a token per machine in the Settings page of the synth UI, or without the UI (bootstrap, scripts) with `memoryctl machine-token --machines-file /data/state/machines.json --name <machine>`, which prints only the token. The token is shown once. Set it as `MEMORY_TOKEN` in the agent environment of that machine (`MEMORY_SERVER_URL` points at the server). Issuing a token for an existing machine name rotates it. The registry must be readable and writable by uid 1000 (server and synth): when `memoryctl` runs as another user, `chown 1000:1000` the file and its directory.

## Release and deployment

Releases are cut by publishing a GitHub release `vX.Y.Z`. The `publish` workflow then pushes the three amd64 images `ghcr.io/orfeo42/claude-memory-sync-{server,pipeline,synth}:<version>` and the Helm chart `oci://ghcr.io/orfeo42/charts/claude-memory-sync:<version>`. Nothing is built on push to `main`.

The server side runs on the homelab k3s cluster (Flux) from the chart in `deploy/chart`, with images pinned to the release version. `deploy/server/compose.yaml` is legacy, kept only until the cutover; its image tags must be pinned to a released `<version>` because no image has `:latest` any more. The per-machine agent is the Arch package in `packaging/arch/`.

## Remote deploy (legacy compose, published image)

On the remote box only `deploy/server/compose.yaml` and Docker are needed, no repo checkout or build required.

If the package is private, log in first:
`docker login ghcr.io -u <user>` with a PAT that has `read:packages`.

Deploy or update with:
`docker compose pull memory-server && docker compose up -d memory-server`.

## Upgrading to the tool-neutral store

Releases that introduce the tool-neutral store (design, layout and checks: [#46](https://github.com/Orfeo42/claude-memory-sync/issues/46)) change the layout of `canonical.git` once. The synth service does it at start-up; until it has, the sync endpoints `manifest` and `files` answer 503 and agents retry on their next cycle (pushes are accepted).

1. Back up `/data/repos` (and the pipeline database).
2. Dry run with the new `memoryctl`, which changes nothing: `memoryctl store-migrate --repos-dir /data/repos --work-dir /data/work/canonical --lock /data/state/canonical.lock --dry-run`. The JSON shows `moved` (files that get a new path), `dropped` (old `MEMORY.md` indexes, one per project) and `unplaced` (files no adapter places; they stay untouched). An error `migrated store renders differently` means a file would change on the machines: fix that file first.
3. Deploy the new images (or chart). Synth runs the migration at start-up and logs `store migrated to the tool-neutral layout`; `--apply` with the same flags does it by hand beforehand.
4. Verify: the head of `canonical.git` is the commit `store: move to the tool-neutral layout`, `refs/migrations/store-layout/` holds the saved refs, the manifest answers 200, an agent cycle writes no local change.
5. Revert, only while that commit is still the head of `main`: deploy the previous release, then `memoryctl store-migrate ... --revert`. After any later commit, restore from the backup.

## Synthesis service (synth)

The LLM synthesis passes (intake judgment, the `dream` flow that
merges, rewrites and forgets entries inside a project and turns notes
into global skills and rules, proposal apply) run in the `synth` service: an in-process scheduler plus flow runner, the `claude` CLI,
and a web UI for approving proposals. It talks to `pipeline-api`
(proposals, run history, settings and prompt overrides live there) and
reads/writes the memory repos on the shared `memory-data` volume. The
image is `ghcr.io/orfeo42/claude-memory-sync-synth`; design and cutover
from Windmill: [#41](https://github.com/Orfeo42/claude-memory-sync/issues/41).

Start: `docker compose pull pipeline-api synth && docker compose up -d
pipeline-api synth`.

Environment (compose sets these; only the `.env` ones are yours):

- `PIPELINE_ADMIN_TOKEN` (`.env`, required): passed to synth as
  `PIPELINE_TOKEN`; `PIPELINE_URL` is `http://pipeline-api:8090`.
- `CLAUDE_CODE_OAUTH_TOKEN` (`.env`, optional): bootstrap fallback used
  only while the settings DB holds no token.
- `SYNTH_LOGOUT_URL` (`.env`, optional, default empty): logout path of a
  login proxy in front of synth, such as `/oauth2/sign_out`; the UI then
  shows "Log out". An absolute path on the same host, otherwise synth does
  not start. synth itself has no authentication. The proxy must answer an
  ended session on `/api/` with 401, not with a redirect, and `GET /oauth2/auth`
  on synth's host must answer 401 when the session has ended and 2xx while it
  is valid.
- `SYNTH_BIND` (`.env`, default `127.0.0.1`): host address of the UI
  port 8082. `TZ` (`.env`, default `Europe/Rome`): timezone of the cron
  schedules.
- Image defaults, rarely changed: `SYNTH_ADDR` (`:8082`), `SYNTH_WEB_DIR`
  (`/srv/web`), `MEMORY_REPOS_DIR` (`/data/repos`), `MEMORY_WORK_DIR`
  (`/data/work/canonical`), `MEMORY_LOCK` (`/data/state/canonical.lock`),
  `MEMORY_EXTRACTS_DIR` (default `extracts` next to the repos dir,
  `/data/extracts`), `MEMORY_REPEATS_DISMISSED_FILE` (default
  `state/repeats-dismissed.json` next to the repos dir,
  `/data/state/repeats-dismissed.json`), `MEMORY_LESSONS_FILE` (default
  `state/lessons.json` next to the repos dir,
  `/data/state/lessons.json`), `MEMORY_HABITS_FILE` (default
  `state/habits.json` next to the repos dir,
  `/data/state/habits.json`).

The container runs as uid 1000; `/data/work` and `/data/state` must be
owned by it.

UI access: the port is bound to `127.0.0.1:8082` on the server, so from
your machine run `ssh -L 8082:127.0.0.1:8082 <server>` and open
http://localhost:8082. There is NO authentication. Setting
`SYNTH_BIND=0.0.0.0` (or a LAN address) in `.env` exposes the UI on the
LAN: anyone there can approve proposals into the store's instructions, rules, skills and agents (synced to
every machine and loaded into every session), read and delete the sent
sessions, replace the Claude token
and start LLM runs. Keep the default unless the network is trusted.

Token: run `claude setup-token` on a machine with a browser
(subscription OAuth, valid 1 year) and paste it in the UI under
Settings. It is stored in pipeline-api, write-only (never returned by
the API) and wins over the env value; removing it falls back to
`CLAUDE_CODE_OAUTH_TOKEN`. Never set `ANTHROPIC_API_KEY` in the
environment: synth refuses to run any LLM step while it is present.

Schedules: each flow's cron expression (5 fields, in `TZ`) is editable on the Settings, Flows page, one card per flow, with reset to default (intake `*/45 * * * *`, lessons `0 0 * * *`, habits `30 0 * * *`, habits-review `0 2 1,15 * *`, dream `0 1 * * *`, proposal-apply `*/10 * * * *`). The same card starts a flow on demand ("Run now"); run history (kept 90 days) with per-step results is on the Activity page.

Prompts: each LLM prompt is editable, with version history and reset to the default embedded in the image. The chart of a flow on the Settings, Flows page leads to its prompts, and the chat prompts are listed below the flow cards. Model and other parameters are on the Settings page.

## Backup

Backup pushes the storage repo (branch `storage`) to a `origin` remote
already configured inside the `memory-data` volume, using a deploy key
with **write access** (repo Settings → Deploy keys → "Allow write
access"). One-time setup: `docker compose run --rm memory-backup git -C /data remote add origin <url>`.

Run the backup on demand or from host cron:
`MEMORY_BACKUP_SSH_KEY=~/.ssh/memory_deploy_key docker compose --profile backup run --rm memory-backup`.
