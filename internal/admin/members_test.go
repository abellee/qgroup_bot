package admin

import (
	"fmt"
	"net/http"
	"testing"

	"qgroup-bot/internal/store"
)

func TestMembershipListRequiresLoginAndPaginates(t *testing.T) {
	st, srv := newTestServer(t)
	c := newClient(t, srv)
	if rr := c.do(http.MethodGet, "/admin/api/membership-events", nil); rr.Code != 401 {
		t.Fatalf("unauthenticated list: %d", rr.Code)
	}
	for i := 0; i < 51; i++ {
		if err := st.RecordMembership(store.MembershipEvent{EventID: fmt.Sprint(i), GroupOpenID: "g1", MemberOpenID: "m1", Present: i%2 == 0, Timestamp: int64(100 + i)}); err != nil {
			t.Fatal(err)
		}
	}
	logIn(t, c)
	rr := c.do(http.MethodGet, "/admin/api/membership-events", nil)
	data := jsonOf(t, rr)
	rows, _ := data["items"].([]any)
	if rr.Code != 200 || data["total"] != float64(51) || len(rows) != 50 {
		t.Fatalf("first page: %d %+v", rr.Code, data)
	}
	rr = c.do(http.MethodGet, "/admin/api/membership-events?page=2", nil)
	rows, _ = jsonOf(t, rr)["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["timestamp"] != float64(100) {
		t.Fatalf("page 2: %s", rr.Body)
	}
	for _, page := range []string{"0", "-1", "bad", "1000001"} {
		if rr := c.do(http.MethodGet, "/admin/api/membership-events?page="+page, nil); rr.Code != 400 {
			t.Fatalf("invalid page accepted: %s", page)
		}
	}
	if rr := c.do(http.MethodPost, "/admin/api/membership-events", map[string]any{}); rr.Code != 405 {
		t.Fatalf("mutation accepted: %d", rr.Code)
	}
}
