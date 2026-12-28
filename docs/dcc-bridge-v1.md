# DCC Bridge API v1

The DCC Bridge listens on `127.0.0.1:1173`. Except for `GET /health`, requests
must send the bearer token stored in Clustta's `.bridge-token` application-data
file.

All project and asset routes use stable IDs. DCC clients must not pass or retain
the project database URI. DCC clients should send their selected studio in the
`X-Clustta-Studio` header so project resolution is independent of the studio
currently displayed in Clustta Desktop.

## Discovery

- `GET /v1/capabilities`
- `GET /v1/bootstrap`
- `GET /v1/context?filePath=<absolute-path>`
- `GET /v1/projects`

Capabilities report the Bridge API version and available operations. Plugins
must check `operations` before enabling actions.

Bootstrap returns the API version, accounts, studios, local projects, active
account, and active studio in one request. Add `?refresh=true` to refresh the
cached studio and project catalog.

## Create and prepare a project

Check for `projects.create` in capabilities. Send
`POST /v1/studios/{studioId}/projects` with the Bridge bearer token and a unique
`Idempotency-Key`. Use the ID from bootstrap for a studio or `personal` for the
signed-in account's Personal studio.

```json
{"name": "Parallel - First Posession"}
```

Optional `location_id` selects a configured working location. Omit it to use
the desktop default. Optional `storage_mode` selects a self-hosted studio's
storage mode. The Bridge derives the workspace path from the configured
location and the studio and project names. The studio authorizes remote creation.

The response is a `202` job. Poll `GET /v1/jobs/{jobId}` or request cancellation
through the standard jobs endpoint. On success the result contains
`project_id`, `studio_id`, and the absolute `working_directory`. Save files
there and use the existing track operation to create assets and collections.

Retry the same request with the same key after interruption. A failed or
cancelled job can start another preparation attempt. If creation succeeded
before the clone failed, the operation can resume cloning. Cancellation leaves
a successfully created studio project in place. Self-hosted servers that
allocate their own IDs require the create response to reach the Bridge for
automatic recovery. After a lost response on those servers, find the existing
project in the studio catalog and clone it from Desktop.

## Project data

- `GET /v1/projects/{projectId}/workspace?ext=.blend`
- `GET /v1/projects/{projectId}/assets?ext=.blend`
- `GET /v1/projects/{projectId}/statuses`
- `GET /v1/projects/{projectId}/assets/{assetId}/dependencies`
- `GET /v1/projects/{projectId}/dependency-types`
- `GET /v1/projects/{projectId}/assets/{assetId}/dependency-options/{dependencyId}`
- `GET /v1/projects/{projectId}/assets/{assetId}/checkpoint-tags`
- `GET /v1/projects/{projectId}/assets/{assetId}/checkpoints`
- `GET /v1/projects/{projectId}/assets/{assetId}/build-plan`

Workspace returns statuses and directly assigned assets in one response and one
project database transaction. Asset extension filters are optional and
case-insensitive.

Project metadata is cached by active account and studio. Account and studio
switches invalidate the appropriate cache automatically.

Context resolution uses a persistent, account-specific local project index. The
index maps canonical working directories to project IDs, Studio names, and
local `.clst` database paths. Resolution selects the most specific containing
working directory without fetching Studio project catalogs or relying on the
Studio currently displayed in Clustta Desktop.

The account's `catalog.sqlite` in the Clustta application-data account directory
backs project resolution and Studio/project listing for both Desktop and Bridge.
Legacy JSON index entries are imported once and local Personal and shared Studio
metadata is inspected using read-only project connections. Project operations
update the catalog, and background discovery reconciles changes to source files.
Account switches release the previous catalog handle. The legacy JSON remains
available for migration recovery.

After selecting a project, the Bridge validates the indexed database metadata
and performs a direct project-relative asset lookup. Special linked or pending
paths retain a compatibility scan. `asset` is null when the file is inside the
project but is not tracked, allowing a DCC to offer an explicit tracking action.
A path outside every indexed local project returns `404 Not Found`.

