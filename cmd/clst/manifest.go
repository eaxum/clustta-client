package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"clustta/internal/manifest"
	projectindex "clustta/internal/project_index"
	"clustta/internal/repository/sync_service"
	"clustta/internal/settings"
	"clustta/internal/utils"
)

func remoteProjectURL(studio, studioURL, project string) string {
	base := strings.TrimRight(strings.TrimSpace(studioURL), "/")
	if base == "" {
		base = strings.TrimRight(constants.HOST, "/") + "/studio/" + url.PathEscape(studio)
	}
	return base + "/" + url.PathEscape(project)
}

func runAuth(args []string, opts globalOptions, stdout, stderr io.Writer, stdin io.Reader) error {
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "status":
		if auth_service.HasEnvToken() {
			payload := map[string]any{"authenticated": true, "source": auth_service.EnvClusttaToken, "host": auth_service.GetAuthHost()}
			if opts.jsonOutput {
				return printOutput(stdout, true, payload)
			}
			_, err := fmt.Fprintf(stdout, "Authenticated via %s (host: %s)\n", auth_service.EnvClusttaToken, auth_service.GetAuthHost())
			return err
		}
		user, err := auth_service.GetActiveUser()
		if err != nil {
			if opts.jsonOutput {
				return printOutput(stdout, true, map[string]any{"authenticated": false})
			}
			_, writeErr := fmt.Fprintln(stdout, "Not logged in. Run 'clst auth login' or set CLUSTTA_TOKEN.")
			return writeErr
		}
		payload := map[string]any{
			"authenticated": true,
			"source":        "keyring",
			"user_id":       user.Id,
			"username":      user.Username,
			"email":         user.Email,
			"host":          auth_service.GetAuthHost(),
		}
		if opts.jsonOutput {
			return printOutput(stdout, true, payload)
		}
		label := user.Email
		if label == "" {
			label = user.Username
		}
		_, err = fmt.Fprintf(stdout, "Logged in as %s (host: %s)\n", label, auth_service.GetAuthHost())
		return err

	case "login":
		username, password, host := "", "", ""
		useSSO := false
		for i := 1; i < len(args); i++ {
			arg := args[i]
			switch {
			case arg == "--username" && i+1 < len(args):
				i++
				username = args[i]
			case strings.HasPrefix(arg, "--username="):
				username = strings.TrimPrefix(arg, "--username=")
			case arg == "--password" && i+1 < len(args):
				i++
				password = args[i]
			case strings.HasPrefix(arg, "--password="):
				password = strings.TrimPrefix(arg, "--password=")
			case arg == "--host" && i+1 < len(args):
				i++
				host = args[i]
			case strings.HasPrefix(arg, "--host="):
				host = strings.TrimPrefix(arg, "--host=")
			case arg == "--sso":
				useSSO = true
			default:
				return fmt.Errorf("unknown auth login flag: %s", arg)
			}
		}
		if host == "" {
			host = auth_service.DefaultAuthHost
		}
		if useSSO {
			tok, err := auth_service.LoginWithSSO(host, "", auth_service.AuthModeGlobal, "")
			if err != nil {
				return err
			}
			if opts.jsonOutput {
				return printOutput(stdout, true, map[string]any{"authenticated": true, "user": tok.User.Email, "host": host})
			}
			_, err = fmt.Fprintf(stdout, "Logged in as %s\n", tok.User.Email)
			return err
		}
		reader := bufio.NewReader(stdin)
		if username == "" {
			fmt.Fprint(stderr, "Username or email: ")
			line, _ := reader.ReadString('\n')
			username = strings.TrimSpace(line)
		}
		if password == "" {
			fmt.Fprint(stderr, "Password: ")
			line, _ := reader.ReadString('\n')
			password = strings.TrimSpace(line)
		}
		if username == "" || password == "" {
			return errors.New("username and password are required")
		}
		pr := newProgressReporter(stderr, opts.jsonOutput)
		defer pr.Finish()
		pr.Start("Signing in...")
		tok, err := auth_service.LoginWithHost(username, password, host, auth_service.AuthModeGlobal, "")
		pr.Finish()
		if err != nil {
			return err
		}
		if opts.jsonOutput {
			return printOutput(stdout, true, map[string]any{"authenticated": true, "user": tok.User.Email, "host": host})
		}
		_, err = fmt.Fprintf(stdout, "Logged in as %s\n", tok.User.Email)
		return err

	case "logout":
		if err := auth_service.Logout(); err != nil {
			return err
		}
		if opts.jsonOutput {
			return printOutput(stdout, true, map[string]any{"authenticated": false})
		}
		_, err := fmt.Fprintln(stdout, "Logged out.")
		return err

	default:
		return fmt.Errorf("unknown auth subcommand: %s", sub)
	}
}

