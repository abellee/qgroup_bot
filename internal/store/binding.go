package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrMemberBound    = errors.New("QQ user already bound")
	ErrInvalidCode    = errors.New("invalid or used binding code")
	ErrBindingExpired = errors.New("binding request expired")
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

func (s *Store) IsMemberBound(userOpenID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT (SELECT count(*) FROM qq_bindings WHERE user_openid = ?) +
		(SELECT count(*) FROM binding_codes WHERE user_openid = ?)`, userOpenID, userOpenID).Scan(&n)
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

type BindingCode struct {
	ID         int64  `json:"id"`
	Hint       string `json:"hint"`
	CreatedAt  int64  `json:"created_at"`
	ExpiresAt  int64  `json:"expires_at"`
	UserOpenID string `json:"user_openid"`
	BoundAt    int64  `json:"bound_at"`
}

func (s *Store) CreateBindingCode() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	code := strings.ToUpper(hex.EncodeToString(random[:]))
	_, err := s.db.Exec(`INSERT INTO binding_codes (code_hash, code_hint, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		bindingCodeHash(code), code[:4]+"…"+code[len(code)-4:], time.Now().Unix(), time.Now().Add(24*time.Hour).Unix())
	if err != nil {
		return "", err
	}
	return code, nil
}

func bindingCodeHash(code string) string {
	hash := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(hash[:])
}

func (s *Store) ListBindingCodes(page int) ([]BindingCode, int, error) {
	if page < 1 || page > 1000000 {
		return nil, 0, fmt.Errorf("invalid page")
	}
	var total int
	if err := s.db.QueryRow(`SELECT count(*) FROM binding_codes`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(`SELECT id, code_hint, created_at, expires_at, coalesce(user_openid,''), coalesce(bound_at,0)
		FROM binding_codes ORDER BY id DESC LIMIT 50 OFFSET ?`, (page-1)*50)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []BindingCode{}
	for rows.Next() {
		var code BindingCode
		if err := rows.Scan(&code.ID, &code.Hint, &code.CreatedAt, &code.ExpiresAt, &code.UserOpenID, &code.BoundAt); err != nil {
			return nil, 0, err
		}
		out = append(out, code)
	}
	return out, total, rows.Err()
}

// Consume the code and claim the QQ identity in one transaction.
func (s *Store) BindCode(userOpenID, code string) error {
	if userOpenID == "" {
		return fmt.Errorf("missing user identity")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var bound, pending int
	if err := tx.QueryRow(`SELECT (SELECT count(*) FROM qq_bindings WHERE user_openid = ?) +
		(SELECT count(*) FROM binding_codes WHERE user_openid = ?)`, userOpenID, userOpenID).Scan(&bound); err != nil {
		return err
	}
	if bound > 0 {
		return ErrMemberBound
	}
	if err := tx.QueryRow(`SELECT count(*) FROM binding_requests WHERE user_openid = ? AND expires_at > ?`, userOpenID, time.Now().Unix()).Scan(&pending); err != nil {
		return err
	}
	if pending == 0 {
		return ErrBindingExpired
	}
	res, err := tx.Exec(`UPDATE binding_codes SET user_openid = ?, bound_at = ?
		WHERE code_hash = ? AND user_openid IS NULL AND expires_at > ?`, userOpenID, time.Now().Unix(), bindingCodeHash(code), time.Now().Unix())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrInvalidCode
	}
	if _, err := tx.Exec(`DELETE FROM binding_requests WHERE user_openid = ?`, userOpenID); err != nil {
		return err
	}
	return tx.Commit()
}
