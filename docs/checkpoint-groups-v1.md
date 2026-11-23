# Local checkpoint groups - Bridge v1

Capabilities: `checkpoint_groups.preview` and `checkpoint_groups.create`.
These generic contracts support DCC and game-editor selections. They do not sync,
publish, create projects, or change the working files.

## Review and submit

1. Save selected host files. Include redirectors, external actors, configuration,
   and other related files explicitly in the selection.
2. `POST /v1/projects/{projectId}/checkpoint-groups/preview` with:

```json
{
  "message": "Adjust scene materials",
  "entries": [
    {"path": "Content/Scene.uasset"},
    {"path": "Content/NewMaterial.uasset", "action": "add"},
    {"path": "Content/OldMaterial.uasset", "action": "delete"}
  ]
}
```

3. Poll the returned job through `GET /v1/jobs/{jobId}`. Its result is the reviewed
   request, with resolved `action`, `asset_id`, `checkpoint_id`, and `checksum`.
4. Send that result unchanged to
   `POST /v1/projects/{projectId}/checkpoint-groups`, with a unique
   `Idempotency-Key`. Persist the request and key before dispatch.
5. Poll the returned job. A successful result contains `group_id`, `entries`,
   `checkpoints`, and `synced: false`. Sync is an explicit Desktop operation.

Both POST routes return `202 Accepted`. Paths use forward slashes relative to the
Clustta working directory, not necessarily the engine project's directory. The
current maximum is 512 entries. Use `X-Clustta-Studio` from the resolved context.

## Actions

- `add`: register a new resource and create its first checkpoint.
- `modify`: checkpoint an existing asset; unchanged content is a no-op.
- `delete`: soft-delete an already absent asset, preserving its checkpoint data.
- `rename`: set `from_path` to the old tracked path. The old file must already be
  absent, the new file must exist, and the destination must not be tracked.
  The asset ID and its checkpoint history are preserved.

Omitting `action` infers add or modify. Deletions and renames are always explicit.
Delete preview may validate an existing file before the host removes it; group
creation requires the file to be absent. Preview never deletes working files.
An Unreal source redirector that still exists is a modified file, not an absent
rename source. Submit the redirector and destination together. After redirector
fixup, include the actual deletion explicitly.

## Guarantees

The service admits one project mutation, validates role and collection scope,
rejects ignored/generated paths and aliases, checks reviewed content and base
checkpoint IDs, and snapshots each source before repository ingestion. All
metadata, chunks, new collections, checkpoints, rename/delete changes, and the
receipt commit in one SQLite transaction. It checks the source files again before
commit. A changing source produces `selection_changed`, `retryable: true`, and no
partial committed group. A subsequent edit after commit remains a local change.

Cancel through `POST /v1/jobs/{jobId}/cancel`. Group creation uses its own
cancellation context and rolls back before commit. Cancellation racing with a
completed commit reports success, not a false cancelled result. Preview is currently
non-cancellable. Transfer or Desktop conflicts produce an actionable job failure.

The local `bridge_checkpoint_group_receipt` table stores request fingerprints and
results in the same project transaction. Retrying the identical request and key
returns the original result, including after a Bridge restart. A changed payload
or account cannot reuse the key. Each retry gets an observation job; the mutation
result stays the same. Job progress itself remains in memory. Retry the persisted
request if the original job is lost during a Bridge restart.

The receipt is local bookkeeping, not a new synced project-revision schema.
Checkpoint rows use the existing synced `group_id`; asset renames and soft deletes
use existing metadata sync. Historical whole-project trees and group-wide restore
are not provided by this MVP. A metadata-only group can contain no new checkpoints.

## Unreal MVP and deferred work

Unreal stages Add/Delete locally until Submit. This avoids the existing single-file
Track endpoint's immediate initial checkpoint, so new files can join the same atomic
group as modifications. Pending state and submission recovery live under
`Saved/Clustta`; generated directories are never submitted. Delete keeps a local
backup there until the user removes it. Revert unmarks additions, restores pending
delete backups, or restores the latest checkpoint for tracked files.

Deferred: authoritative checkout/locks, revision materialization and native Diff,
in-editor Sync, broad Get Latest/update previews, group-wide restore, batch status,
large-workspace optimization, dependency/build/publishing controls, production
statuses, and new Unreal project initialization/registration from Clustta Desktop.
For now, create the engine project normally inside an existing local Clustta
workspace, connect the provider, and submit an explicit initial selection.

Validation: service tests cover mixed groups, atomic rollback, stale review,
cancellation, permissions, rename/delete behavior and durable idempotency. Handler
tests exercise preview, submission, polling and retries against a disposable
SQLite project. Real Unreal binary-package reload and OFPA behavior still require
the editor acceptance checklist in the plugin README.
