# Clustta 0.4.43 Release Copy

## Release Inputs

- Version: `0.4.43`
- Previous commit: `d4b24f792bf869e2726b55f5becb01fcd8d40ed1`
- New version/tag: `v0.4.43`
- Compare range: `d4b24f792bf869e2726b55f5becb01fcd8d40ed1...HEAD`
- Release headline: `Built-in code editor, scalable dependency builds, and stronger sync`
- Canny types: `new`, `improved`, `fixed`

## GitHub Release

### Clustta 0.4.43

Clustta 0.4.43 introduces a built-in code editor with AI script authoring, adds selective and scalable dependency build planning, and strengthens project-wide permissions, trash synchronization, and Kitsu integration workflows.

## New Features

### Built-in Code Editor and Script Authoring

Open, edit, and manage scripts and text files directly inside Clustta Desktop with a native editor workspace featuring a file explorer, quick open, find and replace, and customizable indentation, word wrap, and font size settings.

Compare files against their latest checkpoint or diff between checkpoints, and stage either the full file or only selected lines into a new checkpoint. The AI assistant now integrates directly with the code editor to propose script edits with inline diff reviews and undo support, without automatically running or checkpointing changes.

### Selective and Scalable Dependency Build Planning

Review large dependency trees smoothly in a virtualized build plan and selectively choose which dependencies to download or include when building an asset.

### Project-Wide Roles and Durable Trash Sync

Roles can now be scoped project-wide across collections and assets, simplifying team permission management. Trash state now synchronizes durably across project syncs, with scope checks enforced before restoring trashed items.

## Improvements

### Kitsu and Bridge Workflows

- Kitsu integration now supports edit entities, directory mapping, and mapping reconciliation to detect ID mismatches, missing items, or deleted entities, with bulk actions to clear or relink mappings.
- Clustta Bridge now exposes Kitsu context to Blender clients and supports atomic checkpoint groups for related assets.
- Compatible project API versions are now negotiated automatically with the server.

### Smaller UX Polish

- Asset, collection, project, and command menus now use inline confirmations for faster, less disruptive actions.
- Batch checkpoint creation collapses advanced options by default, and single checkpoint source loading is smoother.
- Added empty-state illustrations for collaborator lists in project and studio settings.
- Improved desktop stage spacing, project overflow indicators on window resize, and row-aligned project loading skeletons.
- Added localized strings across all supported languages for code editor, checkpoint, and integration workflows.

## Bug Fixes

- **Checkpoints** - File replacement errors during revert or update now report clear, actionable messages when a file is in use, read-only, or lacks write permissions.
- **Trash** - Restoring items from trash now enforces permission scope checks before restoring.
- **Integrations** - Deleted remote entity mappings are cleared properly, and integration provider icons display consistently in asset details.
- **Navigation and context** - Navigating from dependencies or timeline items now loads the full asset and parent context, and untracked asset parents resolve reliably from the project database.
- **Studio view** - Projects now appear before selecting a studio.
- **Accounts** - Typography settings reload properly after switching user accounts.
- **Project sync** - Sync now checks for cancellation immediately after opening a project.
- **Changes pane** - Aligned discard action labels between the header bar and Changes pane.
- **Platform and packaging** - Limited the native application menu to macOS and restored Linux release history metadata.

**Full Changelog**: `d4b24f792bf869e2726b55f5becb01fcd8d40ed1...HEAD`

## Canny Changelog

### Title

Clustta 0.4.43 : Built-in code editor, scalable dependency builds, and stronger sync

### Types

`new, improved, fixed`

### Body

Clustta 0.4.43 brings native code editing and AI-assisted script authoring into the desktop workspace, alongside selective dependency builds, project-wide roles, and durable trash sync.

**New: Built-in Code Editor and Script Authoring**

Edit scripts and text files directly in Clustta with quick open, find and replace, checkpoint diffing, and selective line staging.

The AI assistant can now propose script edits directly in the editor with inline diff previews and undo support, keeping you in control before running or checkpointing.

**New: Selective and Scalable Dependency Build Planning**

Inspect large dependency trees in a virtualized build plan and choose exactly which dependencies to download or include.

**New: Project-Wide Roles and Durable Trash Sync**

Assign project-wide role scopes across collections and assets, and rely on durable trash synchronization with permission checks on restore.

**Improved: Kitsu and Bridge Workflows**

- Support Kitsu edit entities, directory mapping, and mapping reconciliation for mismatched, missing, or deleted remote entities.
- Expose Kitsu context to Blender clients and support atomic checkpoint groups via the Clustta Bridge.
- Negotiate compatible project API versions automatically.

**Improved: Smaller UX Polish**

- Confirm menu actions inline without extra modal prompts.
- Collapse advanced batch checkpoint options by default.
- View new empty-state illustrations in collaborator lists and cleaner project grid loading skeletons.

**Fixed**

- **Checkpoints** - Actionable error messages when a file cannot be replaced because it is in use or read-only.
- **Trash** - Enforced permission scope checks before restoring trashed items.
- **Integrations** - Cleared deleted entity mappings and restored provider icons in asset details.
- **Navigation** - Synced asset and parent context when navigating from dependencies or timeline items.
- **Accounts and Studio** - Reloaded typography on user switch and displayed projects before selecting a studio.
- **Project sync** - Checked for cancellation right after opening a project.

## Apple App Store

### What's New in This Version

Clustta 0.4.43 adds a built-in code editor, selective dependency builds, and stronger team sync.

- Edit scripts and text files in Clustta with checkpoint diffing, selective staging, and AI-assisted diff reviews.
- Review large dependency trees in a virtualized build plan and choose which dependencies to download.
- Manage project-wide role scopes and sync trash state durably across devices.
- Support Kitsu edit entities, directory mapping, mapping reconciliation, and atomic bridge checkpoint groups.
- Benefit from inline menu confirmations, clearer file replacement errors, and navigation, sync, and UI polish fixes.

## Microsoft Store

### Release Notes

Clustta 0.4.43 adds a built-in code editor, selective dependency builds, and stronger team sync.

- Edit scripts and text files in Clustta with checkpoint diffing, selective staging, and AI-assisted diff reviews.
- Review large dependency trees in a virtualized build plan and choose which dependencies to download.
- Manage project-wide role scopes and sync trash state durably across devices.
- Support Kitsu edit entities, directory mapping, mapping reconciliation, and atomic bridge checkpoint groups.
- Benefit from inline menu confirmations, clearer file replacement errors, and navigation, sync, and UI polish fixes.

## Short Store Summary

Edit scripts natively with checkpoint diffing, plan selective dependency builds, and sync teams reliably with Clustta.

## Flathub Release

### Clustta 0.4.43

Clustta 0.4.43 adds a built-in code editor, selective dependency builds, and stronger team sync.

- Edit scripts and text files in Clustta with checkpoint diffing, selective staging, and AI-assisted diff reviews.
- Review large dependency trees in a virtualized build plan and choose which dependencies to download.
- Manage project-wide role scopes and sync trash state durably across devices.
- Support Kitsu edit entities, directory mapping, mapping reconciliation, and atomic bridge checkpoint groups.
- Benefit from inline menu confirmations, clearer file replacement errors, and navigation, sync, and UI polish fixes.
