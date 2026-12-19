# sshm

Lightweight SSH host manager with a modal TUI and portable export/import sync, built in Go (Bubble Tea) for macOS and Linux.

## Features

- **Multi-Group & Type model**: A host can belong to multiple custom groups (hosts without custom groups fall back to `ungrouped`) and has one `type` (`local` or `sync`). In `[2] Groups`, press `Enter` on any custom group or type (`sync`/`local`) to batch-check which hosts belong to it.
- **Per-machine activation**: Toggle hosts `active` / `inactive` locally; only active hosts are rendered into `~/.ssh/config.d/sshm.conf` and connectable.
- **Clean `~/.ssh/config` takeover & safe rollback**:
  - `sshm init` backs up `~/.ssh/config` and replaces it with a single `Include ~/.ssh/config.d/sshm.conf`.
  - `sshm rollback` supports two exit modes:
    1. `--from-backup [file]`: restore `~/.ssh/config` from a saved backup.
    2. `--flatten`: write all managed hosts (ordered by group) directly into `~/.ssh/config` and stop managing.
- **Local SSH key inspection & binding**: Scans `~/.ssh/` and lets you pick an existing local key (`i` in Hosts) for any host.
- **First-class `ProxyJump`**: Select an existing host as jump box (`p` in Hosts) with inactive-jump warnings.
- **Portable file-based sync**: Export `type=sync` hosts as a single JSON file (never exporting private keys), and import on other machines with multi-select and per-item duplicate-IP conflict review (`overwrite`, `skip`, `keep_both`). Imported entries default to `type=local` and `active=true`.

## Build & Install

```sh
# Local build -> bin/sshm
make build

# Build & install to ~/.local/bin/sshm
make install

# Run unit tests & vet
make test
make vet
```

## Release (Date-Based Versions via GitHub Actions)

Releases use date-based tags (`YYYY.MM.DD`, e.g. `2026.12.18` or `2026.12.18.1`) and are built/managed automatically by GitHub Actions ([release.yml](.github/workflows/release.yml)):

```sh
git tag 2026.12.18
git push origin 2026.12.18
```

Other machines can install directly from GitHub Releases into `~/.local/bin/sshm`:

```sh
curl -fsSL https://raw.githubusercontent.com/RyuuYou0529/sshm/main/scripts/install.sh | sh
```

## CLI Usage

```sh
sshm                                  # Launch interactive TUI
sshm init                             # Backup ~/.ssh/config & import existing hosts
sshm export [file]                    # Export type=sync hosts to JSON
sshm import <file>                    # Interactive import wizard
sshm rollback                         # Interactive rollback (backup or flatten)
sshm rollback --from-backup [file]    # Restore ~/.ssh/config from backup
sshm rollback --flatten               # Flatten managed hosts (by group) into ~/.ssh/config
sshm version                          # Show date-based version
```
