package projectactivity

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

const PageSize = 50
const MaxPageSize = 200

var ErrCursor = errors.New("invalid or outdated activity cursor")

type Query struct {
	Mode   string
	Actor  string
	Search string
	Cursor string
	Limit  int
}

type Scope struct {
	Subject        string
	ProjectID      string
	Admin          bool
	Assets         string
	Collections    string
	Subscriptions  string
	ViewCheckpoint bool
}

type Group struct {
	ActorID   string `db:"actor_id" json:"actor_id"`
	ActorName string `db:"actor_name" json:"actor_name"`
	Count     int    `db:"count" json:"count"`
	LatestAt  string `db:"latest_at" json:"latest_at"`
}

type Page struct {
	ProjectID   string  `json:"project_id"`
	Items       []Event `json:"items"`
	Groups      []Group `json:"groups"`
	NextCursor  string  `json:"next_cursor"`
	StartedAt   string  `json:"started_at"`
	Cached      bool    `json:"cached"`
	RefreshedAt string  `json:"refreshed_at"`
}

type cursor struct {
	Scope string
	Head  int64
	Time  string
	Key   string
}

func Read(tx *sqlx.Tx, scope Scope, query Query) (Page, error) {
	page := Page{ProjectID: scope.ProjectID, Items: []Event{}, Groups: []Group{}}
	if query.Limit <= 0 {
		query.Limit = PageSize
	}
	if query.Limit > MaxPageSize {
		query.Limit = MaxPageSize
	}
	var generation string
	err := tx.Get(&generation, "SELECT value FROM config WHERE name='changelog_generation'")
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return page, err
	}
	assignments := []string{}
	if !scope.Admin {
		if err := tx.Select(&assignments, "SELECT 'asset:' || id FROM asset WHERE assignee_id=? AND trashed=0 UNION SELECT 'collection:' || collection_id FROM collection_assignee WHERE assignee_id=? ORDER BY 1", scope.Subject, scope.Subject); err != nil {
			return page, err
		}
	}
	encoded, err := json.Marshal([]any{scope, generation, assignments, query.Mode, query.Actor, query.Search})
	if err != nil {
		return page, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(encoded))
	next := cursor{Scope: hash}
	if query.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(query.Cursor)
		if err != nil || json.Unmarshal(raw, &next) != nil || next.Scope != hash || next.Head < 0 {
			return page, ErrCursor
		}
	} else if err := tx.Get(&next.Head, "SELECT COALESCE(MAX(seq),0) FROM project_activity"); err != nil {
		return page, err
	}

	// The visibility sets are computed by the host before applying the paging limit.
	where := "seq <= ?"
	args := []any{next.Head}
	if !scope.Admin {
		where += ` AND ((target_type='asset' AND target_id IN (SELECT value FROM json_each(?))
            AND (checkpoint_id='' OR ?) AND EXISTS(SELECT 1 FROM asset a WHERE a.id=target_id AND a.trashed=0
                AND (a.assignee_id=? OR a.id IN (SELECT value FROM json_each(?)))))
            OR (target_type='collection' AND target_id IN (SELECT value FROM json_each(?))
                AND EXISTS(SELECT 1 FROM collection c JOIN collection_assignee ca ON ca.collection_id=c.id
                    WHERE c.id=target_id AND c.trashed=0 AND ca.assignee_id=?)))`
		args = append(args, scope.Assets, scope.ViewCheckpoint, scope.Subject, scope.Subscriptions, scope.Collections, scope.Subject)
	}
	if query.Actor != "" {
		where += " AND actor_id=?"
		args = append(args, query.Actor)
	}
	if query.Search != "" {
		search := "%" + strings.ToLower(query.Search) + "%"
		where += " AND (LOWER(summary) LIKE ? OR LOWER(actor_name) LIKE ?)"
		args = append(args, search, search)
	}
	if query.Mode == "actors" {
		sql := "WITH visible AS (SELECT * FROM project_activity WHERE " + where + "), ranked AS (SELECT actor_id,actor_name,created_at,COUNT(*) OVER(PARTITION BY actor_id) AS count,ROW_NUMBER() OVER(PARTITION BY actor_id ORDER BY created_at DESC,seq DESC) AS row FROM visible) SELECT actor_id,actor_name,count,created_at AS latest_at FROM ranked WHERE row=1"
		if next.Key != "" {
			sql += " AND (created_at < ? OR (created_at=? AND actor_id>?))"
			args = append(args, next.Time, next.Time, next.Key)
		}
		sql += " ORDER BY latest_at DESC,actor_id LIMIT ?"
		if err := tx.Select(&page.Groups, sql, append(args, query.Limit+1)...); err != nil {
			return page, err
		}
		if len(page.Groups) > query.Limit {
			page.Groups = page.Groups[:query.Limit]
			last := page.Groups[len(page.Groups)-1]
			next.Time, next.Key = last.LatestAt, last.ActorID
			page.NextCursor = encodeCursor(next)
		}
	} else {
		if next.Key != "" {
			where += " AND (created_at < ? OR (created_at=? AND seq < CAST(? AS INTEGER)))"
			args = append(args, next.Time, next.Time, next.Key)
		}
		type row struct {
			Event
			Seq int64 `db:"seq"`
		}
		var rows []row
		if err := tx.Select(&rows, "SELECT * FROM project_activity WHERE "+where+" ORDER BY created_at DESC,seq DESC LIMIT ?", append(args, query.Limit+1)...); err != nil {
			return page, err
		}
		if len(rows) > query.Limit {
			rows = rows[:query.Limit]
			last := rows[len(rows)-1]
			next.Time, next.Key = last.CreatedAt, fmt.Sprint(last.Seq)
			page.NextCursor = encodeCursor(next)
		}
		for _, row := range rows {
			page.Items = append(page.Items, row.Event)
		}
	}
	if err := tx.Get(&page.StartedAt, "SELECT value FROM config WHERE name=?", StartedKey); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return page, err
	}
	return page, nil
}

func encodeCursor(value cursor) string {
	raw, _ := json.Marshal(value)
	return base64.RawURLEncoding.EncodeToString(raw)
}
