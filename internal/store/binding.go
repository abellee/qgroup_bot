package store

import (
	"encoding/json"
	"fmt"
)

type MembershipEvent struct {
	EventID      string          `json:"event_id"`
	GroupOpenID  string          `json:"group_openid"`
	MemberOpenID string          `json:"member_openid"`
	Present      bool            `json:"present"`
	Timestamp    int64           `json:"timestamp"`
	Callback     json.RawMessage `json:"callback"`
}

func (s *Store) RecordMembership(ev MembershipEvent) error {
	if ev.EventID == "" || ev.GroupOpenID == "" || ev.MemberOpenID == "" || ev.Timestamp <= 0 {
		return fmt.Errorf("invalid membership event")
	}
	raw := ev.Callback
	if len(raw) == 0 {
		raw = json.RawMessage(`null`)
	}
	if !json.Valid(raw) {
		return fmt.Errorf("invalid callback JSON")
	}
	_, err := s.db.Exec(`INSERT INTO membership_events (event_id, group_openid, member_openid, present, event_at, callback_json)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (event_id) DO NOTHING`, ev.EventID, ev.GroupOpenID, ev.MemberOpenID, boolInt(ev.Present), ev.Timestamp, string(raw))
	return err
}

func (s *Store) ListMembershipEvents(page, pageSize int) ([]MembershipEvent, int, error) {
	if page < 1 || pageSize < 1 || pageSize > 100 {
		return nil, 0, fmt.Errorf("invalid pagination")
	}
	var total int
	if err := s.db.QueryRow(`SELECT count(*) FROM membership_events`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(`SELECT event_id, group_openid, member_openid, present, event_at, callback_json FROM membership_events
		ORDER BY event_at DESC, event_id LIMIT ? OFFSET ?`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []MembershipEvent{}
	for rows.Next() {
		var ev MembershipEvent
		var raw string
		if err := rows.Scan(&ev.EventID, &ev.GroupOpenID, &ev.MemberOpenID, &ev.Present, &ev.Timestamp, &raw); err != nil {
			return nil, 0, err
		}
		ev.Callback = json.RawMessage(raw)
		out = append(out, ev)
	}
	return out, total, rows.Err()
}