For a tracked asset mapped to a Kitsu task, the response also contains an
optional `kitsu_context`. This is identifier-only handoff data for DCC clients;
it contains no Kitsu credentials and does not authorize Kitsu operations.

```json
{
  "version": 1,
  "clustta_asset_id": "clustta-asset-id",
  "project_id": "kitsu-project-id",
  "category": "SHOT",
  "episode_id": "kitsu-episode-id",
  "sequence_id": "kitsu-sequence-id",
  "shot_id": "kitsu-shot-id",
  "task_id": "kitsu-task-id",
  "task_type_name": "Animation"
}
```

`kitsu_context` is omitted when the project is not linked to Kitsu or the
current asset has no Kitsu mapping.

Checksum-derived file status is cached in memory by normalized path, file
identity, size, nanosecond modification time, and checkpoint set. Repeated
context requests for an unchanged file do not rehash it. A changed file or
checkpoint set invalidates the cached status before the response is returned.

## Operations

- `POST /v1/projects/{projectId}/assets`
- `POST /v1/projects/{projectId}/checkpoint-groups/preview`
- `POST /v1/projects/{projectId}/checkpoint-groups`
- `POST /v1/projects/{projectId}/integrations/ayon/workfiles/resolve`
- `POST /v1/projects/{projectId}/integrations/ayon/workfiles/prepare`
- `POST /v1/projects/{projectId}/integrations/ayon/workfiles/import`
- `POST /v1/projects/{projectId}/assets/{assetId}/status`
- `POST /v1/projects/{projectId}/assets/{assetId}/open`
- `POST /v1/projects/{projectId}/assets/{assetId}/reveal`
- `POST /v1/projects/{projectId}/assets/{assetId}/checkpoints`
- `POST /v1/projects/{projectId}/assets/{assetId}/dependencies`
- `POST /v1/projects/{projectId}/assets/{assetId}/dependencies/import`
- `POST /v1/projects/{projectId}/assets/{assetId}/dependencies/{edgeId}/selector`
- `POST /v1/projects/{projectId}/checkpoint-groups/{groupId}/tags`
- `POST /v1/projects/{projectId}/checkpoints/{checkpointId}/tags`
- `POST /v1/projects/{projectId}/checkpoints/{checkpointId}/tags/{tagId}`
- `DELETE /v1/projects/{projectId}/checkpoint-tags/{tagId}`
- `POST /v1/projects/{projectId}/assets/{assetId}/build`
- `POST /v1/projects/{projectId}/assets/{assetId}/sync`
- `POST /v1/projects/{projectId}/assets/{assetId}/get-latest`
- `POST /v1/projects/{projectId}/assets/{assetId}/revert`

The AYON prepare endpoint accepts AYON project, folder hierarchy, task, task
type, application identifiers, and an optional AYON-resolved workfile path. It
returns an existing mapped workfile or a validated target path for a new DCC
file. The requested path must resolve inside the Clustta project working
directory. It creates missing generic collections when permitted and does not
require a linked integration or Clustta workfile template.

```json
{
  "ayon_project_id": "ayon-project-id",
  "folder_id": "ayon-folder-id",
  "folder_path": "/assets/characters/hero/",
  "workfile_path": "C:/project/assets/characters/hero/Hero_Modeling.blend",
  "folders": [
    {
      "id": "ayon-folder-id",
      "parent_id": "",
      "name": "hero",
      "path": "/assets/characters/hero/",
      "type": "asset"
    }
  ],
  "task_id": "ayon-task-id",
  "task_name": "modeling",
  "task_type_id": "modeling-type-id",
  "task_type": "Modeling",
  "application": "blender",
  "extension": ".blend"
}
```

When `requires_import` is true, the DCC creates and saves its native file at
`target_path`. The client then submits the same context and path to the import
endpoint:

```json
{
  "context": {},
  "file_path": "C:/project/assets/characters/hero/Modeling.blend"
}
```

Import is asynchronous. It validates the canonical path and atomically creates
the asset, initial checkpoint, assignment, and AYON DCC mapping. The active role
requires `create_asset`, `create_checkpoint`, and `assign_asset` permissions.
Creating missing hierarchy also requires `create_collection`.

The older resolve endpoint remains available for clients using configured AYON
project, folder, and template mappings.

