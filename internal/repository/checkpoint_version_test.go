package repository

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"clustta/internal/repository/models"

	"github.com/jmoiron/sqlx"
)

var testCheckpointCounter atomic.Int64

func createTestCheckpointRow(t *testing.T, tx *sqlx.Tx, assetId, message string) models.Checkpoint {
	t.Helper()
	checksum := fmt.Sprintf("checksum-%d", testCheckpointCounter.Add(1))
	checkpoint, err := CreateCheckpoint(
		tx, assetId, message, "[]", checksum, 1, 1, t.TempDir()+"/file", "author", "", "group",
		func(int, int, string, string) {})
	if err != nil {
		t.Fatal(err)
	}
	return checkpoint
}

func TestCheckpointVersionsAreSequentialPerAsset(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertDependencyAsset(t, tx, "asset-2")

	for want := int64(1); want <= 3; want++ {
		checkpoint := createTestCheckpointRow(t, tx, "asset-1", "")
		if checkpoint.VersionNumber != want {
			t.Fatalf("expected version %d, got %d", want, checkpoint.VersionNumber)
		}
	}

	other := createTestCheckpointRow(t, tx, "asset-2", "")
	if other.VersionNumber != 1 {
		t.Fatalf("expected independent numbering per asset, got %d", other.VersionNumber)
	}
}

func TestCheckpointVersionContinuesAfterExistingMaximum(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "v1", "asset-1", "group", 1)
	insertTestCheckpoint(t, tx, "v2", "asset-1", "group", 2)
	insertTestCheckpoint(t, tx, "v5", "asset-1", "group", 3)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 5 WHERE id = 'v5'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 1 WHERE id = 'v1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 2 WHERE id = 'v2'`); err != nil {
		t.Fatal(err)
	}

	checkpoint := createTestCheckpointRow(t, tx, "asset-1", "")
	if checkpoint.VersionNumber != 6 {
		t.Fatalf("expected version 6 after existing maximum 5, got %d", checkpoint.VersionNumber)
	}
}

func TestCheckpointVersionCountsTrashedCheckpoints(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	first := createTestCheckpointRow(t, tx, "asset-1", "")
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET trashed = 1 WHERE id = ?`, first.Id); err != nil {
		t.Fatal(err)
	}
	second := createTestCheckpointRow(t, tx, "asset-1", "")
	if second.VersionNumber != 2 {
		t.Fatalf("trashed checkpoint not counted, got %d", second.VersionNumber)
	}
}

func TestCheckpointAutoCommentMatchesVersionNumber(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	createTestCheckpointRow(t, tx, "asset-1", "")
	checkpoint := createTestCheckpointRow(t, tx, "asset-1", "")
	if checkpoint.VersionNumber != 2 {
		t.Fatalf("expected version 2, got %d", checkpoint.VersionNumber)
	}
	if checkpoint.Comment != "v0002" {
		t.Fatalf("expected comment v0002, got %q", checkpoint.Comment)
	}

	explicit := createTestCheckpointRow(t, tx, "asset-1", "  lighting update  ")
	if explicit.Comment != "lighting update" {
		t.Fatalf("explicit comment overridden: %q", explicit.Comment)
	}
}

func TestAddCheckpointAssignsVersionWhenMissing(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	if err := AddCheckpoint(tx, "cp-1", 100, "asset-1", "sum", 1, 1, "", "[]", "author", "", false); err != nil {
		t.Fatal(err)
	}
	if err := AddCheckpoint(tx, "cp-2", 200, "asset-1", "sum", 1, 1, "", "[]", "author", "", false); err != nil {
		t.Fatal(err)
	}
	var first, second int64
	if err := tx.Get(&first, `SELECT version_number FROM asset_checkpoint WHERE id = 'cp-1'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&second, `SELECT version_number FROM asset_checkpoint WHERE id = 'cp-2'`); err != nil {
		t.Fatal(err)
	}
	if first != 1 || second != 2 {
		t.Fatalf("expected 1,2 got %d,%d", first, second)
	}

	if err := AddCheckpoint(tx, "cp-3", 300, "asset-1", "sum", 1, 1, "", "[]", "author", "", false); err != nil {
		t.Fatal(err)
	}
	var third int64
	if err := tx.Get(&third, `SELECT version_number FROM asset_checkpoint WHERE id = 'cp-3'`); err != nil {
		t.Fatal(err)
	}
	if third != 3 {
		t.Fatalf("expected assigned version 3, got %d", third)
	}
}

