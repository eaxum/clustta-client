package projectactivity

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

const (
	AssetCreatedEvent      = "asset.created"
	AssetDeletedEvent      = "asset.deleted"
	AssetUpdatedEvent      = "asset.updated"
	AssetAssignedEvent     = "asset.assigned"
	AssetReassignedEvent   = "asset.reassigned"
	AssetUnassignedEvent   = "asset.unassigned"
	AssetTrashedEvent      = "asset.trashed"
	AssetRestoredEvent     = "asset.restored"
	StatusChangedEvent     = "status.changed"
	CheckpointCreatedEvent = "checkpoint.created"
)

type AssetActivityEvent struct {
	AssetID            string
	AssetName          string
	CheckpointID       string
	AssigneeIDs        []string
	Kind               string
	Summary            string
	AssignedUserID     string
	AssignedSummary    string
	PreviousAssigneeID string
	AssigneeID         string
	PreviousStatusID   string
	StatusID           string
}

func (event AssetActivityEvent) SummaryFor(userID string) string {
	if userID != "" && userID == event.AssignedUserID && event.AssignedSummary != "" {
		return event.AssignedSummary
	}
	return event.Summary
}

type assetActivityState struct {
	ID              string `db:"id"`
	Name            string `db:"name"`
	StatusID        string `db:"status_id"`
	StatusName      string `db:"status_name"`
	StatusShortName string `db:"status_short_name"`
	AssigneeID      string `db:"assignee_id"`
	AssigneeName    string `db:"assignee_name"`
	AssetTypeID     string `db:"asset_type_id"`
	AssetTypeName   string `db:"asset_type_name"`
	CollectionID    string `db:"collection_id"`
	CollectionName  string `db:"collection_name"`
	IsResource      bool   `db:"is_resource"`
	Trashed         bool   `db:"trashed"`
	Description     string `db:"description"`
	Extension       string `db:"extension"`
	IsLink          bool   `db:"is_link"`
	Pointer         string `db:"pointer"`
	PreviewID       string `db:"preview_id"`
}

type AssetActivitySnapshot struct {
	ids    []string
	states map[string]assetActivityState
	err    error
}

func (snapshot AssetActivitySnapshot) Err() error {
	return snapshot.err
}

