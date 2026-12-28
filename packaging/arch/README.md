# claude-memory-agent Arch package

Source-built package for the per-machine sync agent. It installs `/usr/bin/claude-memory-agent`, a systemd template unit `claude-memory-agent@.service` (the instance name is the login user whose `~/.claude` is synced), a pacman hook that restarts running instances on upgrade, and an example env file under `/usr/share/doc/claude-memory-agent/`.

## Build and install locally

Run in this directory: `makepkg -si`. The PKGBUILD downloads the release tarball of the tag `v<pkgver>` from GitHub, so the tag must exist and `sha256sums` must match it.

## Set up

1. Create `/etc/claude-memory-agent/<user>.env` with mode 600 from `/usr/share/doc/claude-memory-agent/example.env`.
2. Run `systemctl enable --now claude-memory-agent@<user>.service`.
3. Read logs with `journalctl -u claude-memory-agent@<user>.service`.

The agent talks to the server over its HTTP API with `MEMORY_TOKEN`, this machine's own token issued in the Settings page of the server, and does not use git. It keeps its state in `/var/lib/claude-memory-agent/<user>` (set by `StateDirectory=`); files left there by older versions (`staging/`, `canonical-mirror/`) are removed on the first cycle. `MEMORY_CLAUDE_DIR` is only the seed for the `path` of the `claude` root when the config file is first created (empty means `~/.claude`); after that the config file is the only source of root paths. `MEMORY_KNOWLEDGE_MIRROR=true` (default off) copies the server's topic pages into the `knowledge/` folder of the `claude` root (`~/.claude/knowledge/` by default); with it off the agent removes a `knowledge/` folder it created earlier.

## Sync lists

The agent syncs every root named in a config file, and sends and receives only the paths that file lists (session extracts are selected by the `sessions` list of a root, see "Send session extracts"); it is re-read on every cycle. It lives at `$MEMORY_CONFIG`, else `$XDG_CONFIG_HOME/claude-memory-agent/config.yaml`, else `~/.config/claude-memory-agent/config.yaml` of the unit's user, and is created with these defaults when missing (an existing file is never overwritten, an invalid one fails the cycle). The `path` of the default `claude` root is `MEMORY_CLAUDE_DIR` when that is set at creation time:

```yaml
conflict: local
roots:
    claude:
        path: ~/.claude
        kind: claude
        send:
            include:
                - CLAUDE.md
                - rules/*.md
                - skills
                - agents
                - projects/*/memory
            exclude:
                - skills/synced
                - skills/.trash
        receive:
            include:
                - CLAUDE.md
                - rules/*.md
                - skills
                - agents
                - projects/*/memory
            exclude:
                - skills/synced
                - skills/.trash
```

