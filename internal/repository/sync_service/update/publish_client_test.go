package update

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"clustta/internal/auth_service"
	"clustta/internal/compatibility"
	"clustta/internal/projecthttp"
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/repository/sync_service"
	"clustta/internal/settings"
	"github.com/jmoiron/sqlx"
	"github.com/zalando/go-keyring"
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
	keyring.MockInit()
	auth_service.ResetAccountCache()
	t.Cleanup(func() {
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	settings.ResetUserSettings()
	t.Cleanup(settings.ResetUserSettings)
	account := auth_service.NewOfflineAccountToken()
	account.User.Id = "u-1"
	if err := auth_service.AddAccountToken(account); err != nil {
		t.Fatal(err)
	}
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

func setupPublishTestEnv(t *testing.T, initialToken string, handler http.HandlerFunc) (*sqlx.DB, string, string) {
	t.Helper()
	root := t.TempDir()
	for _, key := range []string{"APPDATA", "HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(key, root)
	}
	keyring.MockInit()
	auth_service.ResetAccountCache()
	t.Cleanup(func() {
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	settings.ResetUserSettings()
	t.Cleanup(settings.ResetUserSettings)
	account := auth_service.NewOfflineAccountToken()
	account.User.Id = "u-1"
	if err := auth_service.AddAccountToken(account); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetUseUpdateSync(true); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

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
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(repository.ProjectSchema); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('project_id', 'proj-1', 1, 1)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('sync_token', ?, 1, 1)`, initialToken)
	db.MustExec(`INSERT INTO status (id, mtime, name, short_name, color, synced) VALUES ('s-1', 10, 'Review', 'REV', '#111111', 0)`)
	return db, dbPath, remoteURL
}

func decodePublishRequest(t *testing.T, r *http.Request) *pb.ReplicaPublishRequest {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if r.Header.Get("Content-Encoding") == "zstd" {
		raw, err = decompressZstd(raw, MaxMetadataBytes)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := &pb.ReplicaPublishRequest{}
	if err := proto.Unmarshal(raw, req); err != nil {
		t.Fatal(err)
	}
	return req
}

func writeProtoResponse(t *testing.T, w http.ResponseWriter, msg proto.Message) {
	t.Helper()
	wire, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(wire)
}

func unsyncedStatusProjectData() sync_service.ProjectData {
	return sync_service.ProjectData{
		Statuses: []models.Status{
			{Id: "s-1", MTime: 10, Name: "Review", ShortName: "REV", Color: "#111111"},
		},
	}
}

func TestPublishRemoteMetadataClearsStalePendingOnRevisionConflictAndRetries(t *testing.T) {
	var publishCalls atomic.Int32
	db, dbPath, remoteURL := setupPublishTestEnv(t, "tok-1", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/sync/changes"):
			writeProtoResponse(t, w, &pb.ReplicaChangesResponse{
				ContractVersion:   ContractVersion,
				ProjectId:         "proj-1",
				VisibilitySubject: "u-1",
				Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_UP_TO_DATE,
				SyncToken:         "tok-1",
			})
		case strings.HasSuffix(r.URL.Path, "/sync/publish"):
			publishCalls.Add(1)
			req := decodePublishRequest(t, r)
			if req.ExpectedSyncToken == "tok-0" {
				http.Error(w, "revision_conflict", http.StatusConflict)
				return
			}
			if req.ExpectedSyncToken != "tok-1" {
				t.Errorf("expected retry with tok-1, got %q", req.ExpectedSyncToken)
			}
			writeProtoResponse(t, w, &pb.ReplicaPublishReceipt{
				ContractVersion:   ContractVersion,
				ProjectId:         "proj-1",
				OperationId:       req.OperationId,
				PreviousSyncToken: "tok-1",
				SyncToken:         "tok-2",
				AcceptedRows:      req.Rows,
			})
		default:
			http.NotFound(w, r)
		}
	})

	staleReq := &pb.ReplicaPublishRequest{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		OperationId:       "op-stale",
		ExpectedSyncToken: "tok-0",
	}
	blob, err := proto.Marshal(staleReq)
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO replica_pending_publish (account_id, operation_id, project_id, expected_sync_token, intent_blob, created_at)
		VALUES ('u-1', 'op-stale', 'proj-1', 'tok-0', ?, 1)`, blob)

	handled, err := publishRemoteMetadata(context.Background(), db, dbPath, remoteURL, "u-1", unsyncedStatusProjectData())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatal("expected handled=true")
	}
	if publishCalls.Load() != 2 {
		t.Fatalf("expected 2 publish calls (stale + retry), got %d", publishCalls.Load())
	}

	var pending int
	if err := db.Get(&pending, "SELECT COUNT(*) FROM replica_pending_publish"); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("expected replica_pending_publish cleared, got %d", pending)
	}

	var token string
	if err := db.Get(&token, "SELECT value FROM config WHERE name = 'sync_token'"); err != nil {
		t.Fatal(err)
	}
	if token != "tok-2" {
		t.Fatalf("expected sync_token=tok-2, got %q", token)
	}

	var synced bool
	if err := db.Get(&synced, "SELECT synced FROM status WHERE id = 's-1'"); err != nil {
		t.Fatal(err)
	}
	if !synced {
		t.Fatal("expected status s-1 marked synced")
	}
}

func TestPublishRemoteMetadataRetriesOnceOnFreshRevisionConflict(t *testing.T) {
	var publishCalls atomic.Int32
	db, dbPath, remoteURL := setupPublishTestEnv(t, "tok-0", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/sync/changes"):
			writeProtoResponse(t, w, &pb.ReplicaChangesResponse{
				ContractVersion:   ContractVersion,
				ProjectId:         "proj-1",
				VisibilitySubject: "u-1",
				Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_UP_TO_DATE,
				SyncToken:         "tok-1",
			})
		case strings.HasSuffix(r.URL.Path, "/sync/publish"):
			publishCalls.Add(1)
			req := decodePublishRequest(t, r)
			if req.ExpectedSyncToken == "tok-0" {
				http.Error(w, "revision_conflict", http.StatusConflict)
				return
			}
			if req.ExpectedSyncToken != "tok-1" {
				t.Errorf("expected retry with tok-1, got %q", req.ExpectedSyncToken)
			}
			writeProtoResponse(t, w, &pb.ReplicaPublishReceipt{
				ContractVersion:   ContractVersion,
				ProjectId:         "proj-1",
				OperationId:       req.OperationId,
				PreviousSyncToken: "tok-1",
				SyncToken:         "tok-2",
				AcceptedRows:      req.Rows,
			})
		default:
			http.NotFound(w, r)
		}
	})

	handled, err := publishRemoteMetadata(context.Background(), db, dbPath, remoteURL, "u-1", unsyncedStatusProjectData())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatal("expected handled=true")
	}
	if publishCalls.Load() != 2 {
		t.Fatalf("expected 2 publish calls, got %d", publishCalls.Load())
	}

	var pending int
	if err := db.Get(&pending, "SELECT COUNT(*) FROM replica_pending_publish"); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("expected replica_pending_publish cleared, got %d", pending)
	}

	var token string
	if err := db.Get(&token, "SELECT value FROM config WHERE name = 'sync_token'"); err != nil {
		t.Fatal(err)
	}
	if token != "tok-2" {
		t.Fatalf("expected sync_token=tok-2, got %q", token)
	}
}

