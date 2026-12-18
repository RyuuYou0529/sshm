# sshm Design Specification

## 1. Data & File Ownership

- `~/.config/sshm/store.json` — Single source of truth (groups, hosts, optional global options). Written atomically via temp-file rename.
- `~/.config/sshm/backups/` — Timestamped backups of `~/.ssh/config`.
- `~/.ssh/config` — After `sshm init`, contains only:
  ```sshconfig
  # Managed by sshm (backups in ~/.config/sshm/backups/)
  Include ~/.ssh/config.d/sshm.conf
  ```
- `~/.ssh/config.d/sshm.conf` — One-way rendered from `store.json` on every change. Only hosts with `active: true` are emitted, grouped by `group`.
- `~/.ssh/*` private/public keys — Read-only scan; never modified or deleted by `sshm`, never exported.

## 2. Core Domain Rules

- **Group**: Unique per host. Built-in `ungrouped` always exists and cannot be renamed or deleted. Deleting any custom group moves its hosts back to `ungrouped`.
- **Type**: Unique per host: `local` (machine-local only) or `sync` (included in `export`).
- **Active**: Boolean. Only `active: true` hosts are written to `~/.ssh/config.d/sshm.conf` and allowed to launch `ssh <alias>`.
- **ProxyJump**: First-class field referencing another host alias. Warn if the referenced jump host is inactive or missing.

## 3. Init & Rollback

### `sshm init`
1. Back up existing `~/.ssh/config` to `~/.config/sshm/backups/ssh_config.<timestamp>.bak`.
2. Parse named `Host` blocks into `store.json` with defaults: `type = "local"`, `group = "ungrouped"`, `active = true`. Preserve additional directives in `extra_options` and wildcard `Host *` defaults in `global_options`.
3. Write the minimal `Include ~/.ssh/config.d/sshm.conf` into `~/.ssh/config` and render `~/.ssh/config.d/sshm.conf`.

### `sshm rollback`
Two explicit exit modes to stop using `sshm`:
1. **Restore from backup (`--from-backup [file]`)**: Restore a chosen (or latest) backup from `~/.config/sshm/backups/` back to `~/.ssh/config` and remove `~/.ssh/config.d/sshm.conf`.
2. **Flatten current managed config (`--flatten`)**: Write all currently managed hosts (ordered by `group`, with group section headers) directly into `~/.ssh/config`, remove the `Include` line and `~/.ssh/config.d/sshm.conf`, and leave `~/.ssh/config` completely standalone.

## 4. Export & Import Sync

### Export
- Exports all hosts where `type == "sync"` plus their referenced `groups` into a single JSON file.
- Never includes private key content.

### Import
1. **Selection**: Display hosts from the export file grouped by `group`; allow multi-selecting which hosts to import.
2. **Conflict review (duplicate IP only)**:
   - Compare each selected host's `hostname` (IP) against local hosts.
   - For each duplicate IP, review side-by-side and choose:
     - **Overwrite**: Completely overwrite the local record with the imported host.
     - **Skip**: Keep the local record unchanged.
     - **Keep both**: Prompt for a new unique alias and insert as a new host.
   - *(Safeguard: if a non-duplicate IP collides on `alias`, prompt for a unique alias so OpenSSH config remains valid.)*
3. **Post-import defaults**:
   - Missing `group` names referenced by imported hosts are created automatically.
   - All imported/overwritten hosts are saved with `type = "local"` and `active = true`.
   - Re-render `~/.ssh/config.d/sshm.conf`.

## 5. Modular TUI Navigation

Top navigation bar with 5 modules; entering any module starts in **browse mode**, and explicit keypresses trigger edit/action modes:

1. **Hosts**: Group filter pane + host list + read-only detail pane (`Enter` ssh, `Space` active, `t` type, `k` pick local key, `g` move group, `a/e/d` add/edit/delete, `/` search).
2. **Groups**: Browse groups and counts (`a` create, `r` rename, `d` delete).
3. **Keys**: Browse local keys in `~/.ssh/` (`Enter` view `.pub` content).
4. **Sync**: Export preview/write and two-step Import wizard.
5. **Config**: Status overview, backups list, `init`, and `rollback`.
