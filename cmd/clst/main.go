package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"clustta/internal/bridge"
	mcpserver "clustta/internal/bridge/mcp"
	"clustta/internal/bridgeclient"
	"clustta/internal/manifest"
	_ "github.com/mattn/go-sqlite3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type globalOptions struct {
	jsonOutput  bool
	studio      string
	project     string
	timeout     time.Duration
	noAutoStart bool
	verbose     bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func parseGlobalFlags(args []string) (globalOptions, []string, error) {
	opts := globalOptions{timeout: 5 * time.Minute}
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			opts.jsonOutput = true
		case arg == "--no-autostart":
			opts.noAutoStart = true
		case arg == "--verbose" || arg == "-v":
			opts.verbose = true
		case arg == "--studio" && i+1 < len(args):
			i++
			opts.studio = args[i]
		case strings.HasPrefix(arg, "--studio="):
			opts.studio = strings.TrimPrefix(arg, "--studio=")
		case arg == "--project" && i+1 < len(args):
			i++
			opts.project = args[i]
		case strings.HasPrefix(arg, "--project="):
			opts.project = strings.TrimPrefix(arg, "--project=")
		case arg == "--timeout" && i+1 < len(args):
			i++
			d, err := time.ParseDuration(args[i])
			if err != nil {
				return opts, nil, fmt.Errorf("invalid --timeout %q: %w", args[i], err)
			}
			opts.timeout = d
		case strings.HasPrefix(arg, "--timeout="):
			raw := strings.TrimPrefix(arg, "--timeout=")
			d, err := time.ParseDuration(raw)
			if err != nil {
				return opts, nil, fmt.Errorf("invalid --timeout %q: %w", raw, err)
			}
			opts.timeout = d
		default:
			rest = append(rest, arg)
		}
	}
	return opts, rest, nil
}

func newClient(opts globalOptions, stderr io.Writer) *bridgeclient.Client {
	return bridgeclient.New(bridgeclient.Config{
		Studio:    opts.studio,
		AutoStart: !opts.noAutoStart,
		OnNotice: func(msg string) {
			fmt.Fprintln(stderr, msg)
		},
	})
}

func printOutput(w io.Writer, asJSON bool, value any) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(value)
	}
	switch v := value.(type) {
	case string:
		_, err := fmt.Fprintln(w, v)
		return err
	case json.RawMessage:
		_, err := fmt.Fprintln(w, string(v))
		return err
	default:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
}

func progressPrinter(stderr io.Writer, silent bool) (*progressReporter, func(string, int)) {
	pr := newProgressReporter(stderr, silent)
	return pr, pr.Callback()
}

