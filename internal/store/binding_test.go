package store

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestMembershipHistoryDeduplicationAndPagination(t *testing.T) {
	st := newStore(t)
	for _, ev := range []MembershipEvent{
		{EventID: "join", GroupOpenID: "g1", MemberOpenID: "m1", Present: true, Timestamp: 100},
		{EventID: "leave", GroupOpenID: "g1", MemberOpenID: "m1", Present: false, Timestamp: 200, Callback: json.RawMessage(`{"t":"GROUP_MEMBER_REMOVE","unknown":"keep","d":{"member_openid":"m1","extra":123}}`)},
		{EventID: "join", GroupOpenID: "g1", MemberOpenID: "m1", Present: true, Timestamp: 100},
	} {
		if err := st.RecordMembership(ev); err != nil {
			t.Fatal(err)
		}
	}
	rows, total, err := st.ListMembershipEvents(1, 1)
	if err != nil || total != 2 || len(rows) != 1 || rows[0].Present || rows[0].EventID != "leave" {
		t.Fatalf("page 1: %+v %d %v", rows, total, err)
	}
	if !strings.Contains(string(rows[0].Callback), `"unknown":"keep"`) || !strings.Contains(string(rows[0].Callback), `"extra":123`) {
		t.Fatal("unknown callback fields lost")
	}
	rows, _, err = st.ListMembershipEvents(2, 1)
	if err != nil || len(rows) != 1 || !rows[0].Present {
		t.Fatalf("page 2: %+v %v", rows, err)
	}
	if err := st.RecordMembership(MembershipEvent{}); err == nil {
		t.Fatal("invalid event accepted")
	}
}

func TestMembershipMigrationKeepsOldRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE membership_events (event_id TEXT PRIMARY KEY, group_openid TEXT NOT NULL, member_openid TEXT NOT NULL, present INTEGER NOT NULL, event_at INTEGER NOT NULL);
		INSERT INTO membership_events VALUES ('old','g1','m1',1,100);`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows, total, err := st.ListMembershipEvents(1, 50)
	if err != nil || total != 1 || string(rows[0].Callback) != "null" {
		t.Fatalf("legacy record changed: %+v %d %v", rows, total, err)
	}
}

func TestOpenPreservesRetiredLocalBindingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-bindings.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE binding_codes (code_hash TEXT, user_openid TEXT);
		INSERT INTO binding_codes VALUES ('old-code-hash','old-qq');
		CREATE TABLE qq_bindings (user_openid TEXT, user_id INTEGER);
		INSERT INTO qq_bindings VALUES ('legacy-qq',2);`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var qq string
	if err := st.db.QueryRow(`SELECT user_openid FROM binding_codes WHERE code_hash = 'old-code-hash'`).Scan(&qq); err != nil || qq != "old-qq" {
		t.Fatalf("old codes changed: %s %v", qq, err)
	}
	var userID int64
	if err := st.db.QueryRow(`SELECT user_id FROM qq_bindings WHERE user_openid = 'legacy-qq'`).Scan(&userID); err != nil || userID != 2 {
		t.Fatalf("old bindings changed: %d %v", userID, err)
	}
}
