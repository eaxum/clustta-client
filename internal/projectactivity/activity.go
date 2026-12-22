package projectactivity

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const Schema = `
CREATE TABLE IF NOT EXISTS project_activity (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    id TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    actor_name TEXT NOT NULL,
    kind TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id TEXT NOT NULL,
    checkpoint_id TEXT NOT NULL DEFAULT '',
    group_id TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL,
    backfilled BOOLEAN NOT NULL DEFAULT 0,
    previous_assignee_id TEXT NOT NULL DEFAULT '',
    assignee_id TEXT NOT NULL DEFAULT '',
    publisher_id TEXT NOT NULL DEFAULT '',
    checkpoint_version INTEGER NOT NULL DEFAULT 0,
    previous_status_id TEXT NOT NULL DEFAULT '',
    status_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS project_activity_time ON project_activity(created_at DESC, seq DESC);
CREATE INDEX IF NOT EXISTS project_activity_actor ON project_activity(actor_id, created_at DESC, seq DESC);
CREATE INDEX IF NOT EXISTS project_activity_target ON project_activity(target_type, target_id, created_at DESC, seq DESC);
`

const StartedKey = "project_activity_started_at"

type Event struct {
	ID                 string `db:"id" json:"id"`
	CreatedAt          string `db:"created_at" json:"created_at"`
	ActorID            string `db:"actor_id" json:"actor_id"`
	ActorName          string `db:"actor_name" json:"actor_name"`
	Kind               string `db:"kind" json:"kind"`
	TargetType         string `db:"target_type" json:"target_type"`
	TargetID           string `db:"target_id" json:"target_id"`
	CheckpointID       string `db:"checkpoint_id" json:"checkpoint_id"`
	GroupID            string `db:"group_id" json:"group_id"`
	Summary            string `db:"summary" json:"summary"`
	Backfilled         bool   `db:"backfilled" json:"backfilled"`
	PreviousAssigneeID string `db:"previous_assignee_id" json:"previous_assignee_id"`
	AssigneeID         string `db:"assignee_id" json:"assignee_id"`
	PublisherID        string `db:"publisher_id" json:"publisher_id"`
	CheckpointVersion  int64  `db:"checkpoint_version" json:"checkpoint_version"`
	PreviousStatusID   string `db:"previous_status_id" json:"previous_status_id"`
	StatusID           string `db:"status_id" json:"status_id"`
}

// Prepare adds the 2.4 history table and backfills retained checkpoints once.
func Prepare(tx *sqlx.Tx, authoritative bool) error {
	if _, err := tx.Exec(Schema); err != nil {
		return err
	}
	if err := ensureColumns(tx); err != nil {
		return err
	}
	if !authoritative {
		return nil
	}
	var started string
	err := tx.Get(&started, "SELECT value FROM config WHERE name=?", StartedKey)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// Backfill requires the retained checkpoint relations.
	var hasCheckpoints bool
	if err := tx.Get(&hasCheckpoints, "SELECT (SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('asset_checkpoint','asset','user'))=3 AND (SELECT COUNT(*) FROM pragma_table_info('asset_checkpoint') WHERE name IN ('id','created_at','author_id','asset_id','group_id','version_number'))=6"); err != nil {
		return err
	}
	if !hasCheckpoints {
		return nil
	}
	if _, err := tx.Exec(checkpointInsert+" WHERE 1 ON CONFLICT(id) DO NOTHING", true, ""); err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = tx.Exec("INSERT INTO config(name,value,mtime) VALUES(?,?,?)", StartedKey, now.Format(time.RFC3339Nano), now.Unix())
	return err
}

func ensureColumns(tx *sqlx.Tx) error {
	rows, err := tx.Queryx("PRAGMA table_info(project_activity)")
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	additions := []struct {
		name string
		ddl  string
	}{
		{"publisher_id", "ALTER TABLE project_activity ADD COLUMN publisher_id TEXT NOT NULL DEFAULT ''"},
		{"checkpoint_version", "ALTER TABLE project_activity ADD COLUMN checkpoint_version INTEGER NOT NULL DEFAULT 0"},
		{"previous_status_id", "ALTER TABLE project_activity ADD COLUMN previous_status_id TEXT NOT NULL DEFAULT ''"},
		{"status_id", "ALTER TABLE project_activity ADD COLUMN status_id TEXT NOT NULL DEFAULT ''"},
	}
	for _, col := range additions {
		if existing[col.name] {
			continue
		}
		if _, err := tx.Exec(col.ddl); err != nil {
			return err
		}
	}
	return nil
}