func resolveProjectAndAsset(
	ctx context.Context,
	client *bridgeclient.Client,
	opts globalOptions,
	fileOrID string,
) (string, string, error) {
	projectID := opts.project
	assetID := ""
	if fileOrID != "" && !strings.ContainsAny(fileOrID, `/\.`) {
		assetID = fileOrID
	}
	if projectID != "" && (assetID != "" || fileOrID == "") {
		return projectID, assetID, nil
	}
	target := fileOrID
	if target == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", "", err
		}
		target = cwd
	} else if !filepath.IsAbs(target) {
		if abs, err := filepath.Abs(target); err == nil {
			target = abs
		}
	}
	resolved, err := client.ResolveContext(ctx, target)
	if err != nil {
		return "", "", fmt.Errorf("resolve context (pass --project to override): %w", err)
	}
	if client.Studio == "" {
		if s, ok := resolved["studio"].(string); ok {
			client.Studio = s
		}
	}
	if projectID == "" {
		if p, ok := resolved["project"].(map[string]any); ok {
			if id, ok := p["id"].(string); ok {
				projectID = id
			}
		}
	}
	if assetID == "" {
		if a, ok := resolved["asset"].(map[string]any); ok && a != nil {
			if id, ok := a["id"].(string); ok {
				assetID = id
			}
		}
	}
	if projectID == "" {
		return "", "", errors.New("could not resolve project ID; pass --project")
	}
	return projectID, assetID, nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	opts, rest, err := parseGlobalFlags(args)
	if err != nil {
		return err
	}
	if len(rest) == 0 || rest[0] == "help" || rest[0] == "--help" || rest[0] == "-h" {
		printUsage(stdout, opts.verbose)
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, opts.timeout)
	defer cancel()

	cmd := rest[0]
	subArgs := rest[1:]

	// Offline / standalone commands do not need Bridge running.
	switch cmd {
	case "auth":
		return runAuth(subArgs, opts, stdout, stderr, stdin)
	case "clone":
		return runProjectsClone(ctx, subArgs, opts, stdout, stderr)
	case "init":
		return runInit(subArgs, opts, stdout)
	case "add":
		return runAdd(subArgs, opts, stdout)
	case "check":
		return runCheck(opts, stdout, stderr)
	case "projects":
		if len(subArgs) > 0 && subArgs[0] == "clone" {
			return runProjectsClone(ctx, subArgs[1:], opts, stdout, stderr)
		}
	case "pull", "get-latest":
		if hasFlag(subArgs, "--all") {
			return runPullAll(ctx, subArgs, opts, stdout, stderr)
		}
		if !hasPositionalArg(subArgs) {
			if cwd, cwdErr := os.Getwd(); cwdErr == nil {
				if repoRoot, manifestPath, found, mErr := manifest.FindManifest(cwd); mErr == nil && found {
					return runManifestSyncOrUpdate(ctx, repoRoot, manifestPath, false, subArgs, opts, stdout, stderr)
				}
			}
		}
	case "sync":
		if !hasPositionalArg(subArgs) {
			if cwd, cwdErr := os.Getwd(); cwdErr == nil {
				if repoRoot, manifestPath, found, mErr := manifest.FindManifest(cwd); mErr == nil && found {
					if !opts.jsonOutput {
						fmt.Fprintln(stderr, "Note: 'clst pull' is the primary command for manifest downloads.")
					}
					return runManifestSyncOrUpdate(ctx, repoRoot, manifestPath, false, subArgs, opts, stdout, stderr)
				}
			}
		}
	case "update":
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		repoRoot, manifestPath, found, err := manifest.FindManifest(cwd)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("%s not found; run 'clst init' first", manifest.ManifestFilename)
		}
		return runManifestSyncOrUpdate(ctx, repoRoot, manifestPath, true, subArgs, opts, stdout, stderr)
	}

	client := newClient(opts, stderr)

	// Bridge serve does not dial an existing bridge.
	if cmd == "bridge" {
		return runBridge(ctx, client, subArgs, opts, stdout, stderr)
	}

	if cmd == "mcp" {
		if err := client.EnsureRunning(ctx); err != nil {
			return err
		}
	} else {
		connPR := newProgressReporter(stderr, opts.jsonOutput)
		connPR.Start("Connecting to Clustta Bridge...")
		err = client.EnsureRunning(ctx)
		connPR.Finish()
		if err != nil {
			return err
		}
	}

	switch cmd {
	case "mcp":
		srv := mcpserver.NewServer(client)
		return srv.Run(ctx, &mcp.StdioTransport{})
	case "studios":
		if len(subArgs) == 0 || subArgs[0] == "list" {
			pr := newProgressReporter(stderr, opts.jsonOutput)
			defer pr.Finish()
			pr.Start("Loading studios...")
			items, err := client.ListStudios(ctx)
			pr.Finish()
			if err != nil {
				return err
			}
			return printStudios(stdout, opts.jsonOutput, items)
		}
		return fmt.Errorf("unknown studios subcommand: %s", subArgs[0])
	case "dcc":
		if len(subArgs) == 0 || subArgs[0] == "list" {
			pr := newProgressReporter(stderr, opts.jsonOutput)
			defer pr.Finish()
			pr.Start("Detecting local DCCs...")
			items, err := client.ListDCCs(ctx)
			pr.Finish()
			if err != nil {
				return err
			}
			return printDCCs(stdout, opts.jsonOutput, items)
		}
		return fmt.Errorf("unknown dcc subcommand: %s", subArgs[0])
	case "projects":
		return runProjects(ctx, client, subArgs, opts, stdout, stderr)
	case "context":
		target := ""
		if len(subArgs) > 0 {
			target = subArgs[0]
		} else {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			target = cwd
		}
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Resolving context...")
		out, err := client.ResolveContext(ctx, target)
		pr.Finish()
		if err != nil {
			return err
		}
		return printContext(stdout, opts.jsonOutput, out)
	case "track":
		return runTrack(ctx, client, subArgs, opts, stdout, stderr)
	case "status":
		return runStatus(ctx, client, subArgs, opts, stdout, stderr)
	case "checkpoint", "commit":
		return runCheckpoint(ctx, client, subArgs, opts, stdout, stderr)
	case "checkpoint-group":
		return runCheckpointGroup(ctx, client, subArgs, opts, stdout, stderr)
	case "history", "log":
		return runAssetGet(ctx, client, subArgs, opts, stdout, stderr, "checkpoints")
	case "sync":
		return runAssetJob(ctx, client, subArgs, opts, stdout, stderr, "sync", map[string]any{})
	case "build":
		return runBuild(ctx, client, subArgs, opts, stdout, stderr)
	case "tag", "tags":
		return runTags(ctx, client, subArgs, opts, stdout, stderr)
	case "pull", "get-latest":
		return runGetLatest(ctx, client, subArgs, opts, stdout, stderr)
	case "revert":
		return runRevert(ctx, client, subArgs, opts, stdout, stderr)
	case "deps":
		return runDeps(ctx, client, subArgs, opts, stdout, stderr)
	case "query":
		return runDirectCommand(ctx, client, "query_entities", subArgs, opts, stdout, stderr)
	case "audit":
		return runDirectCommand(ctx, client, "audit_entities", subArgs, opts, stdout, stderr)
	case "batch":
		return runBatch(ctx, client, subArgs, opts, stdout, stderr, stdin)
	default:
		return fmt.Errorf("unknown command %q (run 'clst help' for usage)", cmd)
	}
}