Open focuses the tracked asset in Clustta Desktop. Reveal opens the system file
manager with the tracked asset selected. Both return `204 No Content`.

### Track an existing file

For atomic selections of new, modified, renamed and deleted files, use the
[local checkpoint-group contract](checkpoint-groups-v1.md). These operations
create local checkpoints only and leave Sync under Desktop control.

Create an asset and its initial checkpoint from an existing file inside the
project working directory:

```json
{
  "filePath": "C:/project/assets/character.blend",
  "message": "v0001",
  "previewPath": "",
  "assignToCurrentUser": false,
  "sync": true
}
```

The bridge resolves and validates the canonical path, creates missing collection
folders when permitted, and creates an unassigned resource by default. The
active role requires `create_asset` and `create_checkpoint`. Set
`assignToCurrentUser` to `true` to create an assigned task for the active user;
this also requires `assign_asset`. `create_collection` is required when the
relative file path contains a collection that is not tracked yet.

Tracking is asynchronous and returns `202 Accepted` with a job. The completed
job result contains `asset`, `checkpoint`, and `created`. Repeating the request
for an existing tracked asset returns the asset and checkpoint with `created`
set to `false`. When `assignToCurrentUser` is `true`, an existing unassigned
resource is converted to a task and assigned to the active user. An asset
assigned to another user is rejected. Send an `Idempotency-Key` header so a
retried request returns the original job.

The request may also include `sourceAssetId` and `sourceCheckpointId`, using the
same source-selection rules as checkpoint creation. A blank message is stored as
`v0001`. Set `sync` to override the desktop sync-after-checkpoint preference.

Before Track or Checkpoint reads host-owned content, the Bridge creates a
verified temporary snapshot with the same extension and modification time. If
the source changes while the snapshot is created, the job fails with
`error_code: "source_file_changed"` and `retryable: true`. The temporary file is
removed after ingestion.

Track, Checkpoint, Status, Sync, and Get Latest requests require a unique
`Idempotency-Key` header. A missing header returns `400 Bad Request`. Other
asynchronous mutation clients should also send a key so safe retries return the
original job.

Checkpoint requests accept:

```json
{
  "filePath": "C:/project/asset.blend",
  "message": "Checkpoint comment",
  "previewPath": "",
  "useAsThumbnail": false
}
```

`message` is optional. When it is omitted or blank, the bridge stores the next
asset version as the comment, starting at `v0001`. Explicit comments are
trimmed and stored as provided.

The bridge verifies that `filePath` is the tracked asset path. Integration
publishing and comment forwarding happen in the bridge.

Asset sync pushes the current asset, its checkpoints, chunks, previews, and
related metadata to the configured Studio. Get Latest refreshes project
metadata and restores only the selected asset's latest permitted checkpoint.
It never resolves or restores dependencies. Dependency restoration remains an
explicit Build operation. Both operations are asynchronous. Get Latest rejects
locally modified files unless `allow_modified` is true after explicit host
confirmation.

## Dependency selectors

Dependency responses are edge records containing `resolution_mode`, selector
references, the currently resolved checkpoint, `resolution_status`, and a
`dependency` object with the referenced asset's current path and file state.

Dependency creation and import always use the project's `linked` dependency
type; callers do not supply a dependency type. The import endpoint accepts
direct DCC file references. The Bridge canonicalizes every path, rejects
references outside the project, resolves tracked assets, skips existing edges
idempotently, and returns added, existing, and unresolved references.
DCC-provided `kind` values are descriptive and are not trusted for path or asset
resolution.

Create a floating dependency with:

```json
{
  "dependency_id": "boy-asset-id",
  "resolution_mode": "floating"
}
```

For `pinned`, provide `checkpoint_id`. For `tagged`, provide
`asset_checkpoint_tag_id`. The unused selector field must be omitted or empty.
The selector update endpoint accepts the same three selector fields without the
dependency IDs.