const checkpointInsert = `
INSERT INTO project_activity(id,created_at,actor_id,actor_name,kind,target_type,target_id,checkpoint_id,group_id,summary,backfilled,publisher_id,checkpoint_version)
SELECT 'checkpoint:' || cp.id,
    COALESCE(CASE
        WHEN typeof(cp.created_at) IN ('integer','real') OR (CAST(cp.created_at AS TEXT) <> '' AND CAST(cp.created_at AS TEXT) NOT GLOB '*[^0-9]*')
        THEN strftime('%Y-%m-%dT%H:%M:%fZ', CAST(cp.created_at AS INTEGER), 'unixepoch')
        ELSE strftime('%Y-%m-%dT%H:%M:%fZ', cp.created_at)
    END, CAST(cp.created_at AS TEXT)),
    cp.author_id, COALESCE(NULLIF(TRIM(COALESCE(u.first_name,'') || ' ' || COALESCE(u.last_name,'')),''),u.username,cp.author_id),
    'checkpoint.created','asset',cp.asset_id,cp.id,COALESCE(cp.group_id,''),
    'created checkpoint v' || cp.version_number || ' for ' || COALESCE(a.name,cp.asset_id), ?, ?, cp.version_number
FROM asset_checkpoint cp LEFT JOIN asset a ON a.id=cp.asset_id LEFT JOIN "user" u ON u.id=cp.author_id
`

func RecordCheckpoint(tx *sqlx.Tx, checkpointID string) error {
	return recordCheckpoint(tx, checkpointID, "")
}

func recordCheckpoint(tx *sqlx.Tx, checkpointID, publisherID string) error {
	_, err := tx.Exec(checkpointInsert+" WHERE cp.id=? ON CONFLICT(id) DO NOTHING", false, publisherID, checkpointID)
	return err
}

func Append(tx *sqlx.Tx, event Event) error {
	if event.CheckpointID != "" && event.Kind == "checkpoint.created" {
		return recordCheckpoint(tx, event.CheckpointID, event.ActorID)
	}
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.CreatedAt == "" {
		event.CreatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	if event.ActorName == "" {
		err := tx.Get(&event.ActorName, `SELECT COALESCE(NULLIF(TRIM(COALESCE(first_name,'') || ' ' || COALESCE(last_name,'')),''),username,id) FROM "user" WHERE id=?`, event.ActorID)
		if errors.Is(err, sql.ErrNoRows) {
			event.ActorName = event.ActorID
		} else if err != nil {
			return err
		}
	}
	return Insert(tx, event)
}

// Insert stores an already-authorized event without resolving its source rows.
func Insert(tx *sqlx.Tx, event Event) error {
	_, err := tx.NamedExec(`INSERT INTO project_activity(id,created_at,actor_id,actor_name,kind,target_type,target_id,checkpoint_id,group_id,summary,backfilled,previous_assignee_id,assignee_id,publisher_id,checkpoint_version,previous_status_id,status_id)
        VALUES(:id,:created_at,:actor_id,:actor_name,:kind,:target_type,:target_id,:checkpoint_id,:group_id,:summary,:backfilled,:previous_assignee_id,:assignee_id,:publisher_id,:checkpoint_version,:previous_status_id,:status_id)
        ON CONFLICT(id) DO NOTHING`, event)
	return err
}

func IsLocal(tx *sqlx.Tx) (bool, error) {
	var remote string
	err := tx.Get(&remote, "SELECT COALESCE(value,'') FROM config WHERE name='remote'")
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return remote == "", err
}
func PrepareLocal(tx *sqlx.Tx) error {
	local, err := IsLocal(tx)
	if err != nil {
		return err
	}
	return Prepare(tx, local)
}