func bridgePIDPath() (string, error) {
	tokenPath, err := bridge.BridgeTokenPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(tokenPath), ".bridge-headless.pid"), nil
}

func runBridge(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "serve":
		mcpserver.MountDefault()
		bridge.Start()
		if pidPath, err := bridgePIDPath(); err == nil {
			_ = os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0600)
			defer os.Remove(pidPath)
		}
		<-ctx.Done()
		bridge.Stop()
		return nil
	case "start":
		client.AutoStart = true
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Starting Clustta Bridge...")
		err := client.EnsureRunning(ctx)
		pr.Finish()
		if err != nil {
			return err
		}
		return printBridgeStatus(stdout, opts.jsonOutput, "running", client.BaseURL)
	case "stop":
		pidPath, err := bridgePIDPath()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(pidPath)
		if errors.Is(err, os.ErrNotExist) {
			if client.Health(ctx) == nil {
				return errors.New("Clustta Bridge is running under Clustta Desktop (not a headless clst process); close Desktop or disable Bridge in Settings")
			}
			return printBridgeStatus(stdout, opts.jsonOutput, "stopped", client.BaseURL)
		}
		if err != nil {
			return err
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			_ = os.Remove(pidPath)
			return fmt.Errorf("invalid bridge PID file: %w", err)
		}
		proc, err := os.FindProcess(pid)
		if err == nil {
			if runtime.GOOS == "windows" {
				_ = proc.Kill()
			} else if sigErr := proc.Signal(syscall.SIGTERM); sigErr != nil {
				_ = proc.Kill()
			}
		}
		_ = os.Remove(pidPath)
		return printBridgeStatus(stdout, opts.jsonOutput, "stopped", client.BaseURL)
	case "status":
		if err := client.Health(ctx); err != nil {
			return printBridgeStatus(stdout, opts.jsonOutput, "stopped", client.BaseURL)
		}
		return printBridgeStatus(stdout, opts.jsonOutput, "running", client.BaseURL)
	default:
		return fmt.Errorf("unknown bridge subcommand: %s", sub)
	}
}

