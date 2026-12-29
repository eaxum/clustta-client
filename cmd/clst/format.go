package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
)

func strField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func boolField(m map[string]any, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func intField(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

func newTabWriter(w io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func printStudios(w io.Writer, asJSON bool, items []map[string]any) error {
	if asJSON {
		return printOutput(w, true, items)
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No studios configured.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "NAME\tMODE\tACTIVE\tID")
	for _, s := range items {
		mode := strField(s, "hosting_mode")
		if mode == "" {
			mode = "local"
		}
		active := ""
		if boolField(s, "active") {
			active = "*"
		}
		id := strField(s, "id")
		if id == "" {
			id = "personal"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", strField(s, "name"), mode, active, id)
	}
	return tw.Flush()
}

func printDCCs(w io.Writer, asJSON bool, items []map[string]any) error {
	if asJSON {
		return printOutput(w, true, items)
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No supported DCC executables detected.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "DCC\tPATH")
	for _, d := range items {
		fmt.Fprintf(tw, "%s\t%s\n", strField(d, "name"), strField(d, "path"))
	}
	return tw.Flush()
}

func printProjects(w io.Writer, asJSON bool, items []map[string]any) error {
	if asJSON {
		return printOutput(w, true, items)
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No projects found.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "NAME\tTRACKED\tREMOTE\tWORKING DIRECTORY")
	for _, p := range items {
		fmt.Fprintf(
			tw,
			"%s\t%s\t%s\t%s\n",
			strField(p, "name"),
			yesNo(boolField(p, "is_tracked")),
			yesNo(boolField(p, "has_remote")),
			strField(p, "working_directory"),
		)
	}
	return tw.Flush()
}

func printContext(w io.Writer, asJSON bool, data map[string]any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	studio := strField(data, "studio")
	projName, projID, workDir := "", "", ""
	if p, ok := data["project"].(map[string]any); ok {
		projName = strField(p, "name")
		projID = strField(p, "id")
		workDir = strField(p, "working_directory")
	}
	assetLabel := "(none)"
	if a, ok := data["asset"].(map[string]any); ok && a != nil {
		name := strField(a, "name")
		ext := strField(a, "extension")
		id := strField(a, "id")
		if name != "" {
			assetLabel = fmt.Sprintf("%s%s (%s)", name, ext, id)
		} else if id != "" {
			assetLabel = id
		}
	}
	fmt.Fprintf(w, "Studio:   %s\n", studio)
	if projName != "" {
		fmt.Fprintf(w, "Project:  %s (%s)\n", projName, projID)
	} else {
		fmt.Fprintf(w, "Project:  %s\n", projID)
	}
	fmt.Fprintf(w, "Root:     %s\n", workDir)
	fmt.Fprintf(w, "Asset:    %s\n", assetLabel)
	return nil
}

func printWorkspace(w io.Writer, asJSON bool, data map[string]any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	statusNames := map[string]string{}
	if statuses, ok := data["statuses"].([]any); ok {
		for _, raw := range statuses {
			if s, ok := raw.(map[string]any); ok {
				label := strField(s, "short_name")
				if label == "" {
					label = strField(s, "name")
				}
				statusNames[strField(s, "id")] = label
			}
		}
	}
	assets, _ := data["assets"].([]any)
	if len(assets) == 0 {
		_, err := fmt.Fprintln(w, "No assets in project.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "NAME\tSTATUS\tSTATE\tPATH")
	for _, raw := range assets {
		a, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name := strField(a, "name") + strField(a, "extension")
		statusID := strField(a, "status_id")
		status := statusNames[statusID]
		if status == "" {
			status = strField(a, "status_short_name")
		}
		if status == "" {
			status = strField(a, "status")
		}
		if status == "" {
			status = statusID
		}
		state := strField(a, "file_status")
		if state == "" {
			state = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", name, status, state, strField(a, "asset_path"))
	}
	return tw.Flush()
}

func printBridgeStatus(w io.Writer, asJSON bool, status, url string) error {
	if asJSON {
		return printOutput(w, true, map[string]any{"status": status, "url": url})
	}
	if status == "running" {
		_, err := fmt.Fprintf(w, "Clustta Bridge is running at %s\n", url)
		return err
	}
	_, err := fmt.Fprintln(w, "Clustta Bridge is stopped.")
	return err
}

func printProjectCreated(w io.Writer, asJSON bool, name string, raw json.RawMessage) error {
	if asJSON {
		return printOutput(w, true, raw)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return printOutput(w, false, raw)
	}
	studio := strField(m, "studio_name")
	if studio == "" {
		studio = strField(m, "studio_id")
	}
	label := name
	if label == "" {
		label = strField(m, "project_id")
	}
	fmt.Fprintf(w, "Created project %q in %s\n", label, studio)
	if workDir := strField(m, "working_directory"); workDir != "" {
		fmt.Fprintf(w, "Workspace: %s\n", workDir)
	}
	return nil
}

func printTrackedAsset(w io.Writer, asJSON bool, raw json.RawMessage) error {
	if asJSON {
		return printOutput(w, true, raw)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return printOutput(w, false, raw)
	}
	asset, _ := m["asset"].(map[string]any)
	name := strField(asset, "name") + strField(asset, "extension")
	id := strField(asset, "id")
	if name != "" {
		_, err := fmt.Fprintf(w, "Tracked %s (%s)\n", name, id)
		return err
	}
	return printOutput(w, false, raw)
}

func printCommands(w io.Writer, asJSON bool, items []map[string]any) error {
	if asJSON {
		return printOutput(w, true, items)
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No commands available.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "COMMAND\tMODE\tRISK\tDESCRIPTION")
	for _, c := range items {
		desc := strField(c, "description")
		if len(desc) > 72 {
			desc = desc[:69] + "..."
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", strField(c, "name"), strField(c, "mode"), strField(c, "risk"), desc)
	}
	return tw.Flush()
}

func printPlan(w io.Writer, asJSON bool, plan map[string]any) error {
	if asJSON {
		return printOutput(w, true, plan)
	}
	changes, _ := plan["changes"].([]any)
	fmt.Fprintf(w, "Plan %s for %s (%d change(s))\n", strField(plan, "plan_id"), strField(plan, "command"), len(changes))
	if len(changes) > 0 {
		tw := newTabWriter(w)
		fmt.Fprintln(tw, "ENTITY\tACTION\tVALID\tDETAILS")
		for _, raw := range changes {
			ch, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			entityLabel := ""
			if ent, ok := ch["entity"].(map[string]any); ok {
				entityLabel = strField(ent, "name")
			}
			details := ""
			if errs, ok := ch["errors"].([]any); ok && len(errs) > 0 {
				details = fmt.Sprint(errs[0])
			} else if warns, ok := ch["warnings"].([]any); ok && len(warns) > 0 {
				details = fmt.Sprint(warns[0])
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", entityLabel, strField(ch, "action"), yesNo(boolField(ch, "valid")), details)
		}
		_ = tw.Flush()
	}
	for _, listKey := range []string{"warnings", "errors"} {
		if items, ok := plan[listKey].([]any); ok {
			for _, item := range items {
				fmt.Fprintf(w, "%s: %v\n", strings.ToUpper(listKey[:len(listKey)-1]), item)
			}
		}
	}
	return nil
}

func printExecResult(w io.Writer, asJSON bool, res map[string]any) error {
	if asJSON {
		return printOutput(w, true, res)
	}
	mode := "local-only"
	if !boolField(res, "local_only") {
		mode = "synced"
	}
	fmt.Fprintf(
		w,
		"Applied %d, skipped %d, failed %d (%s)\n",
		intField(res, "applied"),
		intField(res, "skipped"),
		intField(res, "failed"),
		mode,
	)
	if errs, ok := res["errors"].([]any); ok {
		for _, e := range errs {
			fmt.Fprintf(w, "Error: %v\n", e)
		}
	}
	return nil
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func int64Field(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	default:
		return 0
	}
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", (n+512)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatTime(raw string) string {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.Format("2006-01-02 15:04:05")
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Format("2006-01-02 15:04:05")
	}
	return raw
}

func printHistory(w io.Writer, asJSON bool, data any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	items, _ := data.([]any)
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No checkpoints found.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "ID\tCREATED\tSIZE\tLOCAL\tCOMMENT")
	for _, raw := range items {
		cp, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		fmt.Fprintf(
			tw,
			"%s\t%s\t%s\t%s\t%s\n",
			shortID(strField(cp, "id")),
			formatTime(strField(cp, "created_at")),
			formatBytes(int64Field(cp, "file_size")),
			yesNo(boolField(cp, "is_downloaded")),
			strField(cp, "comment"),
		)
	}
	return tw.Flush()
}

func printDependencies(w io.Writer, asJSON bool, data any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	items, _ := data.([]any)
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No dependencies found.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "DEPENDENCY\tMODE\tSELECTOR\tEDGE ID")
	for _, raw := range items {
		dep, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		target := strField(dep, "dependency_name")
		if target == "" {
			target = strField(dep, "dependency_id")
		}
		mode := strField(dep, "resolution_mode")
		if mode == "" {
			mode = "floating"
		}
		selector := "-"
		if cpID := strField(dep, "checkpoint_id"); cpID != "" {
			selector = shortID(cpID)
		} else if tagID := strField(dep, "asset_checkpoint_tag_id"); tagID != "" {
			selector = shortID(tagID)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", target, mode, selector, shortID(strField(dep, "id")))
	}
	return tw.Flush()
}

func printDependencyAdded(w io.Writer, asJSON bool, data any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	m, ok := data.(map[string]any)
	if !ok {
		_, err := fmt.Fprintln(w, "Dependency added.")
		return err
	}
	dep := strField(m, "dependency_name")
	if dep == "" {
		dep = strField(m, "dependency_id")
	}
	mode := strField(m, "resolution_mode")
	if mode == "" {
		mode = "floating"
	}
	_, err := fmt.Fprintf(w, "Added dependency %s (mode: %s, edge: %s)\n", dep, mode, shortID(strField(m, "id")))
	return err
}

func printStatusUpdated(w io.Writer, asJSON bool, statusID string, data any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	label := statusID
	suffix := ""
	if m, ok := data.(map[string]any); ok {
		if s := strField(m, "status"); s != "" {
			label = s
		} else if s := strField(m, "status_id"); s != "" && label == "" {
			label = s
		}
		if boolField(m, "requires_sync") {
			suffix = " (local-only)"
		}
	}
	_, err := fmt.Fprintf(w, "Updated status to %s%s\n", label, suffix)
	return err
}

func printCheckpointCreated(w io.Writer, asJSON bool, raw json.RawMessage) error {
	if asJSON {
		return printOutput(w, true, raw)
	}
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err == nil {
		if len(list) == 1 {
			cp := list[0]
			if comment := strField(cp, "comment"); comment != "" {
				_, err := fmt.Fprintf(w, "Created checkpoint %s: %s\n", shortID(strField(cp, "id")), comment)
				return err
			}
			_, err := fmt.Fprintf(w, "Created checkpoint %s\n", shortID(strField(cp, "id")))
			return err
		}
		_, err := fmt.Fprintf(w, "Created %d checkpoint(s)\n", len(list))
		return err
	}
	var cp map[string]any
	if err := json.Unmarshal(raw, &cp); err == nil {
		if comment := strField(cp, "comment"); comment != "" {
			_, err := fmt.Fprintf(w, "Created checkpoint %s: %s\n", shortID(strField(cp, "id")), comment)
			return err
		}
		_, err := fmt.Fprintf(w, "Created checkpoint %s\n", shortID(strField(cp, "id")))
		return err
	}
	_, err := fmt.Fprintln(w, "Checkpoint created.")
	return err
}

func printCheckpointGroupCreated(w io.Writer, asJSON bool, raw json.RawMessage) error {
	if asJSON {
		return printOutput(w, true, raw)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		_, writeErr := fmt.Fprintln(w, "Checkpoint group created.")
		return writeErr
	}
	groupID := strField(m, "group_id")
	if groupID == "" {
		groupID = strField(m, "id")
	}
	count := 0
	for _, key := range []string{"items", "checkpoints"} {
		if list, ok := m[key].([]any); ok {
			count = len(list)
			break
		}
	}
	if count > 0 {
		_, err := fmt.Fprintf(w, "Created checkpoint group %s (%d item(s))\n", shortID(groupID), count)
		return err
	}
	_, err := fmt.Fprintf(w, "Created checkpoint group %s\n", shortID(groupID))
	return err
}

func printAssetActionResult(w io.Writer, asJSON bool, suffix string, body map[string]any, raw json.RawMessage) error {
	if asJSON {
		return printOutput(w, true, raw)
	}
	var msg string
	switch suffix {
	case "sync":
		msg = "Synced asset."
	case "build":
		msg = "Built asset dependencies."
	case "get-latest":
		msg = "Updated asset to latest checkpoint."
	case "revert":
		to := strField(body, "checkpointId")
		if to == "" {
			to = strField(body, "checkpoint_id")
		}
		if to != "" {
			msg = fmt.Sprintf("Reverted asset to checkpoint %s.", shortID(to))
		} else {
			msg = "Reverted asset."
		}
	default:
		msg = "Done."
	}
	var m map[string]any
	if len(raw) > 0 && json.Unmarshal(raw, &m) == nil {
		if detail := strField(m, "message"); detail != "" {
			msg = detail
		} else if count := intField(m, "fetched"); count > 0 {
			msg = fmt.Sprintf("%s (%d fetched)", msg, count)
		}
	}
	_, err := fmt.Fprintln(w, msg)
	return err
}

func printDirectCommandResult(w io.Writer, asJSON bool, command string, data any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	m, ok := data.(map[string]any)
	if !ok {
		if list, ok := data.([]any); ok {
			_, err := fmt.Fprintf(w, "%d item(s)\n", len(list))
			return err
		}
		_, err := fmt.Fprintln(w, data)
		return err
	}
	if command == "audit_entities" {
		items := firstSlice(m, "issues", "findings", "entities", "items")
		if len(items) == 0 {
			_, err := fmt.Fprintln(w, "No audit issues found.")
			return err
		}
		tw := newTabWriter(w)
		fmt.Fprintln(tw, "TYPE\tNAME\tISSUE\tPATH")
		for _, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			issue := strField(item, "issue")
			if issue == "" {
				issue = strField(item, "message")
			}
			if issue == "" {
				issue = strField(item, "reason")
			}
			if issue == "" {
				issue = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", strField(item, "type"), strField(item, "name"), issue, strField(item, "path"))
		}
		return tw.Flush()
	}

	items := firstSlice(m, "entities", "items")
	if len(items) > 0 {
		tw := newTabWriter(w)
		fmt.Fprintln(tw, "TYPE\tNAME\tSTATUS\tPATH")
		for _, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			status := strField(item, "status")
			if meta, ok := item["metadata"].(map[string]any); ok && status == "" {
				status = strField(meta, "status")
				if status == "" {
					status = strField(meta, "state")
				}
			}
			if status == "" {
				status = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", strField(item, "type"), strField(item, "name"), status, strField(item, "path"))
		}
		return tw.Flush()
	}
	if command == "query_entities" {
		_, err := fmt.Fprintln(w, "No matching entities found.")
		return err
	}
	for k, v := range m {
		fmt.Fprintf(w, "%s: %v\n", k, v)
	}
	return nil
}

func firstSlice(m map[string]any, keys ...string) []any {
	for _, key := range keys {
		if items, ok := m[key].([]any); ok {
			return items
		}
	}
	return nil
}

func printBuildPlan(w io.Writer, asJSON bool, plan map[string]any) error {
	if asJSON {
		return printOutput(w, true, plan)
	}
	fp := strField(plan, "plan_fingerprint")
	items := firstSlice(plan, "items", "dependencies", "assets", "entries")
	fmt.Fprintf(w, "Build plan (%d item(s), fingerprint: %s)\n", len(items), shortID(fp))
	if len(items) == 0 {
		return nil
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "ASSET\tACTION\tSTATE\tPATH")
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name := strField(item, "asset_name")
		if name == "" {
			name = strField(item, "name")
		}
		if name == "" {
			name = shortID(strField(item, "asset_id"))
		}
		action := strField(item, "action")
		if action == "" {
			action = "-"
		}
		state := strField(item, "file_status")
		if state == "" {
			state = strField(item, "state")
		}
		if state == "" {
			state = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", name, action, state, strField(item, "asset_path"))
	}
	return tw.Flush()
}

func printCheckpointTags(w io.Writer, asJSON bool, data any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	items, _ := data.([]any)
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No checkpoint tags found.")
		return err
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "TAG\tCHECKPOINT\tID")
	for _, raw := range items {
		tag, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", strField(tag, "name"), shortID(strField(tag, "checkpoint_id")), shortID(strField(tag, "id")))
	}
	return tw.Flush()
}

func printCheckpointTagSaved(w io.Writer, asJSON bool, data any) error {
	if asJSON {
		return printOutput(w, true, data)
	}
	if m, ok := data.(map[string]any); ok {
		_, err := fmt.Fprintf(w, "Set tag %q on checkpoint %s (%s)\n", strField(m, "name"), shortID(strField(m, "checkpoint_id")), shortID(strField(m, "id")))
		return err
	}
	_, err := fmt.Fprintln(w, "Tag updated.")
	return err
}