Dependency options return the active checkpoints and checkpoint tag assignments
for the dependency asset. Tag names are project-wide, while a tag identifies at
most one checkpoint in each asset history. Applying the same tag to another
checkpoint moves that asset's assignment. Batch assignment applies the tag to
the latest checkpoint for each asset sharing the operation `group_id`. Tag
changes require `manage_dependencies` permission for the affected assets, and
referenced assignments cannot be deleted.

Build plans resolve the complete graph to dependency-first exact checkpoint
entries. Each plan reports conflicts, missing chunks, locally modified files,
and a fingerprint. Each entry includes `dependency_depth`, where the root is
depth `0`, direct dependencies are depth `1`, and transitive dependencies are
depth `2` or greater. A plan with conflicts cannot be executed.

The desktop graph uses the separate Wails method
`AssetService.ResolveDependencyGraphPlan(projectPath, assetId)`. Its response
contains `entries` (`asset_id`, `checkpoint_id`, optional `dependency_edge_id`)
and `conflicts` using the build conflict format. It resolves the complete graph
without reading local asset files, checking chunks, or loading checkpoint
previews. It requires checkpoint read permission and access to the root asset,
but does not require download permission. Build readiness fields and execution
fingerprints are not included; the bridge build-plan and execution APIs retain
their readiness checks and existing contracts.

The direct desktop view shows only the root asset's outgoing dependencies and
selectors, without a transitive conflict scan. Full graph resolves all reachable
assets and collection contents without a depth limit, retaining direct links as
well as nested relationships. `GetRecursiveDependencies` accepts depth `1` for
direct dependencies and `0` for the full graph; returned items include `parentId`
and `parentIds` so shared collection relationships can all be drawn.
Requests run in parallel where possible. The graph is drawn once its requested
selectors and, in full mode, conflicts are resolved. Failed requests preserve
the previous graph; responses from a previous selection or closed graph are ignored.

Build requests accept:

```json
{
  "plan_fingerprint": "<fingerprint returned by build-plan>",
  "allow_modified": false
}
```

The bridge resolves the graph again before writing files and rejects stale
fingerprints. Set `allow_modified` only after the DCC has explicitly confirmed
that locally modified dependency files may be overwritten. Execution downloads
missing chunks and restores the exact checkpoint IDs in dependency-first order.
Bridge execution continues to restore the complete plan. The desktop Wails
execution method additionally accepts selected asset IDs for partial downloads.

## Jobs

- `GET /v1/jobs/{jobId}`
- `POST /v1/jobs/{jobId}/cancel`

Job states are `queued`, `running`, `cancelling`, `cancelled`, `succeeded`, and
`failed`. Checkpoint and status jobs are not cancellable after submission.

## Desktop transfer coordination

Desktop checkpoint downloads, asset/collection fetches, and bridge-triggered `build`, `get-latest`, and `revert` transfers have independent Activity IDs, participate in Activity Panel tracking, and support per-job cancellation via cancellable contexts. Existing Bridge job contracts are unchanged. Other exclusive project operations (such as checkpoint/sync service calls) use project admission and return a busy error when they conflict with active transfers. See [Activity transfers](activity-transfers.md) for scope and verification.

### Checkpoint sources

Checkpoint creation accepts optional `sourceAssetId` and `sourceCheckpointId`.
With only `sourceAssetId`, the bridge resolves the latest local checkpoint once
before starting the creation job. An explicit checkpoint must belong to the
specified source asset. Responses include nullable `source_checkpoint_id`.
The reference is fixed and never follows later checkpoints automatically.

Project schema 2.2 adds one nullable source column. Source selections are
validated by the service; database triggers reject cycles and protect referenced
checkpoints and assets from deletion/trash. The column is a logical reference
rather than a foreign key because permission-filtered sync can omit source
metadata. An unavailable source keeps its ID and is displayed as unavailable.

Desktop checkpoint editing changes comment, source, and optional checkpoint tags
atomically. Comment/source edits require checkpoint creation permission on the
asset; tag changes also require `manage_dependencies`. A null tag list leaves
tags unchanged; an empty list removes them. No audit history is recorded.

Checkpoint metadata pushes require remote project schema 2.2. Upgrade the studio
server alongside the client; older servers can ignore edits to existing
checkpoints. Pulling from an older server is blocked when local source references
would otherwise be lost.