func runProjects(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "list" {
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Loading projects...")
		items, err := client.ListProjects(ctx)
		pr.Finish()
		if err != nil {
			return err
		}
		return printProjects(stdout, opts.jsonOutput, items)
	}
	if args[0] == "create" {
		fs := flag.NewFlagSet("projects create", flag.ContinueOnError)
		fs.SetOutput(stderr)
		studio := fs.String("studio", opts.studio, "studio ID or name")
		name := fs.String("name", "", "project name")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if strings.TrimSpace(*studio) == "" || strings.TrimSpace(*name) == "" {
			return errors.New("usage: clst projects create --studio <studio> --name <name>")
		}
		pr, cb := progressPrinter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Creating project " + *name + "...")
		job, err := client.CreateProject(ctx, *studio, *name, cb)
		pr.Finish()
		if err != nil {
			return err
		}
		return printProjectCreated(stdout, opts.jsonOutput, *name, job.Result)
	}
	return fmt.Errorf("unknown projects subcommand: %s", args[0])
}

func runTrack(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("track", flag.ContinueOnError)
	fs.SetOutput(stderr)
	msg := fs.String("message", "", "checkpoint message")
	fs.StringVar(msg, "m", "", "checkpoint message")
	preview := fs.String("preview", "", "optional preview image path")
	assign := fs.Bool("assign", false, "assign asset to current user")
	syncAfter := fs.Bool("sync", false, "sync after tracking")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("usage: clst track <file> [-m msg] [--preview path] [--assign] [--sync]")
	}
	filePath := fs.Arg(0)
	projectID, _, err := resolveProjectAndAsset(ctx, client, opts, "")
	if err != nil {
		return err
	}
	body := map[string]any{
		"filePath":            filePath,
		"message":             *msg,
		"previewPath":         *preview,
		"assignToCurrentUser": *assign,
	}
	if *syncAfter {
		body["sync"] = true
	}
	path := fmt.Sprintf("/v1/projects/%s/assets", url.PathEscape(projectID))
	pr, cb := progressPrinter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start("Tracking " + filePath + "...")
	job, err := client.PostJob(ctx, path, body, cb)
	pr.Finish()
	if err != nil {
		return err
	}
	return printTrackedAsset(stdout, opts.jsonOutput, job.Result)
}

func resolveStatusID(ctx context.Context, client *bridgeclient.Client, projectID, ref string) (string, string, error) {
	ws, err := client.Workspace(ctx, projectID)
	if err != nil {
		return ref, ref, nil
	}
	statuses, _ := ws["statuses"].([]any)
	if len(statuses) == 0 {
		return ref, ref, nil
	}
	validNames := make([]string, 0, len(statuses))
	for _, raw := range statuses {
		s, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id := strField(s, "id")
		short := strField(s, "short_name")
		name := strField(s, "name")
		label := short
		if label == "" {
			label = name
		}
		if label != "" {
			validNames = append(validNames, label)
		}
		if strings.EqualFold(id, ref) || (short != "" && strings.EqualFold(short, ref)) || (name != "" && strings.EqualFold(name, ref)) {
			return id, label, nil
		}
	}
	return "", "", fmt.Errorf("unknown status %q (available: %s)", ref, strings.Join(validNames, ", "))
}

