package binding

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"qgroup-bot/internal/qqbot"
	"qgroup-bot/internal/store"
	"qgroup-bot/internal/sub2api"
)

type sentReply struct{ user, msgID, eventID, text string }
type senderStub struct {
	replies []sentReply
	acks    []string
}

func (s *senderStub) ReplyC2C(_ context.Context, user, msgID, eventID, text string) error {
	s.replies = append(s.replies, sentReply{user, msgID, eventID, text})
	return nil
}
func (s *senderStub) AcknowledgeInteraction(_ context.Context, id string) error {
	s.acks = append(s.acks, id)
	return nil
}

type directoryStub struct {
	user  *sub2api.User
	err   error
	calls int
}

func (d *directoryStub) FindUserByEmail(_ context.Context, _ string) (*sub2api.User, error) {
	d.calls++
	return d.user, d.err
}

func setup(t *testing.T) (*Service, *store.Store, *senderStub, *directoryStub) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	qq := &senderStub{}
	dir := &directoryStub{}
	return New(st, qq, dir, map[string]struct{}{"g1": {}}, slog.New(slog.NewTextHandler(io.Discard, nil))), st, qq, dir
}

func dispatch(s *Service, kind, id string, body any) {
	raw, _ := json.Marshal(body)
	s.HandleEvent(context.Background(), &qqbot.Envelope{T: kind, ID: id, D: raw})
}

func message(s *Service, user, text string) {
	dispatch(s, qqbot.EventC2CMessageCreate, "envelope", map[string]any{"id": "message", "content": text, "author": map[string]string{"user_openid": user}})
}

func TestC2CBindingFlowAndNoRebinding(t *testing.T) {
	s, st, qq, dir := setup(t)
	dispatch(s, qqbot.EventInteractionCreate, "button-event", map[string]any{
		"id": "interaction", "type": 12, "scene": "c2c", "user_openid": "qq1",
		"data": map[string]any{"resolved": map[string]string{"feature_id": qqbot.BindingButtonID}},
	})
	if len(qq.acks) != 1 || len(qq.replies) != 1 || qq.replies[0].eventID != "button-event" || qq.replies[0].user != "qq1" {
		t.Fatalf("button response: %+v %+v", qq.acks, qq.replies)
	}
	message(s, "qq2", "one@example.com")
	if dir.calls != 0 {
		t.Fatal("another user consumed the pending input")
	}
	message(s, "qq1", "not an email")
	if dir.calls != 0 {
		t.Fatal("invalid email queried")
	}
	message(s, "qq1", "one@example.com")
	if !strings.Contains(qq.replies[len(qq.replies)-1].text, "未找到") {
		t.Fatal("missing account not reported")
	}
	dir.err = errors.New("offline")
	message(s, "qq1", "one@example.com")
	if bound, _ := st.IsMemberBound("qq1"); bound {
		t.Fatal("lookup failure created a binding")
	}
	dir.err = nil
	dir.user = &sub2api.User{ID: 2, Email: "one@example.com"}
	message(s, "qq1", "one@example.com")
	if bound, err := st.IsMemberBound("qq1"); err != nil || !bound {
		t.Fatalf("not bound: %v %v", bound, err)
	}
	if qq.replies[len(qq.replies)-1].text != "绑定成功。" {
		t.Fatal("missing success response")
	}
	message(s, "qq2", "/绑定")
	message(s, "qq2", "one@example.com")
	if !strings.Contains(qq.replies[len(qq.replies)-1].text, "已绑定") {
		t.Fatal("duplicate account not refused")
	}
	if bound, _ := st.IsMemberBound("qq2"); bound {
		t.Fatal("account bound twice")
	}
	calls := dir.calls
	message(s, "qq1", "two@example.com")
	if dir.calls != calls {
		t.Fatal("already bound QQ queried another account")
	}
	if err := st.BeginBinding("expired", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	message(s, "expired", "one@example.com")
	if dir.calls != calls {
		t.Fatal("expired request queried backend")
	}
}

func TestMenuCommandAndMembershipOnlyRecords(t *testing.T) {
	s, st, qq, _ := setup(t)
	message(s, "qq1", "/绑定")
	if pending, _ := st.AwaitingBinding("qq1"); !pending {
		t.Fatal("menu command did not begin binding")
	}
	qq.replies = nil
	for i, kind := range []string{qqbot.EventGroupMemberAdd, qqbot.EventGroupMemberRemove} {
		dispatch(s, kind, kind, map[string]any{"timestamp": 100 + i, "group_openid": "g1", "member_openid": "qq1"})
	}
	dispatch(s, qqbot.EventGroupMemberAdd, "outside", map[string]any{"timestamp": 100, "group_openid": "other", "member_openid": "qq1"})
	dispatch(s, qqbot.EventInteractionCreate, "group-button", map[string]any{
		"id": "interaction", "type": 11, "scene": "group", "user_openid": "qq1", "group_openid": "g1",
		"data": map[string]any{"resolved": map[string]string{"button_id": qqbot.BindingButtonID}},
	})
	dispatch(s, qqbot.EventGroupMessageCreate, "group-mail", map[string]any{"id": "m", "content": "one@example.com", "author": map[string]string{"member_openid": "qq1"}})
	if len(qq.replies) != 0 || len(qq.acks) != 0 {
		t.Fatal("membership or group input triggered a binding response")
	}
	rows, total, err := st.ListMembershipEvents(1, 50)
	if err != nil || total != 2 || len(rows) != 2 || rows[0].Present || !rows[1].Present {
		t.Fatalf("records=%+v total=%d err=%v", rows, total, err)
	}
	if pending, _ := st.AwaitingBinding("qq1"); !pending {
		t.Fatal("leaving a group changed C2C binding state")
	}
}