func makeSyncCheckpoint(id, assetId string, version int64, mtime int, createdAtEpoch int64) models.Checkpoint {
	return models.Checkpoint{
		Id:             id,
		AssetId:        assetId,
		MTime:          mtime,
		CreatedAt:      time.Unix(createdAtEpoch, 0).UTC().Format(time.RFC3339),
		XXHashChecksum: "sum-" + id,
		TimeModified:   1,
		FileSize:       1,
		Chunks:         "[]",
		AuthorUID:      "author",
		GroupId:        "group",
		VersionNumber:  version,
	}
}

func syncCheckpointVersion(t *testing.T, tx *sqlx.Tx, id string) int64 {
	t.Helper()
	var version int64
	if err := tx.Get(&version, `SELECT version_number FROM asset_checkpoint WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	return version
}

func TestSaveCheckpointsAuthoritativeKeepsFreeNumber(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 1 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := []models.Checkpoint{makeSyncCheckpoint("remote", "asset-1", 2, 10, 200)}
	if err := SaveCheckpoints(tx, incoming, true); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "remote"); got != 2 {
		t.Fatalf("free number not kept, got %d", got)
	}
}

func TestSaveCheckpointsAuthoritativeRenumbersCollision(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 3 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := []models.Checkpoint{makeSyncCheckpoint("remote", "asset-1", 3, 10, 200)}
	if err := SaveCheckpoints(tx, incoming, true); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "remote"); got != 4 {
		t.Fatalf("colliding number not renumbered to max+1, got %d", got)
	}
	if got := syncCheckpointVersion(t, tx, "local"); got != 3 {
		t.Fatalf("existing number changed, got %d", got)
	}
}

func TestSaveCheckpointsAuthoritativeBatchCollisionsAreDistinct(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 2 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := []models.Checkpoint{
		makeSyncCheckpoint("remote-b", "asset-1", 3, 10, 200),
		makeSyncCheckpoint("remote-a", "asset-1", 3, 10, 100),
	}
	if err := SaveCheckpoints(tx, incoming, true); err != nil {
		t.Fatal(err)
	}
	a := syncCheckpointVersion(t, tx, "remote-a")
	b := syncCheckpointVersion(t, tx, "remote-b")
	if a == b {
		t.Fatalf("batch collision produced duplicate numbers: %d", a)
	}
	if a != 3 || b != 4 {
		t.Fatalf("expected deterministic order 3 then 4, got %d and %d", a, b)
	}
}

func TestSaveCheckpointsAuthoritativeNeverUpdatesExistingNumber(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 2, mtime = 1 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := makeSyncCheckpoint("local", "asset-1", 7, 100, 200)
	incoming.Comment = "newer comment"
	if err := SaveCheckpoints(tx, []models.Checkpoint{incoming}, true); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "local"); got != 2 {
		t.Fatalf("existing number mutated, got %d", got)
	}
	var comment string
	if err := tx.Get(&comment, `SELECT comment FROM asset_checkpoint WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}
	if comment != "newer comment" {
		t.Fatalf("mtime-gated comment update broken, got %q", comment)
	}
}

func TestSaveCheckpointsAuthoritativeAssignsZeroVersion(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 1 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := []models.Checkpoint{makeSyncCheckpoint("remote", "asset-1", 0, 10, 200)}
	if err := SaveCheckpoints(tx, incoming, true); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "remote"); got != 2 {
		t.Fatalf("zero version not assigned next, got %d", got)
	}
}

func TestSaveCheckpointsReplicaAdoptsIncomingNumber(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 3, mtime = 100 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := makeSyncCheckpoint("local", "asset-1", 4, 1, 200)
	if err := SaveCheckpoints(tx, []models.Checkpoint{incoming}, false); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "local"); got != 4 {
		t.Fatalf("replica did not adopt incoming number, got %d", got)
	}
}

func TestSaveCheckpointsReplicaKeepsCommentMtimeGated(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 3, mtime = 100, comment = 'local edit' WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := makeSyncCheckpoint("local", "asset-1", 4, 1, 200)
	incoming.Comment = "stale remote comment"
	if err := SaveCheckpoints(tx, []models.Checkpoint{incoming}, false); err != nil {
		t.Fatal(err)
	}
	var comment string
	if err := tx.Get(&comment, `SELECT comment FROM asset_checkpoint WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}
	if comment != "local edit" {
		t.Fatalf("comment not mtime-gated, got %q", comment)
	}
	if got := syncCheckpointVersion(t, tx, "local"); got != 4 {
		t.Fatalf("version not adopted, got %d", got)
	}
}

func TestSaveCheckpointsReplicaInsertsIncomingNumber(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	incoming := []models.Checkpoint{makeSyncCheckpoint("remote", "asset-1", 5, 10, 200)}
	if err := SaveCheckpoints(tx, incoming, false); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "remote"); got != 5 {
		t.Fatalf("replica insert lost incoming number, got %d", got)
	}
}

func TestSaveCheckpointsReplicaKeepsLocalNumberWhenIncomingIsZero(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 3, mtime = 100 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := makeSyncCheckpoint("local", "asset-1", 0, 200, 200)
	if err := SaveCheckpoints(tx, []models.Checkpoint{incoming}, false); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "local"); got != 3 {
		t.Fatalf("pre-2.4 payload wiped local number, got %d", got)
	}
}

func TestSaveCheckpointsReplicaAssignsNumberForZeroInsert(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "local", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 2 WHERE id = 'local'`); err != nil {
		t.Fatal(err)
	}

	incoming := []models.Checkpoint{makeSyncCheckpoint("remote", "asset-1", 0, 10, 200)}
	if err := SaveCheckpoints(tx, incoming, false); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "remote"); got != 3 {
		t.Fatalf("zero-version insert not assigned max+1, got %d", got)
	}
}