func runStatus(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	setStatus := ""
	mineOnly := false
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--mine":
			mineOnly = true
		case arg == "--set" && i+1 < len(args):
			i++
			setStatus = args[i]
		case strings.HasPrefix(arg, "--set="):
			setStatus = strings.TrimPrefix(arg, "--set=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown status flag: %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	target := ""
	if len(positional) > 0 {
		target = positional[0]
	}
	pr, cb := progressPrinter(stderr, opts.jsonOutput)
	defer pr.Finish()
	if setStatus == "" {
		pr.Start("Loading workspace status...")
		projectID, _, err := resolveProjectAndAsset(ctx, client, opts, target)
		if err != nil {
			return err
		}
		var ws map[string]any
		if mineOnly {
			ws, err = client.Workspace(ctx, projectID)
		} else {
			ws, err = client.WorkspaceAll(ctx, projectID)
		}
		pr.Finish()
		if err != nil {
			return err
		}
		return printWorkspace(stdout, opts.jsonOutput, ws)
	}
	pr.Start("Updating status...")
	projectID, assetID, err := resolveProjectAndAsset(ctx, client, opts, target)
	if err != nil {
		return err
	}
	if assetID == "" {
		return errors.New("asset could not be resolved; pass a tracked file path or asset ID")
	}
	statusID, statusLabel, err := resolveStatusID(ctx, client, projectID, strings.TrimSpace(setStatus))
	if err != nil {
		return err
	}
	var out any
	path := fmt.Sprintf("/v1/projects/%s/assets/%s/status", url.PathEscape(projectID), url.PathEscape(assetID))
	job, err := client.PostJob(ctx, path, map[string]any{"statusId": statusID}, cb)
	pr.Finish()
	if err != nil {
		return err
	}
	if len(job.Result) > 0 {
		_ = json.Unmarshal(job.Result, &out)
	}
	return printStatusUpdated(stdout, opts.jsonOutput, statusLabel, out)
}

func runCheckpoint(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("checkpoint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	msg := fs.String("message", "", "checkpoint message")
	fs.StringVar(msg, "m", "", "checkpoint message")
	preview := fs.String("preview", "", "optional preview image path")
	syncAfter := fs.Bool("sync", false, "sync after checkpoint")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("usage: clst checkpoint <file> -m <msg> [--preview path] [--sync]")
	}
	filePath := fs.Arg(0)
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		absPath = filePath
	}
	projectID, assetID, err := resolveProjectAndAsset(ctx, client, opts, absPath)
	if err != nil {
		return err
	}
	if assetID == "" {
		return errors.New("file is not tracked; run 'clst track' first")
	}
	body := map[string]any{
		"filePath":    absPath,
		"message":     *msg,
		"previewPath": *preview,
	}
	if *syncAfter {
		body["sync"] = true
	}
	path := fmt.Sprintf("/v1/projects/%s/assets/%s/checkpoints", url.PathEscape(projectID), url.PathEscape(assetID))
	pr, cb := progressPrinter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start("Creating checkpoint...")
	job, err := client.PostJob(ctx, path, body, cb)
	pr.Finish()
	if err != nil {
		return err
	}
	return printCheckpointCreated(stdout, opts.jsonOutput, job.Result)
}

func runCheckpointGroup(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("checkpoint-group", flag.ContinueOnError)
	fs.SetOutput(stderr)
	msg := fs.String("message", "", "group message")
	fs.StringVar(msg, "m", "", "group message")
	syncAfter := fs.Bool("sync", false, "sync after checkpoint group")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("usage: clst checkpoint-group <file1> [file2...] -m <msg> [--sync]")
	}
	projectID, _, err := resolveProjectAndAsset(ctx, client, opts, "")
	if err != nil {
		return err
	}
	items := make([]map[string]any, 0, fs.NArg())
	for _, f := range fs.Args() {
		items = append(items, map[string]any{"filePath": f})
	}
	body := map[string]any{"message": *msg, "items": items}
	if *syncAfter {
		body["sync"] = true
	}
	path := fmt.Sprintf("/v1/projects/%s/checkpoint-groups", url.PathEscape(projectID))
	pr, cb := progressPrinter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start("Creating checkpoint group...")
	job, err := client.PostJob(ctx, path, body, cb)
	pr.Finish()
	if err != nil {
		return err
	}
	return printCheckpointGroupCreated(stdout, opts.jsonOutput, job.Result)
}

func runAssetGet(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer, suffix string) error {
	target := ""
	if len(args) > 0 {
		target = args[0]
	}
	label := "Loading " + suffix + "..."
	switch suffix {
	case "checkpoints":
		label = "Loading history..."
	case "dependencies":
		label = "Loading dependencies..."
	}
	pr := newProgressReporter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start(label)
	projectID, assetID, err := resolveProjectAndAsset(ctx, client, opts, target)
	if err != nil {
		return err
	}
	if assetID == "" {
		return errors.New("asset could not be resolved")
	}
	var out any
	path := fmt.Sprintf("/v1/projects/%s/assets/%s/%s", url.PathEscape(projectID), url.PathEscape(assetID), suffix)
	err = client.GetJSON(ctx, path, &out)
	pr.Finish()
	if err != nil {
		return err
	}
	switch suffix {
	case "checkpoints":
		return printHistory(stdout, opts.jsonOutput, out)
	case "dependencies":
		return printDependencies(stdout, opts.jsonOutput, out)
	default:
		return printOutput(stdout, opts.jsonOutput, out)
	}
}

