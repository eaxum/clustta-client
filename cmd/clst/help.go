package main

import (
	"fmt"
	"io"
)

type helpCommand struct {
	name    string
	summary string
	usage   string
	details string
}

type helpGroup struct {
	title    string
	commands []helpCommand
}

var helpGroups = []helpGroup{
	{
		title: "GETTING STARTED & AUTH",
		commands: []helpCommand{
			{
				name:    "auth",
				summary: "Sign in, check auth status, or log out",
				usage:   "clst auth login [--host <url>] [--sso] | status | logout",
				details: "Stores per-user credentials in the OS keyring (shared with Clustta Desktop). For CI, set CLUSTTA_TOKEN (and optional CLUSTTA_HOST).",
			},
			{
				name:    "clone",
				summary: "Clone a Clustta project by studio/project or URL",
				usage:   "clst clone <studio/project | url> [dir] [--dest <path.clst>]",
				details: "Example: clst clone eaxum-creative/hoops  or  clst clone https://studio.example.com/hoops ./hoops. Resolves local studio names/slugs automatically.",
			},
			{
				name:    "init",
				summary: "Create clustta.manifest.json in the current directory",
				usage:   "clst init <studio/project | url> [--output-dir assets]  (or --studio <name-or-id> --project <name-or-id>)",
				details: "Initializes a manifest repo for IDE/Git workflows so developers never need to open Clustta Desktop. Resolves local studio names/slugs automatically.",
			},
			{
				name:    "add",
				summary: "Add or update an asset entry in clustta.manifest.json",
				usage:   "clst add <asset-id> (--tag <name> | --checkpoint <id>)",
				details: "Pins an asset in the manifest to either a moving checkpoint tag (e.g. approved) or a fixed checkpoint ID.",
			},
		},
	},
	{
		title: "MANIFEST SYNC & VERIFICATION",
		commands: []helpCommand{
			{
				name:    "pull",
				summary: "Download from lockfile, pull all assets, or pull one asset  (alias: get-latest)",
				usage:   "clst pull [--all] [--dry-run] [--allow-modified] [--output-dir <dir>] [--cache-dir <dir>] | clst pull <file|asset>",
				details: "One-way download to disk. Use --all inside a cloned .clustta/ repo to materialize every tracked asset's latest checkpoint. Inside a manifest repo (no asset arg), restores exact checkpoints from clustta.lock. With a file/asset arg, fetches its latest checkpoint.",
			},
			{
				name:    "update",
				summary: "Re-resolve moving tags and update clustta.lock",
				usage:   "clst update [asset-id...] [--dry-run] [--allow-modified] [--cache-dir <dir>]",
				details: "Fetches newly moved tags (such as approved) and transitive dependencies, refuses to overwrite locally modified files unless --allow-modified is set, and rewrites clustta.lock.",
			},
			{
				name:    "check",
				summary: "Verify on-disk files match clustta.lock (offline)",
				usage:   "clst check",
				details: "Compares SHA-256 hashes of every materialized file against clustta.lock without network or Bridge access. Exits non-zero on missing or modified files.",
			},
		},
	},
	{
		title: "ASSET WORKFLOWS",
		commands: []helpCommand{
			{
				name:    "context",
				summary: "Show Clustta studio, project, and asset for a path",
				usage:   "clst context [path]",
				details: "Resolves the current working directory (or given path) to its tracked Clustta studio, project, workspace root, and asset.",
			},
			{
				name:    "status",
				summary: "List project assets/states, or change an asset's status",
				usage:   "clst status [file|asset] [--mine] [--set <status>]",
				details: "Shows all visible project assets with workflow status and local file state (modified/clean). Pass --mine for assigned assets only. --set accepts a status ID, short name (e.g. WIP), or full name.",
			},
			{
				name:    "track",
				summary: "Track a new file and create its initial v0001 checkpoint",
				usage:   "clst track <file> [-m <msg>] [--preview <path>] [--assign] [--sync]",
				details: "Accepts paths relative to the project working_directory or absolute paths inside it. Optionally attaches a preview thumbnail.",
			},
			{
				name:    "checkpoint",
				summary: "Save a new checkpoint for a tracked asset  (alias: commit)",
				usage:   "clst checkpoint <file> -m <msg> [--preview <path>] [--sync]",
				details: "Snapshots the file via Bridge and records a new checkpoint version. Pass --sync to push immediately after saving.",
			},
			{
				name:    "checkpoint-group",
				summary: "Save a multi-file checkpoint group",
				usage:   "clst checkpoint-group <file1> [file2...] -m <msg> [--sync]",
				details: "Groups related file checkpoints under one shared checkpoint group message.",
			},
			{
				name:    "history",
				summary: "Show checkpoint history for an asset  (alias: log)",
				usage:   "clst history [file|asset]",
				details: "Lists checkpoint short ID, timestamp, file size, local availability, and comment.",
			},
			{
				name:    "sync",
				summary: "Two-way sync of a tracked asset with the studio",
				usage:   "clst sync <file|asset>",
				details: "Pushes local checkpoints and pulls remote updates (matching Desktop's Sync button). Use 'clst pull' for one-way downloads.",
			},
			{
				name:    "revert",
				summary: "Revert an asset to a prior checkpoint",
				usage:   "clst revert <file|asset> --to <checkpoint-id> [--allow-modified]",
				details: "Restores the specified checkpoint ID. Refuses to overwrite locally modified files unless --allow-modified is passed.",
			},
			{
				name:    "build",
				summary: "Resolve build plan and fetch/build dependencies",
				usage:   "clst build [file|asset] [--dry-run] [--allow-modified]",
				details: "Fetches GET .../build-plan first to compute plan_fingerprint, shows plan on --dry-run, and executes the dependency build.",
			},
			{
				name:    "deps",
				summary: "List or add asset dependencies",
				usage:   "clst deps list [file|asset] | add [file|asset] --target <dep-id> [--mode floating|pinned|tagged]",
				details: "Displays selector-aware dependency edges or adds a new linked dependency edge.",
			},
			{
				name:    "tag",
				summary: "List, set/move, or delete checkpoint tags  (alias: tags)",
				usage:   "clst tag list [file|asset] | set <checkpoint-id> --name <tag> [--tag-id <id>] | delete <tag-id>",
				details: "Manages named tags (such as approved) on checkpoints so manifests and build servers can follow ready art.",
			},
		},
	},
	{
		title: "WORKSPACE, DISCOVERY & BATCH",
		commands: []helpCommand{
			{
				name:    "studios",
				summary: "List configured Clustta studios",
				usage:   "clst studios list",
				details: "Displays studio name, hosting mode, active marker, and canonical ID.",
			},
			{
				name:    "projects",
				summary: "List, create, or clone projects",
				usage:   "clst projects list | create --studio <studio> --name <name> | clone <studio/project | url> [dir]",
				details: "Create prepares both the studio project and local workspace. Prefer top-level 'clst clone' for quick clones.",
			},
			{
				name:    "dcc",
				summary: "List detected local DCC executables",
				usage:   "clst dcc list",
				details: "Reports installed Blender, Maya, Cavalry, Houdini, Nuke, and Unreal paths found by Bridge.",
			},
			{
				name:    "query",
				summary: "Run a read-only scoped entity query",
				usage:   "clst query [--args <json>]",
				details: "Example: clst query --args '{\"scope\":{\"source\":\"project\",\"filters\":{\"state\":\"modified\"}}}'",
			},
			{
				name:    "audit",
				summary: "Audit project entities for metadata or status issues",
				usage:   "clst audit [--args <json>]",
				details: "Executes the direct read-only audit_entities command against the active project.",
			},
			{
				name:    "batch",
				summary: "List, plan, or execute scoped batch mutations",
				usage:   "clst batch list | <cmd> --args <json> [--dry-run] [--yes] [--sync] | execute --command <name> --plan-id <id> [--sync]",
				details: "Uses two-phase plan -> review -> execute. Local-only by default unless --sync is supplied.",
			},
		},
	},
	{
		title: "BRIDGE & AI INTEGRATIONS",
		commands: []helpCommand{
			{
				name:    "bridge",
				summary: "Check, start, stop, or serve headless Clustta Bridge",
				usage:   "clst bridge status | start | stop | serve",
				details: "clst auto-spawns headless Bridge when Desktop is closed unless --no-autostart is passed. 'stop' stops only PID-tracked headless processes.",
			},
			{
				name:    "mcp",
				summary: "Run the Clustta MCP stdio server",
				usage:   "clst mcp",
				details: "Proxies curated Clustta tools and resources over stdio for MCP hosts that do not connect directly to http://127.0.0.1:1173/mcp.",
			},
		},
	},
}