func TestAssignMissingCheckpointVersionsCarriesLocalNumbersFirst(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")

	checkpoints := []models.Checkpoint{
		makeSyncCheckpoint("new-early", "asset-1", 0, 1, 50),
		makeSyncCheckpoint("carried-a", "asset-1", 0, 1, 100),
		makeSyncCheckpoint("carried-b", "asset-1", 0, 1, 200),
		makeSyncCheckpoint("numbered", "asset-1", 7, 1, 300),
		makeSyncCheckpoint("new-late", "asset-1", 0, 1, 400),
	}
	carried := map[string]int64{"carried-a": 2, "carried-b": 5}
	if err := AssignMissingCheckpointVersions(tx, checkpoints, carried); err != nil {
		t.Fatal(err)
	}

	want := map[string]int64{"new-early": 8, "carried-a": 2, "carried-b": 5, "numbered": 7, "new-late": 9}
	for _, checkpoint := range checkpoints {
		if checkpoint.VersionNumber != want[checkpoint.Id] {
			t.Fatalf("%s: expected version %d, got %d", checkpoint.Id, want[checkpoint.Id], checkpoint.VersionNumber)
		}
	}
}

func TestAssignMissingCheckpointVersionsContinuesAfterTableMaximum(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertDependencyAsset(t, tx, "asset-2")
	insertTestCheckpoint(t, tx, "existing", "asset-1", "group", 1)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 4 WHERE id = 'existing'`); err != nil {
		t.Fatal(err)
	}

	checkpoints := []models.Checkpoint{
		makeSyncCheckpoint("b", "asset-1", 0, 1, 100),
		makeSyncCheckpoint("a", "asset-1", 0, 1, 100),
		makeSyncCheckpoint("other", "asset-2", 0, 1, 100),
	}
	if err := AssignMissingCheckpointVersions(tx, checkpoints, nil); err != nil {
		t.Fatal(err)
	}

	want := map[string]int64{"a": 5, "b": 6, "other": 1}
	for _, checkpoint := range checkpoints {
		if checkpoint.VersionNumber != want[checkpoint.Id] {
			t.Fatalf("%s: expected version %d, got %d", checkpoint.Id, want[checkpoint.Id], checkpoint.VersionNumber)
		}
	}
}

func TestSaveCheckpointsReplicaNumbersUnnumberedAfterBatchNumbers(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")

	// The unnumbered row is older, but must not take the number the newer row carries.
	incoming := []models.Checkpoint{
		makeSyncCheckpoint("numbered", "asset-1", 1, 10, 200),
		makeSyncCheckpoint("unnumbered", "asset-1", 0, 10, 100),
	}
	if err := SaveCheckpoints(tx, incoming, false); err != nil {
		t.Fatal(err)
	}
	if got := syncCheckpointVersion(t, tx, "numbered"); got != 1 {
		t.Fatalf("numbered row lost its number, got %d", got)
	}
	if got := syncCheckpointVersion(t, tx, "unnumbered"); got != 2 {
		t.Fatalf("unnumbered row collided, got %d", got)
	}
}

func TestGetLatestCheckpointsByTimeIncludesVersionNumber(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	insertDependencyAsset(t, tx, "asset-1")
	insertTestCheckpoint(t, tx, "older", "asset-1", "group", 100)
	insertTestCheckpoint(t, tx, "latest", "asset-1", "group", 200)
	if _, err := tx.Exec(`UPDATE asset_checkpoint SET version_number = 2 WHERE id = 'latest'`); err != nil {
		t.Fatal(err)
	}

	checkpoints, err := GetLatestCheckpointsByTime(tx, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(checkpoints) != 1 || checkpoints[0].Id != "latest" {
		t.Fatalf("unexpected latest checkpoints: %+v", checkpoints)
	}
	if checkpoints[0].VersionNumber != 2 {
		t.Fatalf("expected version 2, got %d", checkpoints[0].VersionNumber)
	}
}