func runAssetJob(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer, suffix string, body map[string]any) error {
	target := ""
	if len(args) > 0 {
		target = args[0]
	}
	projectID, assetID, err := resolveProjectAndAsset(ctx, client, opts, target)
	if err != nil {
		return err
	}
	if assetID == "" {
		return errors.New("asset could not be resolved")
	}
	path := fmt.Sprintf("/v1/projects/%s/assets/%s/%s", url.PathEscape(projectID), url.PathEscape(assetID), suffix)
	pr, cb := progressPrinter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start(fmt.Sprintf("Running %s...", suffix))
	job, err := client.PostJob(ctx, path, body, cb)
	pr.Finish()
	if err != nil {
		return err
	}
	return printAssetActionResult(stdout, opts.jsonOutput, suffix, body, job.Result)
}

func runGetLatest(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("get-latest", flag.ContinueOnError)
	allowModified := fs.Bool("allow-modified", false, "allow overwriting locally modified files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runAssetJob(ctx, client, fs.Args(), opts, stdout, stderr, "get-latest", map[string]any{"allow_modified": *allowModified})
}

func runBuild(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	dryRun := false
	allowModified := false
	positional := make([]string, 0, len(args))
	for _, arg := range args {
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--allow-modified":
			allowModified = true
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Errorf("unknown build flag: %s", arg)
			}
			positional = append(positional, arg)
		}
	}
	target := ""
	if len(positional) > 0 {
		target = positional[0]
	}
	pr, cb := progressPrinter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start("Resolving build plan...")
	projectID, assetID, err := resolveProjectAndAsset(ctx, client, opts, target)
	if err != nil {
		return err
	}
	if assetID == "" {
		return errors.New("asset could not be resolved")
	}
	var plan map[string]any
	planPath := fmt.Sprintf("/v1/projects/%s/assets/%s/build-plan", url.PathEscape(projectID), url.PathEscape(assetID))
	if err := client.GetJSON(ctx, planPath, &plan); err != nil {
		return err
	}
	if dryRun {
		pr.Finish()
		return printBuildPlan(stdout, opts.jsonOutput, plan)
	}
	fp := strField(plan, "plan_fingerprint")
	if fp == "" {
		return errors.New("build-plan did not return plan_fingerprint")
	}
	body := map[string]any{"plan_fingerprint": fp, "allow_modified": allowModified}
	buildPath := fmt.Sprintf("/v1/projects/%s/assets/%s/build", url.PathEscape(projectID), url.PathEscape(assetID))
	pr.Start("Building dependencies...")
	job, err := client.PostJob(ctx, buildPath, body, cb)
	pr.Finish()
	if err != nil {
		return err
	}
	return printAssetActionResult(stdout, opts.jsonOutput, "build", body, job.Result)
}

