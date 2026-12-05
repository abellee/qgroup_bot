package qqbot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestC2CReplyAndInteractionCredentials(t *testing.T) {
	client, requests := replyStub(t, `{"code":0}`)
	ctx := context.Background()
	if err := client.ReplyC2C(ctx, "qq1", "msg1", "", "请输入邮箱"); err != nil {
		t.Fatal(err)
	}
	if err := client.ReplyC2C(ctx, "qq2", "", "event2", "请输入邮箱"); err != nil {
		t.Fatal(err)
	}
	if err := client.AcknowledgeInteraction(ctx, "interaction1"); err != nil {
		t.Fatal(err)
	}
	got := requests()
	if len(got) != 3 {
		t.Fatalf("requests=%+v", got)
	}
	if got[0].Path != "/v2/users/qq1/messages" || got[0].Body["msg_id"] != "msg1" || got[0].Body["event_id"] != nil || got[0].Body["msg_type"] != float64(0) {
		t.Fatalf("message reply=%+v", got[0])
	}
	if got[1].Path != "/v2/users/qq2/messages" || got[1].Body["event_id"] != "event2" || got[1].Body["msg_id"] != nil {
		t.Fatalf("event reply=%+v", got[1])
	}
	if got[2].Path != "/interactions/interaction1" || got[2].Body["code"] != float64(0) {
		t.Fatalf("ack=%+v", got[2])
	}
	for _, args := range [][3]string{{"", "m", ""}, {"qq", "", ""}, {"qq", "m", "e"}} {
		if err := client.ReplyC2C(ctx, args[0], args[1], args[2], "text"); err == nil {
			t.Fatal("invalid credential accepted")
		}
	}
	if len(requests()) != 3 {
		t.Fatal("invalid credential made a request")
	}
}

func TestBindingMenuPreservesExistingItemsAndIsIdempotent(t *testing.T) {
	var mu sync.Mutex
	menu := json.RawMessage(`{"items":[{"name":"帮助","type":"send_message","send_message":"/help","extra":"keep"}],"extra":"keep"}`)
	writes := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/app/getAppAccessToken") {
			io.WriteString(w, `{"access_token":"tok","expires_in":7200}`)
			return
		}
		if r.URL.Path != "/v2/menu" || r.Header.Get("Authorization") != "QQBot tok" {
			t.Error("wrong menu request")
		}
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet {
			fmt.Fprintf(w, `{"version":1,"menu":%s}`, menu)
			return
		}
		if r.Method != http.MethodPut {
			t.Error("menu update must use PUT")
		}
		var body struct {
			Menu json.RawMessage `json:"menu"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		menu = body.Menu
		writes++
		io.WriteString(w, `{"version":2}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "app", "secret", srv.Client())
	for i := 0; i < 2; i++ {
		if err := c.EnsureBindingMenu(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	var got struct {
		Items []map[string]any `json:"items"`
		Extra string           `json:"extra"`
	}
	if err := json.Unmarshal(menu, &got); err != nil {
		t.Fatal(err)
	}
	if writes != 1 || len(got.Items) != 2 || got.Items[0]["extra"] != "keep" || got.Extra != "keep" || got.Items[1]["send_message"] != "/绑定" {
		t.Fatalf("writes=%d menu=%s", writes, menu)
	}
}

func TestBindingMenuAcceptsUnconfiguredMenuWithoutVersion(t *testing.T) {
	for _, body := range []string{`{"menu":{}}`, `{"menu":null}`} {
		client, requests := replyStub(t, body)
		if err := client.EnsureBindingMenu(context.Background()); err != nil {
			t.Fatalf("unconfigured menu %s: %v", body, err)
		}
		got := requests()
		if len(got) != 2 {
			t.Fatalf("expected menu read and write: %+v", got)
		}
		menu, _ := got[1].Body["menu"].(map[string]any)
		items, _ := menu["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["send_message"] != "/绑定" {
			t.Fatalf("binding menu not created: %+v", menu)
		}
	}
}

func TestBindingMenuFailsWithoutOverwriting(t *testing.T) {
	fullItems := make([]map[string]string, 10)
	for i := range fullItems {
		fullItems[i] = map[string]string{"name": fmt.Sprint(i), "type": "send_message", "send_message": "/help"}
	}
	full, _ := json.Marshal(map[string]any{"version": 1, "menu": map[string]any{"items": fullItems}})
	for _, body := range []string{`{}`, `{"code":123,"message":"denied"}`, string(full), `{"version":1,"menu":{"items":[{"name":"绑定账号","type":"link","link":"https://example.com"}]}}`} {
		client, requests := replyStub(t, body)
		if err := client.EnsureBindingMenu(context.Background()); err == nil {
			t.Fatalf("invalid menu accepted: %s", body)
		}
		if len(requests()) != 1 {
			t.Fatal("menu was overwritten after a failed read or incompatible config")
		}
	}
}