- `roots.<name>` declares one synced directory with `path`, `kind`, `send` and `receive`. A name is lowercase letters, digits and dashes (at most 32, starting with a letter or digit). A `path` is absolute or starts with `~` or `~/` (the unit user's home); a relative path fails the cycle. A directory that does not exist is treated as empty. Omitting `roots` gives the default above; once `roots` is present only the roots named there are synced, and a root without `send` or `receive` sends or receives nothing.
- `kind: claude` is a Claude Code home: project memory folders are renamed with the machine slug (`MEMORY_SLUG_PREFIX`) and the server converts its files to its tool-neutral store ([#46](https://github.com/Orfeo42/claude-memory-sync/issues/46)); in the agent's own terms they are `global/` and `projects/<key>/memory/`. At most one root may have this kind. `kind: plain` (the default) is any other directory; the server stores its files as they are under `plain/<name>/`, with no project handling.
- `send` lists what leaves the machine (besides the session extracts selected by `sessions`, see "Send session extracts"), `receive` what the server may write into the root; each has `include` and `exclude` patterns relative to the root `path`, matched per path segment, and a pattern also covers everything below a matching directory (exclude wins). Writes and deletes never leave the root directory.
- A server path under `roots/<name>/` for a root this machine does not have is ignored.
- Usage counts upload and the knowledge mirror work only on the `claude` root; without a `claude` root both are skipped.
- `conflict: local` keeps the local file when both sides changed, `conflict: remote` replaces it with the server version (or deletes it when the server removed it).
- A key left out of `conflict` falls back to its default.

## Preview session extracts

`claude-memory-agent -extract-preview DIR` cleans the local session logs and writes the result to `DIR`, so you can read what the agent would send to the server. It reads every root of the config file whose tool has a session reader (today Claude Code), whatever `sessions` lists, and never creates the config file; without one the default config applies. Add `-extract-project KEY` to limit it to one project key, such as `HOME-alpha-project` (see "Send session extracts"). Run it as the user whose sessions you want to read; `MEMORY_CLAUDE_DIR` has the same meaning as for the sync (the `path` of the `claude` root when there is no config file, else `~/.claude`). When `MEMORY_SLUG_PREFIX` is unset it is derived from the home directory, every character that is not a letter or digit replaced by `-`. Nothing is sent, and no server variable is needed. When `MEMORY_TOKEN` is set and has at least 8 characters, its value is also removed from the text. Random-looking strings, including full git hashes and most ids, are replaced by `[REDACTED]`.

`DIR` must be missing or empty and outside the Claude directory. It receives one extract per session, at the same relative path as the log (one JSON entry per line), and `dropped.jsonl`, one line per removed entry with the log, time, kind, tool, reason and the start of the cleaned command or path (no file when nothing was removed). The command prints counts and sizes per project and a count per reason.

`DIR` contains session text, and the cleaning can miss a secret. Delete it yourself when you have finished reading it.

## Send session extracts

The agent can send cleaned session logs to the server. It is off by default. The cleaning happens on the machine and no model is called. First check what would leave with `claude-memory-agent -extract-preview DIR -extract-project KEY` (see above), then name the project under the root of the tool, in the config file:

```yaml
roots:
    claude:
        path: ~/.claude
        kind: claude
        sessions:
            include:
                - HOME-alpha-project
            exclude: []
```

`sessions` has the same `include` and `exclude` lists as `send` and `receive`, matched against the project key (exclude wins). A project key is `HOME-` followed by the folder name under `projects/` without the `MEMORY_SLUG_PREFIX` and the dash after it (the home folder itself is `HOME`). `*` works as a wildcard, and `"*"` (quoted in YAML) selects every project of that root's tool under the slug prefix, not every LLM tool. A pattern cannot contain `/`. Only tools with a session reader can send, today Claude Code (`kind: claude`); a `plain` root with a session include pattern is invalid. The list is not sent to the server.

A session is sent once it has not changed for 30 minutes. After the note sync the agent cleans everything that is waiting, several logs at a time (on at most half of the CPUs and at most 4, so that a small computer stays usable), and sends it in requests of at most 16 MiB and 4096 logs, with no time limit, so the first upload of a machine delays the next sync until it is done. When a session grows, only the new part is cleaned and sent; the whole log is sent again when the part already sent has changed on the machine, or in the next cycle when the server's copy does not end where the agent expects. Sessions started with `claude -p` are not sent. The agent remembers how far it sent each log in `extracts.json` in its state directory, and writes it while the server's answers arrive (at most once a second and after every request), so an interrupted or stopped upload does not send again what was already saved there. When a request fails, the logs it left unanswered are sent again one per request, after all other logs and the oldest failure first, so a log the server cannot handle goes last and a slow connection gets small requests. When the server does not answer in time (2 to 5 minutes), the upload stops and goes on in the next cycle, so that the next sync does not wait. A log that fails on its own is logged and tried again in a later cycle.

Update the server before the agent. An older server does not know the upload of a newer agent: the agent cleans nothing, logs `session extracts not sent` each cycle and tries again, and the sessions arrive only once the server is updated, while the normal sync goes on.

### Moving from `extracts.projects`

The top-level `extracts` key is gone. While the config file still has it, the normal sync goes on, but no session is sent and the agent logs `session extracts not sent` each cycle, saying that the key moved to `sessions` under the root; once a root has a `sessions` include list, the old key is ignored. Move the entries of `extracts.projects` to `roots.claude.sessions.include` and delete the `extracts` section. A file without `roots` needs the whole `claude` root written out, as above plus its `send` and `receive` lists (see "Sync lists"): once `roots` is present, only what it names is synced.

## Release

Publishing the GitHub release `vX.Y.Z` is the only manual step. The `package` job of `.github/workflows/publish.yml` then sets `pkgver` to the release version, resets `pkgrel=1`, updates the checksum of the tag tarball (`updpkgsums`), regenerates `.SRCINFO` (`makepkg --printsrcinfo`) and pushes both files to the default branch. paru reads `.SRCINFO`, so a machine that has this repository as a paru PKGBUILD repository (`Url` = the repository, `Path = packaging/arch` in `paru.conf`) gets the new agent with `paru -Syu`.

To do the same by hand: bump `pkgver`, reset `pkgrel=1`, run `updpkgsums`, then `makepkg --printsrcinfo > .SRCINFO`.

## Publish to the AUR

The AUR git repository for `claude-memory-agent` needs exactly these files: `PKGBUILD`, `.SRCINFO`, `claude-memory-agent@.service`, `claude-memory-agent.hook`, `claude-memory-agent.install` and `example.env`. Copy them from this directory, commit and push to the AUR remote.

## Migrate from the Docker client

1. Stop and remove the agent container and its state volume (`docker compose down -v` in the old client directory).
2. Install the package.
3. Create the env file with the same `MEMORY_SLUG_PREFIX` as before and `MEMORY_TOKEN` set to this machine's own token, issued in the Settings page of the server.
4. Enable the unit. The agent rebuilds its local state on the first cycle.
