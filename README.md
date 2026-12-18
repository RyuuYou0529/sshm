# sshm

Lightweight SSH host manager with a modal TUI and portable export/import sync, built in Go (Bubble Tea) for macOS and Linux.

## Features

- **Group & Type model**: Every host has one `group` (default `ungrouped`) and one `type` (`local` or `sync`).
- **Per-machine activation**: Toggle hosts `active` / `inactive` locally; only active hosts are rendered into `~/.ssh/config.d/sshm.conf` and connectable.
- **Clean `~/.ssh/config` takeover & safe rollback**:
  - `sshm init` backs up `~/.ssh/config` and replaces it with a single `Include ~/.ssh/config.d/sshm.conf`.
  - `sshm rollback` supports restoring from a backup **or** flattening all managed hosts (ordered by group) directly back into `~/.ssh/config` and exiting management.
- **Local SSH key inspection & binding**: Scans `~/.ssh/` and lets you pick an existing local key for any host.
- **First-class `ProxyJump`**: Select an existing host as jump box with inactive-jump warnings.
- **Portable file-based sync**: Export `type=sync` hosts as a single JSON file (never exporting private keys), and import on other machines with multi-select and per-item duplicate-IP conflict review (`overwrite`, `skip`, `keep_both`).

## Project layout

```text
sshm/
├── main.go                    # CLI/TUI entrypoint
├── cmd/                       # Subcommands: root (TUI), init, export, import, rollback
├── internal/
│   ├── model/                 # Core data models (Store, Host, ExportBundle, SSHKey)
│   ├── store/                 # ~/.config/sshm/store.json persistence & CRUD
│   ├── sshconfig/             # ~/.ssh/config parser, renderer, backup & rollback
│   ├── keys/                  # ~/.ssh/ local key scanner
│   ├── transfer/              # Export/import & duplicate-IP conflict detection
│   └── tui/                   # Bubble Tea modular TUI (Hosts/Groups/Keys/Sync/Config)
├── scripts/
│   ├── build-release.sh       # Local cross-compilation for darwin/linux (amd64/arm64)
│   └── install.sh             # One-line installer from GitHub Releases
├── .github/workflows/
│   ├── ci.yml                 # Automated vet/test/cross-build on push & PR
│   └── release.yml            # Automated GitHub Release on v* tags
├── docs/DESIGN.md             # Architecture and interaction specification
└── Makefile
```

## Build & Release

```sh
# Local build
make build

# Install to ~/.local/bin/sshm
make install

# Run tests
make test

# Cross-compile darwin/linux (amd64/arm64) archives + sha256 checksums into dist/
make release
```

When pushed to GitHub later, pushing a version tag triggers `.github/workflows/release.yml` automatically:

```sh
git tag v0.1.0
git push origin v0.1.0
```