func slugifyStudio(value string) string {
	s := strings.ToLower(strings.TrimSpace(value))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

func resolveLocalStudio(ref string) (studioID, studioURL string, ok bool) {
	studios, err := projectindex.ListStudios(false)
	if err != nil {
		return "", "", false
	}
	wantSlug := slugifyStudio(ref)
	for _, s := range studios {
		if strings.EqualFold(s.Id, ref) || strings.EqualFold(s.Name, ref) || slugifyStudio(s.Name) == wantSlug {
			id := s.Id
			if id == "" {
				id = s.Name
			}
			if s.HostingMode == "cloud" {
				return id, "", true
			}
			return id, s.Url, true
		}
	}
	return "", "", false
}

func parseCloneTarget(target string) (studio, project, studioURL string, err error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", "", "", errors.New("clone target is required")
	}
	if strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "http://") {
		u, parseErr := url.Parse(target)
		if parseErr != nil || u.Host == "" {
			return "", "", "", fmt.Errorf("invalid clone URL %q", target)
		}
		trimmedPath := strings.Trim(u.Path, "/")
		if trimmedPath == "" {
			return "", "", "", fmt.Errorf("clone URL %q is missing a project name", target)
		}
		parts := strings.Split(trimmedPath, "/")
		if len(parts) >= 3 && parts[0] == "studio" {
			studio = parts[1]
			project = parts[2]
			studioURL = u.Scheme + "://" + u.Host + "/studio/" + studio
			return studio, project, studioURL, nil
		}
		project = parts[len(parts)-1]
		prefix := ""
		if len(parts) > 1 {
			prefix = "/" + strings.Join(parts[:len(parts)-1], "/")
		}
		return u.Host, project, u.Scheme + "://" + u.Host + prefix, nil
	}

	parts := strings.Split(target, "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", "", "", fmt.Errorf("invalid clone target %q (expected <studio>/<project> or https://.../project)", target)
	}
	studio = strings.TrimSpace(parts[0])
	project = strings.TrimSpace(parts[1])
	if resolvedID, resolvedURL, ok := resolveLocalStudio(studio); ok {
		studio = resolvedID
		studioURL = resolvedURL
	}
	return studio, project, studioURL, nil
}

func runProjectsClone(ctx context.Context, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	studio, project, studioURL, destDB, workDir := opts.studio, opts.project, "", "", ""
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--studio" && i+1 < len(args):
			i++
			studio = args[i]
		case strings.HasPrefix(arg, "--studio="):
			studio = strings.TrimPrefix(arg, "--studio=")
		case arg == "--project" && i+1 < len(args):
			i++
			project = args[i]
		case strings.HasPrefix(arg, "--project="):
			project = strings.TrimPrefix(arg, "--project=")
		case arg == "--studio-url" && i+1 < len(args):
			i++
			studioURL = args[i]
		case strings.HasPrefix(arg, "--studio-url="):
			studioURL = strings.TrimPrefix(arg, "--studio-url=")
		case arg == "--dest" && i+1 < len(args):
			i++
			destDB = args[i]
		case strings.HasPrefix(arg, "--dest="):
			destDB = strings.TrimPrefix(arg, "--dest=")
		case arg == "--working-dir" && i+1 < len(args):
			i++
			workDir = args[i]
		case strings.HasPrefix(arg, "--working-dir="):
			workDir = strings.TrimPrefix(arg, "--working-dir=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown clone flag: %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) >= 1 && (studio == "" || project == "") {
		parsedStudio, parsedProject, parsedURL, err := parseCloneTarget(positional[0])
		if err != nil {
			return err
		}
		if studio == "" {
			studio = parsedStudio
		}
		if project == "" {
			project = parsedProject
		}
		if studioURL == "" {
			studioURL = parsedURL
		}
		if len(positional) >= 2 && workDir == "" {
			workDir = positional[1]
			if destDB == "" {
				destDB = filepath.Join(workDir, manifest.LocalDataDirName, project+".clst")
			}
		}
	}
	if studio == "" || project == "" {
		return errors.New("usage: clst clone <studio/project | url> [dir]  (or --studio <id> --project <id>)")
	}
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return fmt.Errorf("authentication required: %w (run 'clst auth login' or set CLUSTTA_TOKEN)", err)
	}
	if destDB == "" {
		sharedDir, dirErr := settings.GetSharedProjectDirectory()
		if dirErr != nil {
			destDB = filepath.Join(".", manifest.LocalDataDirName, project+".clst")
		} else {
			destDB = filepath.Join(sharedDir, studio, project+".clst")
		}
	}
	if workDir == "" {
		workDir = filepath.Dir(destDB)
	}
	if err := os.MkdirAll(filepath.Dir(destDB), 0755); err != nil {
		return err
	}
	remote := remoteProjectURL(studio, studioURL, project)
	pr := newProgressReporter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start("Cloning " + project + "...")
	err = sync_service.CloneProjectMetadataOnly(ctx, remote, destDB, studio, workDir, user, sync_service.SyncOptions{
		OnlyLatestCheckpoints: false,
		AssetDependencies:     true,
	}, func(current, total int, message, extra string) {
		if total > 0 {
			label := message
			if extra != "" {
				label = label + " | " + extra
			}
			pr.Update(label, (current*100)/total)
		}
	})
	pr.Finish()
	if err != nil {
		return err
	}
	if opts.jsonOutput {
		return printOutput(stdout, true, map[string]any{"studio": studio, "project": project, "db_path": destDB, "working_directory": workDir})
	}
	_, err = fmt.Fprintf(stdout, "Cloned %s into %s\n", project, destDB)
	return err
}

