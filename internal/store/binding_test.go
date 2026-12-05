package store

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestBindingExclusivePersistentAndExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bindings.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Bind("qq1", 1, "one@example.com"); !errors.Is(err, ErrBindingExpired) {
		t.Fatalf("no request: %v", err)
	}
	if err := st.BeginBinding("qq1", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.Bind("qq1", 1, "one@example.com"); !errors.Is(err, ErrBindingExpired) {
		t.Fatalf("expired: %v", err)
	}
	if err := st.BeginBinding("qq1", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.Bind("qq1", 1, " One@Example.com "); err != nil {
		t.Fatal(err)
	}
	if err := st.Bind("qq1", 2, "two@example.com"); !errors.Is(err, ErrMemberBound) {
		t.Fatalf("QQ rebound: %v", err)
	}
	if pending, err := st.AwaitingBinding("qq1"); err != nil || pending {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
	if err := st.BeginBinding("qq2", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []struct {
		id    int64
		email string
	}{{1, "renamed@example.com"}, {2, "ONE@example.com"}} {
		if err := st.Bind("qq2", candidate.id, candidate.email); !errors.Is(err, ErrAccountBound) {
			t.Fatalf("duplicate account accepted: %v", err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if bound, err := st.IsMemberBound("qq1"); err != nil || !bound {
		t.Fatalf("binding lost after restart: %v %v", bound, err)
	}
	if pending, err := st.AwaitingBinding("qq2"); err != nil || !pending {
		t.Fatalf("pending lost after restart: %v %v", pending, err)
	}
}

func TestBindingConcurrentAccountClaim(t *testing.T) {
	st := newStore(t)
	for _, qq := range []string{"qq1", "qq2"} {
		if err := st.BeginBinding(qq, time.Now().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, qq := range []string{"qq1", "qq2"} {
		wg.Add(1)
		go func(qq string) { defer wg.Done(); results <- st.Bind(qq, 7, "same@example.com") }(qq)
	}
	wg.Wait()
	close(results)
	won, refused := 0, 0
	for err := range results {
		if err == nil {
			won++
		} else if errors.Is(err, ErrAccountBound) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if won != 1 || refused != 1 {
		t.Fatalf("won=%d refused=%d", won, refused)
	}
}

func TestMembershipHistoryDeduplicationAndPagination(t *testing.T) {
	st := newStore(t)
	for _, ev := range []MembershipEvent{
		{EventID: "join", GroupOpenID: "g1", MemberOpenID: "m1", Present: true, Timestamp: 100},
		{EventID: "leave", GroupOpenID: "g1", MemberOpenID: "m1", Present: false, Timestamp: 200},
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
	rows, _, err = st.ListMembershipEvents(2, 1)
	if err != nil || len(rows) != 1 || !rows[0].Present {
		t.Fatalf("page 2: %+v %v", rows, err)
	}
	if err := st.RecordMembership(MembershipEvent{}); err == nil {
		t.Fatal("invalid event accepted")
	}
}
