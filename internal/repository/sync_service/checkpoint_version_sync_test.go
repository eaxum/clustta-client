package sync_service

import (
	"clustta/internal/repository/models"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
)

func insertVersionedCheckpoint(t *testing.T, tx *sqlx.Tx, id, assetId string, createdAt, version int64, synced bool) {
	t.Helper()
	tx.MustExec(`INSERT INTO asset_checkpoint (
		id, created_at, mtime, asset_id, xxhash_checksum, time_modified,
		file_size, chunks, author_id, group_id, version_number, synced
	) VALUES (?, ?, 1, ?, 'hash', 1, 1, '', 'author', 'group', ?, ?)`, id, createdAt, assetId, version, synced)
}

// pre24ServerCheckpoint mirrors a checkpoint as sent by a studio without
// schema 2.4: no version_number in the payload.
func pre24ServerCheckpoint(id, assetId string, createdAt int64) models.Checkpoint {
	return models.Checkpoint{
		Id:             id,
		AssetId:        assetId,
		MTime:          1,
		CreatedAt:      time.Unix(createdAt, 0).UTC().Format(time.RFC3339),
		XXHashChecksum: "hash",
		TimeModified:   1,
		FileSize:       1,
		AuthorUID:      "author",
		GroupId:        "group",
	}
}

func assertCheckpointVersions(t *testing.T, tx *sqlx.Tx, want map[string]int64) {
	t.Helper()
	for id, version := range want {
		var got int64
		if err := tx.Get(&got, "SELECT version_number FROM asset_checkpoint WHERE id = ?", id); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if got != version {
			t.Fatalf("%s: expected version %d, got %d", id, version, got)
		}
	}
}

func TestDiscardAssetChangesKeepsLocalVersionsAgainstPre24Server(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "boy", "Boy")
	insertVersionedCheckpoint(t, tx, "cp-1", "boy", 100, 1, true)
	insertVersionedCheckpoint(t, tx, "cp-3", "boy", 300, 3, true)

	asset := models.Asset{Id: "boy", MTime: 1, CreatedAt: "1", Name: "Boy", Extension: "blend", StatusId: "status", AssetTypeId: "type"}
	serverData := ProjectData{
		Assets: []models.Asset{asset},
		AssetCheckpoints: []models.Checkpoint{
			// The server-only checkpoint is older than cp-3 but must not take its number.
			pre24ServerCheckpoint("cp-server", "boy", 200),
			pre24ServerCheckpoint("cp-3", "boy", 300),
			pre24ServerCheckpoint("cp-1", "boy", 100),
		},
	}
	if err := DiscardAssetChanges(tx, serverData, "boy"); err != nil {
		t.Fatal(err)
	}
	assertCheckpointVersions(t, tx, map[string]int64{"cp-1": 1, "cp-3": 3, "cp-server": 4})
}

func TestDiscardAllChangesKeepsLocalVersionsAgainstPre24Server(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "boy", "Boy")
	insertVersionedCheckpoint(t, tx, "cp-1", "boy", 100, 1, true)
	// A synced checkpoint with an unsynced local edit is deleted and rewritten
	// from the server payload by DiscardAllChanges.
	insertVersionedCheckpoint(t, tx, "cp-edited", "boy", 200, 4, false)

	serverData := ProjectData{
		AssetCheckpoints: []models.Checkpoint{
			pre24ServerCheckpoint("cp-1", "boy", 100),
			pre24ServerCheckpoint("cp-server", "boy", 150),
			pre24ServerCheckpoint("cp-edited", "boy", 200),
		},
	}
	if err := DiscardAllChanges(tx, serverData); err != nil {
		t.Fatal(err)
	}
	assertCheckpointVersions(t, tx, map[string]int64{"cp-1": 1, "cp-edited": 4, "cp-server": 5})
}

func TestFullPullKeepsLocalVersionsAgainstPre24Server(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "boy", "Boy")
	insertVersionedCheckpoint(t, tx, "cp-1", "boy", 100, 1, true)
	insertVersionedCheckpoint(t, tx, "cp-3", "boy", 300, 3, true)

	data := ProjectData{
		AssetCheckpoints: []models.Checkpoint{
			pre24ServerCheckpoint("cp-server", "boy", 200),
			pre24ServerCheckpoint("cp-3", "boy", 300),
			pre24ServerCheckpoint("cp-1", "boy", 100),
		},
	}
	if err := clearLocalDataKeepingCheckpointVersions(tx, &data); err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"cp-1": 1, "cp-3": 3, "cp-server": 4}
	for _, checkpoint := range data.AssetCheckpoints {
		if checkpoint.VersionNumber != want[checkpoint.Id] {
			t.Fatalf("%s: expected version %d, got %d", checkpoint.Id, want[checkpoint.Id], checkpoint.VersionNumber)
		}
	}
	var remaining int
	if err := tx.Get(&remaining, "SELECT COUNT(*) FROM asset_checkpoint"); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("expected local data to be dropped, %d checkpoints left", remaining)
	}
}

func TestFullPullAdoptsServerVersions(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "boy", "Boy")
	insertVersionedCheckpoint(t, tx, "cp-1", "boy", 100, 2, true)

	serverCheckpoint := pre24ServerCheckpoint("cp-1", "boy", 100)
	serverCheckpoint.VersionNumber = 1
	data := ProjectData{AssetCheckpoints: []models.Checkpoint{serverCheckpoint}}
	if err := clearLocalDataKeepingCheckpointVersions(tx, &data); err != nil {
		t.Fatal(err)
	}
	if data.AssetCheckpoints[0].VersionNumber != 1 {
		t.Fatalf("server number overridden by local one: %d", data.AssetCheckpoints[0].VersionNumber)
	}
}

func TestDiscardAllChangesAdoptsServerVersionsForSurvivingRows(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "boy", "Boy")
	// Synced rows survive DiscardAllChanges and are skipped by INSERT OR IGNORE,
	// so their local backfill numbers must still converge to the server's.
	insertVersionedCheckpoint(t, tx, "cp-a", "boy", 100, 2, true)
	insertVersionedCheckpoint(t, tx, "cp-b", "boy", 200, 1, true)
	// A synced row without a server number keeps its local one.
	insertVersionedCheckpoint(t, tx, "cp-c", "boy", 300, 3, true)

	serverA := pre24ServerCheckpoint("cp-a", "boy", 100)
	serverA.VersionNumber = 1
	serverB := pre24ServerCheckpoint("cp-b", "boy", 200)
	serverB.VersionNumber = 2
	serverData := ProjectData{
		AssetCheckpoints: []models.Checkpoint{serverA, serverB, pre24ServerCheckpoint("cp-c", "boy", 300)},
	}
	if err := DiscardAllChanges(tx, serverData); err != nil {
		t.Fatal(err)
	}
	assertCheckpointVersions(t, tx, map[string]int64{"cp-a": 1, "cp-b": 2, "cp-c": 3})
}
