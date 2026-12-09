<a href="https://clustta.com">
  <img src="./frontend/public/assets/clustta-logo.svg" alt="Clustta" style="width: 60px; height: 60px;" />
</a>

# Clustta - Open-source version control, collaboration and asset management for creative work

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL%20v3-blue.svg)](https://www.gnu.org/licenses/agpl-3.0)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](Contributing.md)
[![FOSSA Status](https://app.fossa.com/api/projects/git%2Bgithub.com%2Feaxum%2Fclustta-client.svg?type=small)](https://app.fossa.com/projects/git%2Bgithub.com%2Feaxum%2Fclustta-client?ref=badge_small)
[![Wails v3](https://img.shields.io/badge/Wails-v3-DF0000)](https://wails.io)
[![Discord](https://img.shields.io/badge/Discord-join-5865F2?logo=discord&logoColor=white)](https://discord.gg/NuR4uAuTZd)
[![Flathub Downloads](https://img.shields.io/flathub/downloads/com.clustta.clustta?label=Flathub%20Downloads&logo=flathub)](https://flathub.org/apps/com.clustta.clustta)
[![GitHub Downloads](https://img.shields.io/github/downloads/eaxum/clustta-client/total?label=GitHub%20Downloads&logo=github)](https://github.com/eaxum/clustta-client/releases)
![Platform](https://img.shields.io/badge/Platform-Windows%20|%20macOS%20|%20Linux-lightgrey)

<img src="./docs/images/clustta-projects-view.png" alt="Clustta Desktop Client" />

## Why Clustta

Creative teams need to version large binary files, coordinate assignments, and roll back safely without fighting developer-focused Git tooling or fragile cloud auto-sync. Clustta is open-source version control and pipeline software for animation, design, and game production - combining intentional versioning with approachable asset management.

- **Artist-first UI** - Save, version, and share work without branches, merge conflicts, or terminal commands.
- **Fast delta storage** - Files are chunked with FastCDC and compressed with Zstandard so only changed chunks are stored and transferred.
- **Open source** - Both client and studio server are open source with no vendor lock-in.
- **Local-first & privacy-centric** - Projects live on your machine first and sync only when you push or pull to a server you control, including self-hosted and air-gapped setups.

## Architecture

- **[Client](https://github.com/eaxum/clustta-client)** - Cross-platform desktop app (Windows, macOS, Linux) built with Go and Vue 3 via Wails v3.
- **[Studio Server](https://github.com/eaxum/clustta-studio)** - Self-hostable Docker server (or managed Cloud hosting) coordinating sync, permissions, and studio rosters.
- **Self-contained `.clst` storage** - SQLite databases holding project metadata (collections, assets, checkpoints, tags, roles, sync state) alongside compressed file chunks for local/offline portability.
- **Extensibility** - Detached extension runtime (Goja JS + OIDC) and a local authenticated `/v1` HTTP DCC Bridge.

## Features

### Project Browser & Tasks
- **Asset & Collection Browser** - Navigate hierarchical collections, inspect asset thumbnails and metadata, and review checkpoint history from the details pane.
- **Tasks, Assignments & Status Tracking** - Assign collections or assets to team members and track progress across Todo, In Progress, Review, and Done.

<img src="./docs/images/clustta-browser-tasks.png" alt="Clustta Project Browser and Tasks" />

### Versioning & Sync
- **Checkpoints & Checkpoint Groups** - Version individual assets with hashes, authors, timestamps, and comments, or record atomic multi-file [checkpoint groups](docs/checkpoint-groups-v1.md).
- **Selective Sync & Soft Locks** - User-triggered push/pull; checkouts download only assigned assets and dependencies, with soft locks preventing conflicting checkpoints.
- **Explicit Conflict Resolution** - Surface name/path collisions with **Rename** (sync as a new item) or **Merge** (preserve local checkpoints as new versions).
- **Trash & Ignore Patterns** - Recoverable soft deletes and `.gitignore`-style rules, including built-in presets (e.g., Unreal Engine).

### Organization & Pipelines
- **Collections, Types & Tags** - Nestable collections and shared libraries with custom types, icons, and synced tags, plus full-text search.
- **Recursive Dependencies & Workflows** - Link asset/collection dependencies so assignments resolve everything needed automatically, scaffold structures in the visual workflow editor, and start files from **Asset Templates**.

<img src="./docs/images/clustta-dependency-graph.png" alt="Clustta Dependency Graph" />

### Team, Roles & Permissions
- **Studios & RBAC** - Run Dedicated (self-hosted) or Cloud studios with custom roles and granular permissions across assets, collections, checkpoints, templates, assignments, dependencies, and users.
- **Share Links & Activity Panel** - Generate time-limited download URLs for external reviewers and monitor syncs, cached reverts, and bridge transfers in the Activity Panel.

<img src="./docs/images/clustta-roles-permissions.png" alt="Clustta Roles and Permissions" />

### Built-in Tools & AI
- **Native Code & Diff Editor** - Edit project scripts and compare versions side by side with an integrated Monaco editor.
- **AI Assistant** - Conversational project assistant supporting queries, script reading/creation/editing, batch actions, and approval-gated changes across OpenAI, Anthropic, Google Gemini, Groq, and local Ollama (bring your own key).
- **Pre-Launch Hooks & Drag-Out** - Run project hooks before opening assets and drag files directly into DCC applications.

<img src="./docs/images/clustta-code-editor.png" alt="Clustta Code Editor and AI Assistant" />

### Integrations & DCC Bridge
- **Extensions** - Detached extension runtime supporting **Kitsu** (CGWire), **AYON**, and custom studio extensions with OIDC auth and signed manifests.
- **DCC Bridge (`/v1`)** - Local authenticated REST API (`127.0.0.1:1173`) with async jobs, idempotent mutations, dependency build plans, and plugin endpoints for Blender, Maya, Unreal, and other DCCs. See [docs/dcc-bridge-v1.md](docs/dcc-bridge-v1.md).

<img src="./docs/images/clustta-extensions.png" alt="Clustta Extensions and Integrations" />

## Getting Started & Documentation

- **Install & Setup**: [Installation Guide](Installation.md)
- **Development Environment**: [Development Guide](Installation.md#development-setting-up-and-running-the-environment)
- **Studio Server Deployment**: [Clustta Studio](https://github.com/eaxum/clustta-studio) (Docker)
- **User Documentation**: [docs.clustta.com](https://docs.clustta.com)
- **Bridge & Protocol Docs**: [DCC Bridge API v1](docs/dcc-bridge-v1.md) | [Checkpoint Groups v1](docs/checkpoint-groups-v1.md)

<details>
<summary>Evolution & Origin</summary>

Work on Clustta spans over five years of production experience at [Eaxum](https://eaxum.com). We started with local SVN and built **Nagato** (a PySVN-powered Blender addon) alongside **Genesys** (automated scene setup). To version everything beyond `.blend` files - textures, rigs, storyboards, and renders - in one standalone app, we prototyped in **Electron** (SVN), moved to **Tauri** (inspired by [Rustic](https://github.com/rustic-rs/rustic)'s content-addressable chunking), and settled on **Wails** (Go + Vue) to unify our client and server stack in Go.

</details>

## Contributing

Bug reports, documentation improvements, and pull requests are welcome - see [Contributing.md](Contributing.md).

## Acknowledgments

Special thanks to **Francesco Siddi** ([Blender Studio](https://studio.blender.org)) and **Frank Rousseau** ([CGWire](https://www.cg-wire.com) / [Kitsu](https://www.cg-wire.com/kitsu)) for their support, guidance, and mentorship.

## License

Clustta is released under the GNU Affero General Public License v3.0. See [LICENSE](LICENSE) for details.

## About

Clustta is developed by [Eaxum](https://eaxum.com), a computer animation studio based in Nigeria.

<a href="https://eaxum.com">
  <img src="./frontend/public/assets/eaxum-logo.gif" alt="Eaxum" style="height: 100px" />
</a>
