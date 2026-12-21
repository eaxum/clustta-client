package update

import (
	"context"
	"testing"

	pb "clustta/internal/repository/repositorypb"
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