func runInit(args []string, opts globalOptions, stdout io.Writer) error {
	studio, project, studioURL, outputDir := opts.studio, opts.project, "", "assets"
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--studio" && i+1 < len(args):
			i++
			studio = args[i]
		case strings.HasPrefix(arg, "--studio="):
			studio = strings.TrimPrefix(arg, "--studio=")
		case arg == "--project" && i+1 < len(args):
			i++
			project = args[i]
		case strings.HasPrefix(arg, "--project="):
			project = strings.TrimPrefix(arg, "--project=")
		case arg == "--studio-url" && i+1 < len(args):
			i++
			studioURL = args[i]
		case strings.HasPrefix(arg, "--studio-url="):
			studioURL = strings.TrimPrefix(arg, "--studio-url=")
		case arg == "--output-dir" && i+1 < len(args):
			i++
			outputDir = args[i]
		case strings.HasPrefix(arg, "--output-dir="):
			outputDir = strings.TrimPrefix(arg, "--output-dir=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown init flag: %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) >= 1 && (studio == "" || project == "") {
		parsedStudio, parsedProject, parsedURL, err := parseCloneTarget(positional[0])
		if err != nil {
			return err
		}
		if studio == "" {
			studio = parsedStudio
		}
		if project == "" {
			project = parsedProject
		}
		if studioURL == "" {
			studioURL = parsedURL
		}
	} else if studio != "" {
		if resolvedID, resolvedURL, ok := resolveLocalStudio(studio); ok {
			studio = resolvedID
			if studioURL == "" {
				studioURL = resolvedURL
			}
		}
	}
	if studio == "" || project == "" {
		return errors.New("usage: clst init <studio/project | url> [--output-dir assets]  (or --studio <name-or-id> --project <name-or-id>)")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	m := manifest.Manifest{
		Version:   manifest.SchemaVersion,
		Studio:    studio,
		StudioURL: studioURL,
		Project:   project,
		OutputDir: outputDir,
		Assets:    map[string]manifest.AssetSpec{},
	}
	target := filepath.Join(cwd, manifest.ManifestFilename)
	if err := manifest.SaveManifest(target, m); err != nil {
		return err
	}
	if opts.jsonOutput {
		return printOutput(stdout, true, m)
	}
	_, err = fmt.Fprintf(stdout, "Initialized %s (output_dir: %s)\n", manifest.ManifestFilename, m.NormalizedOutputDir())
	return err
}

func runAdd(args []string, opts globalOptions, stdout io.Writer) error {
	tag, checkpoint := "", ""
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--tag" && i+1 < len(args):
			i++
			tag = args[i]
		case strings.HasPrefix(arg, "--tag="):
			tag = strings.TrimPrefix(arg, "--tag=")
		case arg == "--checkpoint" && i+1 < len(args):
			i++
			checkpoint = args[i]
		case strings.HasPrefix(arg, "--checkpoint="):
			checkpoint = strings.TrimPrefix(arg, "--checkpoint=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown add flag: %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) < 1 || (tag == "" && checkpoint == "") || (tag != "" && checkpoint != "") {
		return errors.New("usage: clst add <asset-id> (--tag <name> | --checkpoint <id>)")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	_, manifestPath, found, err := manifest.FindManifest(cwd)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%s not found; run 'clst init' first", manifest.ManifestFilename)
	}
	m, err := manifest.LoadManifest(manifestPath)
	if err != nil {
		return err
	}
	assetID := positional[0]
	m.Assets[assetID] = manifest.AssetSpec{Tag: tag, Checkpoint: checkpoint}
	if err := manifest.SaveManifest(manifestPath, m); err != nil {
		return err
	}
	if opts.jsonOutput {
		return printOutput(stdout, true, map[string]any{"asset_id": assetID, "spec": m.Assets[assetID]})
	}
	if tag != "" {
		_, err = fmt.Fprintf(stdout, "Added %s (tag: %s)\n", assetID, tag)
		return err
	}
	_, err = fmt.Fprintf(stdout, "Added %s (checkpoint: %s)\n", assetID, shortID(checkpoint))
	return err
}

func runCheck(opts globalOptions, stdout, stderr io.Writer) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	repoRoot, _, found, err := manifest.FindManifest(cwd)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%s not found; run 'clst init' first", manifest.ManifestFilename)
	}
	lockPath := filepath.Join(repoRoot, manifest.LockfileFilename)
	lock, err := manifest.LoadLockfile(lockPath)
	if err != nil {
		return err
	}
	pr := newProgressReporter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start("Checking files against lockfile...")
	report, err := manifest.CheckLockfile(repoRoot, lock)
	pr.Finish()
	if err != nil {
		return err
	}
	if opts.jsonOutput {
		if err := printOutput(stdout, true, report); err != nil {
			return err
		}
		if !report.OK {
			return errors.New("lockfile check failed")
		}
		return nil
	}
	if len(report.Entries) == 0 {
		fmt.Fprintln(stdout, "No entries in lockfile.")
		return nil
	}
	tw := newTabWriter(stdout)
	fmt.Fprintln(tw, "STATE\tCHECKPOINT\tASSET\tPATH")
	for _, e := range report.Entries {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", e.State, shortID(e.CheckpointID), shortID(e.AssetID), e.AssetPath)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if !report.OK {
		return errors.New("one or more files do not match clustta.lock")
	}
	return nil
}