func runTags(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "list" {
		rest := args
		if len(args) > 0 && args[0] == "list" {
			rest = args[1:]
		}
		target := ""
		if len(rest) > 0 {
			target = rest[0]
		}
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Loading tags...")
		projectID, assetID, err := resolveProjectAndAsset(ctx, client, opts, target)
		if err != nil {
			return err
		}
		if assetID == "" {
			return errors.New("asset could not be resolved")
		}
		var out any
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/checkpoint-tags", url.PathEscape(projectID), url.PathEscape(assetID))
		err = client.GetJSON(ctx, path, &out)
		pr.Finish()
		if err != nil {
			return err
		}
		return printCheckpointTags(stdout, opts.jsonOutput, out)
	}
	switch args[0] {
	case "set":
		tagName := ""
		tagID := ""
		positional := make([]string, 0, len(args)-1)
		for i := 1; i < len(args); i++ {
			arg := args[i]
			switch {
			case arg == "--name" && i+1 < len(args):
				i++
				tagName = args[i]
			case strings.HasPrefix(arg, "--name="):
				tagName = strings.TrimPrefix(arg, "--name=")
			case arg == "--tag-id" && i+1 < len(args):
				i++
				tagID = args[i]
			case strings.HasPrefix(arg, "--tag-id="):
				tagID = strings.TrimPrefix(arg, "--tag-id=")
			case strings.HasPrefix(arg, "-"):
				return fmt.Errorf("unknown tags set flag: %s", arg)
			default:
				positional = append(positional, arg)
			}
		}
		if len(positional) < 1 || strings.TrimSpace(tagName) == "" {
			return errors.New("usage: clst tag set <checkpoint-id> --name <tag> [--tag-id <id>]")
		}
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Saving tag...")
		projectID, _, err := resolveProjectAndAsset(ctx, client, opts, "")
		if err != nil {
			return err
		}
		checkpointID := positional[0]
		path := fmt.Sprintf("/v1/projects/%s/checkpoints/%s/tags", url.PathEscape(projectID), url.PathEscape(checkpointID))
		if tagID != "" {
			path += "/" + url.PathEscape(tagID)
		}
		var out any
		err = client.PostJSON(ctx, path, map[string]any{"name": strings.TrimSpace(tagName)}, &out)
		pr.Finish()
		if err != nil {
			return err
		}
		return printCheckpointTagSaved(stdout, opts.jsonOutput, out)
	case "delete":
		if len(args) < 2 {
			return errors.New("usage: clst tag delete <tag-id>")
		}
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Deleting tag...")
		projectID, _, err := resolveProjectAndAsset(ctx, client, opts, "")
		if err != nil {
			return err
		}
		tagID := args[1]
		path := fmt.Sprintf("/v1/projects/%s/checkpoint-tags/%s", url.PathEscape(projectID), url.PathEscape(tagID))
		err = client.DoJSON(ctx, "DELETE", path, nil, nil, "")
		pr.Finish()
		if err != nil {
			return err
		}
		if opts.jsonOutput {
			return printOutput(stdout, true, map[string]any{"deleted": tagID})
		}
		_, err = fmt.Fprintf(stdout, "Deleted tag %s\n", shortID(tagID))
		return err
	default:
		return fmt.Errorf("unknown tag subcommand: %s", args[0])
	}
}

func runRevert(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	to := ""
	allowModified := false
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--to" && i+1 < len(args):
			i++
			to = args[i]
		case strings.HasPrefix(arg, "--to="):
			to = strings.TrimPrefix(arg, "--to=")
		case arg == "--allow-modified":
			allowModified = true
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown revert flag: %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if to == "" {
		return errors.New("usage: clst revert <file|asset> --to <checkpoint-id> [--allow-modified]")
	}
	return runAssetJob(ctx, client, positional, opts, stdout, stderr, "revert", map[string]any{
		"checkpointId":   to,
		"allow_modified": allowModified,
	})
}

func runDeps(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "list" {
		rest := args
		if len(args) > 0 && args[0] == "list" {
			rest = args[1:]
		}
		return runAssetGet(ctx, client, rest, opts, stdout, stderr, "dependencies")
	}
	if args[0] == "add" {
		fs := flag.NewFlagSet("deps add", flag.ContinueOnError)
		depID := fs.String("target", "", "dependency asset ID")
		mode := fs.String("mode", "floating", "resolution mode: floating, pinned, or tagged")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *depID == "" {
			return errors.New("usage: clst deps add <file|asset> --target <dependency-id> [--mode floating|pinned|tagged]")
		}
		target := ""
		if fs.NArg() > 0 {
			target = fs.Arg(0)
		}
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Adding dependency...")
		projectID, assetID, err := resolveProjectAndAsset(ctx, client, opts, target)
		if err != nil {
			return err
		}
		var out any
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/dependencies", url.PathEscape(projectID), url.PathEscape(assetID))
		err = client.PostJSON(ctx, path, map[string]any{"dependency_id": *depID, "resolution_mode": *mode}, &out)
		pr.Finish()
		if err != nil {
			return err
		}
		return printDependencyAdded(stdout, opts.jsonOutput, out)
	}
	return fmt.Errorf("unknown deps subcommand: %s", args[0])
}

