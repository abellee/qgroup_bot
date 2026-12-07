package sub2api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestMembershipRequestsMatchBackendContract(t *testing.T) {
	for _, action := range []string{"bind", "leave"} {
		t.Run(action, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodPost || r.URL.Path != "/api/v1/admin/qqbot/chat-group/"+action || r.Header.Get("x-api-key") != "key" || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("unexpected membership request: %s %s", r.Method, r.URL.Path)
				}
				var body map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				want := map[string]string{"member_id": "group-member-not-c2c"}
				if action == "bind" {
					want["qq_email"], want["group_id"], want["qq_nickname"] = "123@qq.com", "group", "昵称"
				}
				if !reflect.DeepEqual(body, want) {
					t.Errorf("body=%v want=%v", body, want)
				}
				fmt.Fprint(w, `{"code":0,"data":{"user_id":1}}`)
			}))
			defer srv.Close()
			c := New(srv.URL, "key", "", srv.Client())
			var err error
			if action == "bind" {
				err = c.BindQQGroup(context.Background(), "123@qq.com", "group", "group-member-not-c2c", "昵称")
			} else {
				err = c.LeaveQQGroup(context.Background(), "group-member-not-c2c")
			}
			if err != nil || calls != 1 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestMembershipErrorsAreNotReportedAsSuccess(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{403, `{"code":"FORBIDDEN","message":"no permission"}`},
		{503, `{"code":0}`},
		{200, `{"code":1}`},
		{200, `{}`},
		{502, `<html>bad gateway</html>`},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			fmt.Fprint(w, tc.body)
		}))
		c := New(srv.URL, "key", "", srv.Client())
		bindErr := c.BindQQGroup(context.Background(), "123@qq.com", "group", "member", "")
		leaveErr := c.LeaveQQGroup(context.Background(), "member")
		srv.Close()
		if bindErr == nil || leaveErr == nil {
			t.Fatalf("accepted failed response: status=%d body=%s", tc.status, tc.body)
		}
	}
}

func TestDepartureSkipsRechargeAndActivityEvenForPaidApplicant(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/admin/users" {
			t.Errorf("previous departure must skip further eligibility queries: %s", r.URL.Path)
			w.WriteHeader(500)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"total":1,"items":[{"id":2,"email":"paid@qq.com","status":"active","chat_group_left_at":"2026-12-07T00:00:00Z"}]}}`)
	}))
	defer srv.Close()
	c := New(srv.URL, "key", "/api/v1/admin/users", srv.Client())
	user, activity, err := c.FindJoinUser(context.Background(), "paid@qq.com", true)
	if err != nil || user == nil || user.ChatGroupLeftAt == nil || activity {
		t.Fatalf("user=%+v activity=%v err=%v", user, activity, err)
	}
}

func TestMissingDepartureFieldRequiresBackendUpgrade(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/admin/users" {
			t.Errorf("old backend must not trigger eligibility queries: %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"code":0,"data":{"total":1,"items":[{"id":2,"email":"paid@qq.com","status":"active"}]}}`)
	}))
	defer srv.Close()
	c := New(srv.URL, "key", "/api/v1/admin/users", srv.Client())
	user, activity, err := c.FindJoinUser(context.Background(), "paid@qq.com", true)
	if err == nil || user != nil || activity {
		t.Fatalf("missing departure field was trusted: user=%+v activity=%v err=%v", user, activity, err)
	}
}
