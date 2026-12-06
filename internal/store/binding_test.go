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
