package sub2api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRechargeAllowsApprovalBeforeActivityLookup(t *testing.T) {
	for _, active := range []bool{true, false} {
		status := "active"
		if !active {
			status = "disabled"
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/admin/users":
				fmt.Fprintf(w, `{"code":0,"data":{"total":1,"items":[{"id":2,"email":"paid@example.com","chat_group_left_at":null,"status":%q}]}}`, status)
			case "/api/v1/admin/payment/orders":
				q := r.URL.Query()
				if q.Get("user_id") != "2" || q.Get("status") != "COMPLETED" || q.Get("order_type") != "balance" || r.Header.Get("x-api-key") != "key" {
					t.Error("incorrect recharge query")
				}
				fmt.Fprint(w, `{"code":0,"data":{"total":1,"items":[{"user_id":2,"status":"COMPLETED","order_type":"balance","pay_amount":10,"paid_at":"2026-12-01T00:00:00Z"}]}}`)
			default:
				t.Error("paid user unexpectedly queried activity")
				w.WriteHeader(500)
			}
		}))
		c := New(srv.URL, "key", "/api/v1/admin/users", srv.Client())
		found, gotActive, activity, err := c.FindUser(context.Background(), "paid@example.com", true)
		srv.Close()
		if err != nil || !found || gotActive != active || !activity {
			t.Fatalf("found=%v active=%v eligible=%v err=%v", found, gotActive, activity, err)
		}
	}
}

func TestRechargeRejectsUnpaidWrongUserAndLookupErrors(t *testing.T) {
	for _, body := range []string{
		`{"code":0,"data":{"total":1,"items":[{"user_id":3,"status":"COMPLETED","order_type":"balance","pay_amount":1,"paid_at":"2026-12-01T00:00:00Z"}]}}`,
		`{"code":0,"data":{"total":1,"items":[{"user_id":2,"status":"PENDING","order_type":"balance","pay_amount":1}]}}`,
		`{"code":0,"data":{"total":1,"items":[{"user_id":2,"status":"COMPLETED","order_type":"subscription","pay_amount":1,"paid_at":"2026-12-01T00:00:00Z"}]}}`,
		`{"code":0,"data":{"total":1,"items":[]}}`,
		`{"code":403}`, `not JSON`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		c := New(srv.URL, "key", "", srv.Client())
		paid, err := c.hasRecharge(context.Background(), 2)
		srv.Close()
		if paid || err == nil {
			t.Fatalf("invalid recharge accepted: paid=%v err=%v body=%s", paid, err, body)
		}
	}
}