func printUsage(w io.Writer, verbose bool) {
	fmt.Fprintln(w, "clst - Clustta CLI and MCP stdio shim")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "USAGE")
	fmt.Fprintln(w, "  clst [global flags] <command> [arguments]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "GLOBAL FLAGS")
	fmt.Fprintln(w, "  --json               Output machine-readable JSON on stdout")
	fmt.Fprintln(w, "  --studio <studio>    Override studio name or ID")
	fmt.Fprintln(w, "  --project <id>       Override project ID")
	fmt.Fprintln(w, "  --timeout <duration> Command timeout (default 5m)")
	fmt.Fprintln(w, "  --no-autostart       Fail instead of auto-spawning headless Bridge")
	fmt.Fprintln(w, "  -v, --verbose        Show detailed descriptions in help output")

	for _, group := range helpGroups {
		fmt.Fprintln(w)
		fmt.Fprintln(w, group.title)
		if verbose {
			for _, c := range group.commands {
				fmt.Fprintf(w, "  %s\n", c.name)
				fmt.Fprintf(w, "    Usage:   %s\n", c.usage)
				fmt.Fprintf(w, "    Details: %s\n", c.details)
				fmt.Fprintln(w)
			}
			continue
		}
		tw := newTabWriter(w)
		for _, c := range group.commands {
			fmt.Fprintf(tw, "  %s\t%s\n", c.name, c.summary)
		}
		_ = tw.Flush()
	}

	if !verbose {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Run 'clst --help --verbose' for detailed usage, flags, and examples.")
	}
}