func runManifestSyncOrUpdate(
	ctx context.Context,
	repoRoot, manifestPath string,
	isUpdate bool,
	args []string,
	opts globalOptions,
	stdout, stderr io.Writer,
) error {
	dryRun := false
	allowModified := false
	cacheDir := ""
	filterIDs := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dry-run":
			dryRun = true
		case arg == "--allow-modified":
			allowModified = true
		case arg == "--cache-dir" && i+1 < len(args):
			i++
			cacheDir = args[i]
		case strings.HasPrefix(arg, "--cache-dir="):
			cacheDir = strings.TrimPrefix(arg, "--cache-dir=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown flag: %s", arg)
		default:
			filterIDs = append(filterIDs, arg)
		}
	}

	m, err := manifest.LoadManifest(manifestPath)
	if err != nil {
		return err
	}
	dbPath := manifest.ResolveDBPath(repoRoot, m, cacheDir)
	remote := remoteProjectURL(m.Studio, m.StudioURL, m.Project)

	userID := ""
	if user, uErr := auth_service.GetActiveUser(); uErr == nil {
		userID = user.Id
	}

	pr := newProgressReporter(stderr, opts.jsonOutput)
	defer pr.Finish()
	if isUpdate {
		pr.Start("Updating manifest...")
	} else {
		pr.Start("Pulling assets...")
	}
	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		if dryRun {
			return fmt.Errorf("local project DB %s not found; run without --dry-run to clone", dbPath)
		}
		if userID == "" {
			return errors.New("authentication required to clone project (run 'clst auth login' or set CLUSTTA_TOKEN)")
		}
		if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
			return err
		}
		user := auth_service.User{Id: userID}
		if err := sync_service.CloneProjectMetadataOnly(ctx, remote, dbPath, m.Studio, repoRoot, user, sync_service.SyncOptions{
			OnlyLatestCheckpoints: false,
			AssetDependencies:     true,
		}, func(current, total int, message, extra string) {
			if total > 0 {
				label := message
				if extra != "" {
					label = label + " | " + extra
				}
				pr.Update(label, (current*100)/total)
			}
		}); err != nil {
			return err
		}
	}

	lockPath := filepath.Join(repoRoot, manifest.LockfileFilename)
	var existingLock *manifest.Lockfile
	if loaded, lErr := manifest.LoadLockfile(lockPath); lErr == nil {
		existingLock = &loaded
	}
	useLock := !isUpdate && existingLock != nil
	plan, err := manifest.BuildSyncPlan(repoRoot, dbPath, m, existingLock, useLock, filterIDs)
	if err != nil {
		return err
	}
	if dryRun {
		pr.Finish()
		if opts.jsonOutput {
			return printOutput(stdout, true, plan)
		}
		tw := newTabWriter(stdout)
		fmt.Fprintln(tw, "ACTION\tCHECKPOINT\tPATH")
		for _, item := range plan.Items {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", item.Action, shortID(item.CheckpointID), item.AssetPath)
		}
		return tw.Flush()
	}

	newLock, err := manifest.Materialize(ctx, repoRoot, plan, remote, userID, allowModified, pr.Callback())
	pr.Finish()
	if err != nil {
		return err
	}
	if err := manifest.SaveLockfile(lockPath, newLock); err != nil {
		return err
	}
	if opts.jsonOutput {
		return printOutput(stdout, true, newLock)
	}
	_, err = fmt.Fprintf(stdout, "Pulled %d file(s) to %s (mode: %s, lockfile updated).\n", len(newLock.Entries), plan.OutputDir, plan.Mode)
	return err
}

