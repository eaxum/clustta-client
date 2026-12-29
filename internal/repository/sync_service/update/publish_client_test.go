package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"clustta/internal/compatibility"
	"clustta/internal/projecthttp"
	"clustta/internal/repository"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/repository/sync_service"
	"clustta/internal/settings"
	"github.com/jmoiron/sqlx"
	"google.golang.org/protobuf/proto"
)

func TestReconcilePublishReceiptPreservesLaterEdit(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()

	db.MustExec(`INSERT INTO status (id, mtime, name, short_name, color, synced) VALUES ('s-1', 10, 'Review', 'REV', '#111111', 0)`)
	req := &pb.ReplicaPublishRequest{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		OperationId:       "op-1",
		ExpectedSyncToken: "tok-0",
		Rows: &pb.ProjectData{
			Statuses: []*pb.Status{{Id: "s-1", Mtime: 10, Name: "Review", ShortName: "REV", Color: "#111111"}},
		},
	}

	tx := db.MustBegin()
	if err := RecordPendingPublish(tx, "u-1", req); err != nil {
		t.Fatal(err)
	}
	tx.Commit()

	// Simulate a subsequent local edit to the same row in the same second.
	db.MustExec(`UPDATE status SET name = 'Approved', synced = 0 WHERE id = 's-1'`)

	receipt := &pb.ReplicaPublishReceipt{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		OperationId:       "op-1",
		PreviousSyncToken: "tok-0",
		SyncToken:         "tok-1",
		AcceptedRows: &pb.ProjectData{
			Statuses: []*pb.Status{{Id: "s-1", Mtime: 10, Name: "Review", ShortName: "REV", Color: "#111111"}},
		},
	}

	tx = db.MustBegin()
	needsSnap, err := ReconcilePublishReceipt(ctx, tx, "u-1", req, receipt)
	if err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}
	tx.Commit()
	if needsSnap {
		t.Fatal("expected needsSnapshot=false when predecessor token matches")
	}

	var name string
	var synced bool
	db.QueryRow("SELECT name, synced FROM status WHERE id = 's-1'").Scan(&name, &synced)
	if name != "Approved" || synced {
		t.Fatalf("expected later same-second edit preserved & dirty, got name=%q synced=%v", name, synced)
	}

	var token string
	db.Get(&token, "SELECT value FROM config WHERE name = 'sync_token'")
	if token != "tok-1" {
		t.Fatalf("expected sync_token advanced to tok-1, got %q", token)
	}

	var pending int
	db.Get(&pending, "SELECT COUNT(*) FROM replica_pending_publish")
	if pending != 0 {
		t.Fatalf("expected pending publish cleared, got %d", pending)
	}
}

func TestPublishRemoteMetadataPurgesInvalidPendingAndFallsBackOnEmptyToken(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"APPDATA", "HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(key, root)
	}
	settings.ResetUserSettings()
	t.Cleanup(settings.ResetUserSettings)
	if err := settings.SetUseUpdateSync(true); err != nil {
		t.Fatal(err)
	}

	var publishCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/publish") {
			publishCalls.Add(1)
		}
		http.Error(w, "unsupported", http.StatusMethodNotAllowed)
	}))
	defer server.Close()

	remoteURL := server.URL + "/studio/s-1/Arena"
	projecthttp.RegisterAPI(server.URL, compatibility.APIInfo{
		DefaultVersion:    compatibility.CurrentAPIVersion,
		SupportedVersions: []string{compatibility.CurrentAPIVersion},
		CapabilitiesByVersion: map[string][]string{
			compatibility.CurrentAPIVersion: {compatibility.ReplicaSyncCapability},
		},
	})

	dbPath := filepath.Join(root, "Arena.clst")
	db, err := sqlx.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(repository.ProjectSchema); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('project_id', 'proj-1', 1, 1)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('sync_token', '', 1, 1)`)

	invalidReq := &pb.ReplicaPublishRequest{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		OperationId:       "op-empty-token",
		ExpectedSyncToken: "",
	}
	blob, err := proto.Marshal(invalidReq)
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO replica_pending_publish (account_id, operation_id, project_id, expected_sync_token, intent_blob, created_at)
		VALUES ('u-1', 'op-empty-token', 'proj-1', '', ?, 1)`, blob)

	handled, err := publishRemoteMetadata(context.Background(), db, dbPath, remoteURL, "u-1", sync_service.ProjectData{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if handled {
		t.Fatal("expected handled=false fallback when sync_token remains empty")
	}
	if publishCalls.Load() != 0 {
		t.Fatalf("expected 0 calls to /publish, got %d", publishCalls.Load())
	}

	var pending int
	if err := db.Get(&pending, "SELECT COUNT(*) FROM replica_pending_publish"); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("expected invalid pending publish purged and none added, got %d", pending)
	}
}
