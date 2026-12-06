package store

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCodeBindingPersistentExclusiveAndExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "codes.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	code, err := st.CreateBindingCode()
	if err != nil || len(code) != 32 {
		t.Fatalf("code=%q err=%v", code, err)
	}
	if err := st.BindCode("qq1", code); !errors.Is(err, ErrBindingExpired) {
		t.Fatalf("no pending request: %v", err)
	}
	if err := st.BeginBinding("qq1", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.BindCode("qq1", strings.ToLower(code)); err != nil {
		t.Fatal(err)
	}
	rows, total, err := st.ListBindingCodes(1)
	if err != nil || total != 1 || rows[0].UserOpenID != "qq1" || rows[0].BoundAt == 0 || strings.Contains(rows[0].Hint, code) {
		t.Fatalf("rows=%+v total=%d err=%v", rows, total, err)
	}
	var stored string
	if err := st.db.QueryRow(`SELECT code_hash FROM binding_codes`).Scan(&stored); err != nil || stored == code {
		t.Fatal("binding code not hashed")
	}
	if err := st.BeginBinding("qq2", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.BindCode("qq2", code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("reused: %v", err)
	}
	other, err := st.CreateBindingCode()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.BindCode("qq1", other); !errors.Is(err, ErrMemberBound) {
		t.Fatalf("QQ rebound: %v", err)
	}
	if _, err := st.db.Exec(`UPDATE binding_codes SET expires_at = 1 WHERE code_hash = ?`, bindingCodeHash(other)); err != nil {
		t.Fatal(err)
	}
	if err := st.BindCode("qq2", other); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("expired: %v", err)
	}
	if _, err := st.db.Exec(`INSERT INTO qq_bindings VALUES ('legacy',2,'legacy@example.com','2026-12-01')`); err != nil {
		t.Fatal(err)
	}
	if bound, err := st.IsMemberBound("legacy"); err != nil || !bound {
		t.Fatal("legacy binding lost")
	}
	if err := st.BindCode("legacy", code); !errors.Is(err, ErrMemberBound) {
		t.Fatalf("legacy rebound: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if bound, err := st.IsMemberBound("qq1"); err != nil || !bound {
		t.Fatalf("binding lost on restart: %v", err)
	}
	if pending, err := st.AwaitingBinding("qq1"); err != nil || pending {
		t.Fatal("successful request not consumed")
	}
}

func TestConcurrentCodeClaims(t *testing.T) {
	for _, sameQQ := range []bool{false, true} {
		st := newStore(t)
		code, err := st.CreateBindingCode()
		if err != nil {
			t.Fatal(err)
		}
		other := code
		if sameQQ {
			other, err = st.CreateBindingCode()
			if err != nil {
				t.Fatal(err)
			}
		}
		user2 := "qq2"
		if sameQQ {
			user2 = "qq1"
		}
		for _, user := range []string{"qq1", user2} {
			if err := st.BeginBinding(user, time.Now().Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for _, candidate := range []struct{ user, code string }{{"qq1", code}, {user2, other}} {
			wg.Add(1)
			go func(user, code string) { defer wg.Done(); results <- st.BindCode(user, code) }(candidate.user, candidate.code)
		}
		wg.Wait()
		close(results)
		wins := 0
		for err := range results {
			if err == nil {
				wins++
			} else if !errors.Is(err, ErrInvalidCode) && !errors.Is(err, ErrMemberBound) {
				t.Fatal(err)
			}
		}
		if wins != 1 {
			t.Fatalf("concurrent claims succeeded %d times", wins)
		}
	}
}
