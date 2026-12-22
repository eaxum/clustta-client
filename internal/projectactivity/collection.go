package projectactivity

import (
	"fmt"
	"github.com/jmoiron/sqlx"
)

type CollectionAssignments map[string]map[string]string

func CaptureCollections(tx *sqlx.Tx, ids []string) (CollectionAssignments, error) {
	snapshot := CollectionAssignments{}
	for _, id := range ids {
		if _, ok := snapshot[id]; ok || id == "" {
			continue
		}
		rows, err := tx.Queryx(`SELECT ca.assignee_id,COALESCE(NULLIF(TRIM(COALESCE(u.first_name,'') || ' ' || COALESCE(u.last_name,'')),''),u.username,ca.assignee_id) FROM collection_assignee ca LEFT JOIN "user" u ON u.id=ca.assignee_id WHERE ca.collection_id=?`, id)
		if err != nil {
			return nil, err
		}
		members := map[string]string{}
		for rows.Next() {
			var userID, name string
			if err := rows.Scan(&userID, &name); err != nil {
				rows.Close()
				return nil, err
			}
			members[userID] = name
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		snapshot[id] = members
	}
	return snapshot, nil
}

func (snapshot CollectionAssignments) Record(tx *sqlx.Tx, actorID, actorName string) error {
	if len(snapshot) == 0 {
		return nil
	}
	ids := make([]string, 0, len(snapshot))
	for id := range snapshot {
		ids = append(ids, id)
	}
	after, err := CaptureCollections(tx, ids)
	if err != nil {
		return err
	}
	for id, before := range snapshot {
		var name string
		if err := tx.Get(&name, `SELECT COALESCE((SELECT name FROM collection WHERE id=?),?)`, id, id); err != nil {
			return err
		}
		for member, label := range after[id] {
			if _, ok := before[member]; ok {
				continue
			}
			if err := Append(tx, Event{ActorID: actorID, ActorName: actorName, Kind: "collection.assigned", TargetType: "collection", TargetID: id, AssigneeID: member, Summary: fmt.Sprintf("assigned %s to %s", name, label)}); err != nil {
				return err
			}
		}
		for member, label := range before {
			if _, ok := after[id][member]; ok {
				continue
			}
			if err := Append(tx, Event{ActorID: actorID, ActorName: actorName, Kind: "collection.unassigned", TargetType: "collection", TargetID: id, PreviousAssigneeID: member, Summary: fmt.Sprintf("removed %s as assignee of %s", label, name)}); err != nil {
				return err
			}
		}
	}
	return nil
}