func runDirectCommand(ctx context.Context, client *bridgeclient.Client, name string, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	rawArgs := fs.String("args", `{"scope":{"source":"project"}}`, "JSON arguments for the command")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(*rawArgs), &parsed); err != nil {
		return fmt.Errorf("invalid --args JSON: %w", err)
	}
	label := "Running " + name + "..."
	switch name {
	case "query_entities":
		label = "Running query..."
	case "audit_entities":
		label = "Running audit..."
	}
	pr := newProgressReporter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start(label)
	projectID, _, err := resolveProjectAndAsset(ctx, client, opts, "")
	if err != nil {
		return err
	}
	out, err := client.RunCommand(ctx, projectID, name, parsed)
	pr.Finish()
	if err != nil {
		return err
	}
	return printDirectCommandResult(stdout, opts.jsonOutput, name, out)
}

func runBatch(ctx context.Context, client *bridgeclient.Client, args []string, opts globalOptions, stdout, stderr io.Writer, stdin io.Reader) error {
	if len(args) == 0 || args[0] == "list" {
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Loading batch commands...")
		items, err := client.ListCommands(ctx)
		pr.Finish()
		if err != nil {
			return err
		}
		return printCommands(stdout, opts.jsonOutput, items)
	}
	if args[0] == "execute" {
		fs := flag.NewFlagSet("batch execute", flag.ContinueOnError)
		command := fs.String("command", "", "batch command name")
		planID := fs.String("plan-id", "", "plan ID to execute")
		selectKeys := fs.String("select", "", "comma-separated selection keys")
		syncAfter := fs.Bool("sync", false, "sync project after executing")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *command == "" || *planID == "" {
			return errors.New("usage: clst batch execute --command <name> --plan-id <id> [--select k1,k2] [--sync]")
		}
		var keys []string
		if strings.TrimSpace(*selectKeys) != "" {
			for _, k := range strings.Split(*selectKeys, ",") {
				if trimmed := strings.TrimSpace(k); trimmed != "" {
					keys = append(keys, trimmed)
				}
			}
		}
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Executing batch command...")
		projectID, _, err := resolveProjectAndAsset(ctx, client, opts, "")
		if err != nil {
			return err
		}
		out, err := client.ExecuteCommand(ctx, projectID, *command, *planID, keys, *syncAfter)
		pr.Finish()
		if err != nil {
			return err
		}
		return printExecResult(stdout, opts.jsonOutput, out)
	}

	command := args[0]
	fs := flag.NewFlagSet("batch "+command, flag.ContinueOnError)
	rawArgs := fs.String("args", "", "JSON arguments for the batch command")
	dryRun := fs.Bool("dry-run", false, "plan without mutating project state")
	yes := fs.Bool("yes", false, "skip confirmation prompt")
	syncAfter := fs.Bool("sync", false, "sync project after executing")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	parsed := map[string]any{}
	if strings.TrimSpace(*rawArgs) != "" {
		if err := json.Unmarshal([]byte(*rawArgs), &parsed); err != nil {
			return fmt.Errorf("invalid --args JSON: %w", err)
		}
	}
	planPR := newProgressReporter(stderr, opts.jsonOutput)
	defer planPR.Finish()
	planPR.Start("Planning " + command + "...")
	projectID, _, err := resolveProjectAndAsset(ctx, client, opts, "")
	if err != nil {
		return err
	}
	plan, err := client.PlanCommand(ctx, projectID, command, parsed)
	planPR.Finish()
	if err != nil {
		return err
	}
	if *dryRun {
		return printPlan(stdout, opts.jsonOutput, plan)
	}
	if !*yes {
		planID, _ := plan["plan_id"].(string)
		fmt.Fprintf(stderr, "Apply plan %s for %s locally? [y/N]: ", planID, command)
		reader := bufio.NewReader(stdin)
		line, _ := reader.ReadString('\n')
		answer := strings.ToLower(strings.TrimSpace(line))
		if answer != "y" && answer != "yes" {
			return errors.New("aborted")
		}
	}
	planID, _ := plan["plan_id"].(string)
	execPR := newProgressReporter(stderr, opts.jsonOutput)
	defer execPR.Finish()
	execPR.Start("Executing " + command + "...")
	out, err := client.ExecuteCommand(ctx, projectID, command, planID, nil, *syncAfter)
	execPR.Finish()
	if err != nil {
		return err
	}
	return printExecResult(stdout, opts.jsonOutput, out)
}

func hasPositionalArg(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--cache-dir" && i+1 < len(args) {
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		return true
	}
	return false
}
