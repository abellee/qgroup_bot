package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrMemberBound    = errors.New("QQ user already bound")
	ErrAccountBound   = errors.New("account already bound")
	ErrBindingExpired = errors.New("binding request expired")
)

type MembershipEvent struct {
	EventID      string `json:"event_id"`
	GroupOpenID  string `json:"group_openid"`
	MemberOpenID string `json:"member_openid"`
	Present      bool   `json:"present"`
	Timestamp    int64  `json:"timestamp"`
}

func (s *Store) RecordMembership(ev MembershipEvent) error {
	if ev.EventID == "" || ev.GroupOpenID == "" || ev.MemberOpenID == "" || ev.Timestamp <= 0 {
		return fmt.Errorf("invalid membership event")
	}
	_, err := s.db.Exec(`INSERT INTO membership_events (event_id, group_openid, member_openid, present, event_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (event_id) DO NOTHING`, ev.EventID, ev.GroupOpenID, ev.MemberOpenID, boolInt(ev.Present), ev.Timestamp)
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
	rows, err := s.db.Query(`SELECT event_id, group_openid, member_openid, present, event_at FROM membership_events
		ORDER BY event_at DESC, event_id LIMIT ? OFFSET ?`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []MembershipEvent{}
	for rows.Next() {
		var ev MembershipEvent
		if err := rows.Scan(&ev.EventID, &ev.GroupOpenID, &ev.MemberOpenID, &ev.Present, &ev.Timestamp); err != nil {
			return nil, 0, err
		}
		out = append(out, ev)
	}
	return out, total, rows.Err()
}

func (s *Store) IsMemberBound(userOpenID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM qq_bindings WHERE user_openid = ?`, userOpenID).Scan(&n)
	return n > 0, err
}

func (s *Store) BeginBinding(userOpenID string, until time.Time) error {
	if userOpenID == "" {
		return fmt.Errorf("missing user identity")
	}
	_, err := s.db.Exec(`INSERT INTO binding_requests (user_openid, expires_at) VALUES (?, ?)
		ON CONFLICT (user_openid) DO UPDATE SET expires_at = excluded.expires_at`, userOpenID, until.Unix())
	return err
}

func (s *Store) AwaitingBinding(userOpenID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM binding_requests WHERE user_openid = ? AND expires_at > ?`, userOpenID, time.Now().Unix()).Scan(&n)
	return n > 0, err
}

// Bind claims both identities atomically; neither QQ nor a backend user can be rebound.
func (s *Store) Bind(userOpenID string, userID int64, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if userOpenID == "" || userID <= 0 || email == "" {
		return fmt.Errorf("invalid binding")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existing int64
	err = tx.QueryRow(`SELECT user_id FROM qq_bindings WHERE user_openid = ?`, userOpenID).Scan(&existing)
	if err == nil {
		return ErrMemberBound
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	res, err := tx.Exec(`INSERT INTO qq_bindings (user_openid, user_id, email, bound_at)
		SELECT ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM binding_requests
		WHERE user_openid = ? AND expires_at > ?) ON CONFLICT DO NOTHING`,
		userOpenID, userID, email, time.Now().UTC().Format(time.RFC3339), userOpenID, time.Now().Unix())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var count int
		if err := tx.QueryRow(`SELECT count(*) FROM qq_bindings WHERE user_id = ? OR email = ?`, userID, email).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return ErrAccountBound
		}
		return ErrBindingExpired
	}
	if _, err := tx.Exec(`DELETE FROM binding_requests WHERE user_openid = ?`, userOpenID); err != nil {
		return err
	}
	return tx.Commit()
}