func readAssetActivity(tx *sqlx.Tx, id string) (assetActivityState, error) {
	var state assetActivityState
	err := tx.Get(&state, `
		SELECT a.id, a.name, a.status_id, COALESCE(s.name, '') AS status_name, COALESCE(s.short_name, '') AS status_short_name,
		       a.assignee_id, COALESCE(NULLIF(TRIM(COALESCE(u.first_name, '') || ' ' || COALESCE(u.last_name, '')), ''), u.username, '') AS assignee_name,
		       a.asset_type_id, COALESCE(t.name, '') AS asset_type_name,
		       a.collection_id, COALESCE(NULLIF(TRIM(c.collection_path, '/'), ''), c.name, '') AS collection_name,
		       a.is_resource, a.trashed, a.description, a.extension, a.is_link, a.pointer, a.preview_id
		FROM asset a
		LEFT JOIN status s ON s.id = a.status_id
		LEFT JOIN "user" u ON u.id = a.assignee_id
		LEFT JOIN asset_type t ON t.id = a.asset_type_id
		LEFT JOIN collection c ON c.id = a.collection_id
		WHERE a.id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return assetActivityState{}, nil
	}
	return state, err
}

// CaptureAssetIDs records pre-mutation asset state for explicit asset IDs.
func CaptureAssetIDs(tx *sqlx.Tx, ids []string) AssetActivitySnapshot {
	return captureAssetActivity(tx, ids)
}

func captureAssetActivity(tx *sqlx.Tx, ids []string) AssetActivitySnapshot {
	snapshot := AssetActivitySnapshot{states: make(map[string]assetActivityState, len(ids))}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, captured := snapshot.states[id]; captured {
			continue
		}
		state, err := readAssetActivity(tx, id)
		if err != nil {
			snapshot.err = err
			return snapshot
		}
		snapshot.ids = append(snapshot.ids, id)
		snapshot.states[id] = state
	}
	return snapshot
}

func (snapshot AssetActivitySnapshot) Events(tx *sqlx.Tx) ([]AssetActivityEvent, error) {
	if snapshot.err != nil {
		return nil, snapshot.err
	}
	var events []AssetActivityEvent
	for _, id := range snapshot.ids {
		before := snapshot.states[id]
		after, err := readAssetActivity(tx, id)
		if err != nil {
			return nil, err
		}
		events = append(events, assetTransitionEvents(before, after)...)
	}
	return events, nil
}

func assetTransitionEvents(before, after assetActivityState) []AssetActivityEvent {
	if after.ID == "" {
		if before.ID == "" {
			return nil
		}
		return []AssetActivityEvent{{
			AssetID:    before.ID,
			AssetName:  before.Name,
			Kind:       AssetDeletedEvent,
			Summary:    fmt.Sprintf("deleted %s", before.Name),
		}}
	}
	assignees := activityAssignees(after.AssigneeID)
	if before.ID == "" {
		if after.Trashed {
			return nil
		}
		events := []AssetActivityEvent{{
			AssetID:     after.ID,
			AssetName:   after.Name,
			Kind:        AssetCreatedEvent,
			Summary:     fmt.Sprintf("created %s in %s", after.Name, collectionActivityLabel(after)),
			AssigneeIDs: assignees,
		}}
		if after.AssigneeID != "" {
			events = append(events, assetAssignmentEvent(before, after))
		}
		return events
	}

	var events []AssetActivityEvent
	if before.StatusID != after.StatusID {
		events = append(events, AssetActivityEvent{
			AssetID:          after.ID,
			AssetName:        after.Name,
			Kind:             StatusChangedEvent,
			Summary:          statusActivitySummary(after),
			AssigneeIDs:      assignees,
			PreviousStatusID: before.StatusID,
			StatusID:         after.StatusID,
		})
	}
	if before.AssigneeID != after.AssigneeID {
		events = append(events, assetAssignmentEvent(before, after))
	}
	if before.Trashed != after.Trashed {
		kind := AssetRestoredEvent
		summary := fmt.Sprintf("restored %s", after.Name)
		if after.Trashed {
			kind = AssetTrashedEvent
			summary = fmt.Sprintf("moved %s to trash", after.Name)
		}
		events = append(events, AssetActivityEvent{
			AssetID:     after.ID,
			AssetName:   after.Name,
			Kind:        kind,
			Summary:     summary,
			AssigneeIDs: assignees,
		})
	}
	if metadata := assetMetadataSummary(before, after); metadata != "" {
		events = append(events, AssetActivityEvent{
			AssetID:     after.ID,
			AssetName:   after.Name,
			Kind:        AssetUpdatedEvent,
			Summary:     metadata,
			AssigneeIDs: assignees,
		})
	}
	return events
}

func assetAssignmentEvent(before, after assetActivityState) AssetActivityEvent {
	kind := AssetReassignedEvent
	if after.AssigneeID == "" {
		kind = AssetUnassignedEvent
	} else if before.AssigneeID == "" {
		kind = AssetAssignedEvent
	}
	event := AssetActivityEvent{
		AssetID:            after.ID,
		AssetName:          after.Name,
		Kind:               kind,
		Summary:            assignmentActivitySummary(before, after, false),
		AssigneeIDs:        activityAssignees(after.AssigneeID),
		PreviousAssigneeID: before.AssigneeID,
		AssigneeID:         after.AssigneeID,
	}
	if after.AssigneeID != "" {
		event.AssignedUserID = after.AssigneeID
		event.AssignedSummary = assignmentActivitySummary(before, after, true)
	}
	return event
}

func activityAssignees(id string) []string {
	if id == "" {
		return nil
	}
	return []string{id}
}

func activityLabel(name, fallback string) string {
	if name != "" {
		return name
	}
	return fallback
}

func collectionActivityLabel(asset assetActivityState) string {
	if asset.CollectionID == "" {
		return "project root"
	}
	return activityLabel(asset.CollectionName, "unknown collection")
}

func assetMetadataSummary(before, after assetActivityState) string {
	name := after.Name
	var changes []string
	if before.Name != after.Name {
		changes = append(changes, fmt.Sprintf("renamed %s to %s", before.Name, name))
	}
	if before.CollectionID != after.CollectionID {
		changes = append(changes, fmt.Sprintf("moved %s from %s to %s", name, collectionActivityLabel(before), collectionActivityLabel(after)))
	}
	if before.AssetTypeID != after.AssetTypeID {
		changes = append(changes, fmt.Sprintf("changed asset type of %s from %s to %s", name,
			activityLabel(before.AssetTypeName, "unknown type"), activityLabel(after.AssetTypeName, "unknown type")))
	}
	if before.IsResource != after.IsResource {
		if after.IsResource {
			changes = append(changes, fmt.Sprintf("changed %s from task to resource", name))
		} else {
			changes = append(changes, fmt.Sprintf("changed %s from resource to task", name))
		}
	}
	if before.Description != after.Description {
		changes = append(changes, fmt.Sprintf("updated description of %s", name))
	}
	if before.Extension != after.Extension {
		changes = append(changes, fmt.Sprintf("changed file extension of %s", name))
	}
	if before.IsLink != after.IsLink || before.Pointer != after.Pointer {
		changes = append(changes, fmt.Sprintf("updated link for %s", name))
	}
	if before.PreviewID != after.PreviewID {
		changes = append(changes, fmt.Sprintf("updated preview of %s", name))
	}
	return strings.Join(changes, " and ")
}

func statusActivitySummary(asset assetActivityState) string {
	status := strings.ToUpper(activityLabel(asset.StatusShortName, activityLabel(asset.StatusName, "unknown status")))
	status = strings.NewReplacer("[", "", "]", "").Replace(status)
	return fmt.Sprintf("changed the status of %s to [%s]", asset.Name, status)
}

func assignmentActivitySummary(before, after assetActivityState, forAssignee bool) string {
	previous := activityLabel(before.AssigneeName, "previous assignee")
	current := activityLabel(after.AssigneeName, "new assignee")
	if after.AssigneeID == "" {
		return fmt.Sprintf("removed %s as assignee of %s", previous, after.Name)
	}
	if forAssignee {
		return fmt.Sprintf("assigned %s to you", after.Name)
	}
	if before.AssigneeID == "" {
		return fmt.Sprintf("assigned %s to %s", after.Name, current)
	}
	return fmt.Sprintf("changed assignee of %s from %s to %s", after.Name, previous, current)
}

// RecordActivity persists the captured semantic events before the project commit.
func RecordActivity(tx *sqlx.Tx, actorID, actorName string, snapshot interface {
	Events(*sqlx.Tx) ([]AssetActivityEvent, error)
}) ([]AssetActivityEvent, error) {
	events, err := snapshot.Events(tx)
	if err != nil {
		return nil, err
	}
	if len(events) == 0 {
		return events, nil
	}
	for _, event := range events {
		if err := Append(tx, Event{
			ActorID: actorID, ActorName: actorName, Kind: event.Kind,
			TargetType: "asset", TargetID: event.AssetID, CheckpointID: event.CheckpointID,
			Summary: event.Summary, PreviousAssigneeID: event.PreviousAssigneeID, AssigneeID: event.AssigneeID,
			PreviousStatusID: event.PreviousStatusID, StatusID: event.StatusID,
		}); err != nil {
			return nil, err
		}
	}
	return events, nil
}
