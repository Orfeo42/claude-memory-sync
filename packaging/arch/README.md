# claude-memory-agent Arch package

Source-built package for the per-machine sync agent. It installs `/usr/bin/claude-memory-agent`, a systemd template unit `claude-memory-agent@.service` (the instance name is the login user whose `~/.claude` is synced), a pacman hook that restarts running instances on upgrade, and an example env file under `/usr/share/doc/claude-memory-agent/`.

## Build and install locally

Run in this directory: `makepkg -si`. The PKGBUILD downloads the release tarball of the tag `v<pkgver>` from GitHub, so the tag must exist and `sha256sums` must match it.

## Set up

1. Create `/etc/claude-memory-agent/<user>.env` with mode 600 from `/usr/share/doc/claude-memory-agent/example.env`.
2. Run `systemctl enable --now claude-memory-agent@<user>.service`.
3. Read logs with `journalctl -u claude-memory-agent@<user>.service`.

The agent keeps its state in `/var/lib/claude-memory-agent/<user>` (set by `StateDirectory=`). `MEMORY_CLAUDE_DIR` defaults to `~/.claude` of the unit's user. `MEMORY_KNOWLEDGE_MIRROR=true` (default off) copies the server's topic pages into `~/.claude/knowledge/`; with it off the agent removes a `knowledge/` folder it created earlier.

## Sync lists

The agent sends and receives only the paths named in a config file, re-read on every cycle. It lives at `$MEMORY_CONFIG`, else `$XDG_CONFIG_HOME/claude-memory-agent/config.yaml`, else `~/.config/claude-memory-agent/config.yaml` of the unit's user, and is created with these defaults when missing (an existing file is never overwritten, an invalid one fails the cycle):

```yaml
conflict: local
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

- `send` lists what leaves the machine, `receive` what the server may write into `~/.claude`; each has `include` and `exclude` patterns relative to `~/.claude`, matched per path segment, and a pattern also covers everything below a matching directory (exclude wins).
- `conflict: local` keeps the local file when both sides changed, `conflict: remote` replaces it with the server version (or deletes it when the server removed it).
- A key left out falls back to its default.

## Release

Publishing the GitHub release `vX.Y.Z` is the only manual step. The `package` job of `.github/workflows/publish.yml` then sets `pkgver` to the release version, resets `pkgrel=1`, updates the checksum of the tag tarball (`updpkgsums`), regenerates `.SRCINFO` (`makepkg --printsrcinfo`) and pushes both files to the default branch. paru reads `.SRCINFO`, so a machine that has this repository as a paru PKGBUILD repository (`Url` = the repository, `Path = packaging/arch` in `paru.conf`) gets the new agent with `paru -Syu`.

To do the same by hand: bump `pkgver`, reset `pkgrel=1`, run `updpkgsums`, then `makepkg --printsrcinfo > .SRCINFO`.

## Publish to the AUR

The AUR git repository for `claude-memory-agent` needs exactly these files: `PKGBUILD`, `.SRCINFO`, `claude-memory-agent@.service`, `claude-memory-agent.hook`, `claude-memory-agent.install` and `example.env`. Copy them from this directory, commit and push to the AUR remote.

## Migrate from the Docker client

1. Stop and remove the agent container and its state volume (`docker compose down -v` in the old client directory).
2. Install the package.
3. Create the env file with the same `MEMORY_CLIENT_ID` and `MEMORY_SLUG_PREFIX` as before.
4. Enable the unit. The agent rebuilds its local state on the first cycle.