func hasFlag(args []string, flagName string) bool {
	for _, arg := range args {
		if arg == flagName {
			return true
		}
	}
	return false
}

func runPullAll(ctx context.Context, args []string, opts globalOptions, stdout, stderr io.Writer) error {
	dryRun := false
	allowModified := false
	cacheDir := ""
	outputDir := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--all":
		case arg == "--dry-run":
			dryRun = true
		case arg == "--allow-modified":
			allowModified = true
		case arg == "--cache-dir" && i+1 < len(args):
			i++
			cacheDir = args[i]
		case strings.HasPrefix(arg, "--cache-dir="):
			cacheDir = strings.TrimPrefix(arg, "--cache-dir=")
		case arg == "--output-dir" && i+1 < len(args):
			i++
			outputDir = args[i]
		case strings.HasPrefix(arg, "--output-dir="):
			outputDir = strings.TrimPrefix(arg, "--output-dir=")
		default:
			return fmt.Errorf("unknown pull flag: %s", arg)
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	var repoRoot, dbPath, studio, project string
	if mRoot, mPath, found, mErr := manifest.FindManifest(cwd); mErr == nil && found {
		m, loadErr := manifest.LoadManifest(mPath)
		if loadErr != nil {
			return loadErr
		}
		repoRoot = mRoot
		dbPath = manifest.ResolveDBPath(mRoot, m, cacheDir)
		studio = m.Studio
		project = m.Project
		if outputDir == "" {
			outputDir = m.NormalizedOutputDir()
		}
	} else if lRoot, lDB, lFound, lErr := manifest.FindLocalDB(cwd); lErr == nil && lFound {
		repoRoot = lRoot
		dbPath = lDB
		project = strings.TrimSuffix(filepath.Base(lDB), filepath.Ext(lDB))
		if outputDir == "" {
			outputDir = "."
		}
	} else {
		return errors.New("no clustta.manifest.json or .clustta/*.clst found in this directory or parent directories")
	}

	pr := newProgressReporter(stderr, opts.jsonOutput)
	defer pr.Finish()
	pr.Start("Resolving all project assets...")
	plan, err := manifest.BuildPullAllPlan(repoRoot, dbPath, studio, project, outputDir)
	if err != nil {
		return err
	}
	if dryRun {
		pr.Finish()
		if opts.jsonOutput {
			return printOutput(stdout, true, plan)
		}
		tw := newTabWriter(stdout)
		fmt.Fprintln(tw, "ACTION\tCHECKPOINT\tPATH")
		for _, item := range plan.Items {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", item.Action, shortID(item.CheckpointID), item.AssetPath)
		}
		return tw.Flush()
	}

	remoteURL, _ := utils.ResolveProjectRemoteURL(dbPath)
	userID := ""
	if user, uErr := auth_service.GetActiveUser(); uErr == nil {
		userID = user.Id
	}
	pr.Start("Pulling all assets...")
	result, err := manifest.Materialize(ctx, repoRoot, plan, remoteURL, userID, allowModified, pr.Callback())
	pr.Finish()
	if err != nil {
		return err
	}
	if opts.jsonOutput {
		return printOutput(stdout, true, result)
	}
	_, err = fmt.Fprintf(stdout, "Pulled %d asset(s) to %s.\n", len(result.Entries), plan.OutputDir)
	return err
}
