# Clustta Manifest, Lockfile, and Headless CI Sync

This document covers RFC 061: using `clst` and MCP inside a Git repository or CI build server without opening Clustta Desktop.

## Files in the Git Repository

- `clustta.manifest.json` (committed): declares `version: 1`, `studio`, optional `studio_url` (for self-hosted studios), `project`, `output_dir` (defaults to `assets` on `clst init`, or `.` if omitted), and `assets` keyed by canonical asset ID with either `tag` or `checkpoint`.
- `clustta.lock` (committed): exact resolved `checkpoint_id`, mirrored `asset_path`, `size`, `sha256`, and `is_dependency` for every root asset and transitive dependency.
- `.clustta/` (gitignored): repo-local `.clst` SQLite database and built-in `chunk` cache.
- `<output_dir>/` (gitignored): materialized art files mirroring Clustta's `asset_path` hierarchy so relative DCC/engine links stay intact automatically.

## Auth and Clone (No Desktop Required)

- Developer login (per-user OS keyring, shared with Desktop if installed):
  - `clst auth login [--host https://studio.example.com] [--sso]`
  - `clst auth status`
  - `clst auth logout`
- CI / build servers: set `CLUSTTA_TOKEN` (and optional `CLUSTTA_HOST` for self-hosted studios). No keyring or Desktop files are needed.
- Explicit clone: `clst clone <studio/project | url> [dir]` (also available as `clst projects clone --studio <id> --project <id> [--studio-url <url>] [--dest <path.clst>]`).
- `.clst` resolution order: `--cache-dir` / `CLUSTTA_DATA_DIR`, then an existing central Desktop `.clst` if present, then `<repo-root>/.clustta/<project>.clst`.

## Manifest Commands

- `clst init <studio/project | url> [--output-dir assets]` (also accepts `--studio <name-or-id> --project <name-or-id> [--studio-url <url>]`)
- `clst add <asset-id> (--tag approved | --checkpoint <id>)`
- `clst pull --all [--dry-run] [--allow-modified] [--output-dir <dir>]` - materializes the latest checkpoint of every tracked asset from a repo-local `.clustta/*.clst` (or manifest DB).
- `clst pull [--dry-run] [--allow-modified] [--cache-dir <dir>]` - reproducible one-way install from `clustta.lock` when present (safe for old Git commits and CI); resolves the manifest and writes `clustta.lock` when no lockfile exists. (`clst sync` with no argument still delegates to `pull` for backwards compatibility.)
- `clst update [asset-id...] [--dry-run] [--allow-modified] [--cache-dir <dir>]` - re-resolves moving tags, materializes updates, and updates `clustta.lock`.
- `clst check [--json]` - offline SHA-256 verification against `clustta.lock`; exits non-zero on missing or modified files.

## MCP Tools

- `check_manifest` (`readOnlyHint: true`)
- `sync_manifest` (`dry_run`, `allow_modified`, `cache_dir`)
- `update_manifest` (`asset_ids`, `dry_run`, `allow_modified`, `cache_dir`)

## CI Example

Cache `.clustta/` (or `CLUSTTA_DATA_DIR`) between runs so unchanged chunks are never re-downloaded, then run:

```powershell
$env:CLUSTTA_TOKEN = "<ci-token>"
clst sync
clst check
```