func TestPublishRemoteMetadataDeletesPendingWhenRetryStillConflicts(t *testing.T) {
	var publishCalls atomic.Int32
	db, dbPath, remoteURL := setupPublishTestEnv(t, "tok-0", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/sync/changes"):
			writeProtoResponse(t, w, &pb.ReplicaChangesResponse{
				ContractVersion:   ContractVersion,
				ProjectId:         "proj-1",
				VisibilitySubject: "u-1",
				Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_UP_TO_DATE,
				SyncToken:         "tok-1",
			})
		case strings.HasSuffix(r.URL.Path, "/sync/publish"):
			publishCalls.Add(1)
			http.Error(w, "revision_conflict", http.StatusConflict)
		default:
			http.NotFound(w, r)
		}
	})

	handled, err := publishRemoteMetadata(context.Background(), db, dbPath, remoteURL, "u-1", unsyncedStatusProjectData())
	if !handled {
		t.Fatal("expected handled=true")
	}
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected ErrRevisionConflict, got %v", err)
	}
	if publishCalls.Load() != 2 {
		t.Fatalf("expected exactly 2 publish attempts, got %d", publishCalls.Load())
	}

	var pending int
	if err := db.Get(&pending, "SELECT COUNT(*) FROM replica_pending_publish"); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("expected replica_pending_publish cleared after final conflict, got %d", pending)
	}
}
