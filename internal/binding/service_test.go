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

	"qgroup-bot/internal/qqbot"
	"qgroup-bot/internal/store"
)

type sentReply struct{ user, msgID, eventID, text string }
type senderStub struct {
	replies  []sentReply
	acks     []string
	leaves   []string
	leaveErr error
}

func (s *senderStub) LeaveQQGroup(_ context.Context, memberID string) error {
	s.leaves = append(s.leaves, memberID)
	return s.leaveErr
}

func (s *senderStub) ReplyC2C(_ context.Context, user, msgID, eventID, text string) error {
	s.replies = append(s.replies, sentReply{user, msgID, eventID, text})
	return nil
}
func (s *senderStub) AcknowledgeInteraction(_ context.Context, id string) error {
	s.acks = append(s.acks, id)
	return nil
}

func setup(t *testing.T) (*Service, *store.Store, *senderStub) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	qq := &senderStub{}
	return New(st, qq, qq, map[string]struct{}{"g1": {}}, slog.New(slog.NewTextHandler(io.Discard, nil))), st, qq
}

func dispatch(s *Service, kind, id string, body any) {
	raw, _ := json.Marshal(body)
	s.HandleEvent(context.Background(), &qqbot.Envelope{T: kind, ID: id, D: raw})
}

func message(s *Service, user, text string) {
	dispatch(s, qqbot.EventC2CMessageCreate, "envelope", map[string]any{"id": "message", "content": text, "author": map[string]string{"user_openid": user}})
}

func TestC2CBindingWaitsForSub2APIWithoutAcceptingLocalCodes(t *testing.T) {
	s, _, qq := setup(t)
	dispatch(s, qqbot.EventInteractionCreate, "button-event", map[string]any{
		"id": "interaction", "type": 12, "scene": "c2c", "user_openid": "qq1",
		"data": map[string]any{"resolved": map[string]string{"feature_id": qqbot.BindingButtonID}},
	})
	if len(qq.acks) != 1 || len(qq.replies) != 1 || qq.replies[0].eventID != "button-event" || qq.replies[0].user != "qq1" {
		t.Fatalf("button response: %+v", qq.replies)
	}
	for _, input := range []string{"/绑定", "someone@example.com", strings.Repeat("A", 32)} {
		message(s, "qq1", input)
		response := qq.replies[len(qq.replies)-1]
		if response.text != bindingUnavailable || strings.Contains(response.text, "成功") {
			t.Fatalf("input was accepted before sub2api integration: %+v", response)
		}
	}
}

func TestMenuCommandAndMembershipRecordsAndLeave(t *testing.T) {
	s, st, qq := setup(t)
	message(s, "qq1", "/绑定")
	qq.replies = nil
	for i, kind := range []string{qqbot.EventGroupMemberAdd, qqbot.EventGroupMemberRemove} {
		dispatch(s, kind, kind, map[string]any{"timestamp": 100 + i, "group_openid": "g1", "member_openid": "qq1"})
	}
	dispatch(s, qqbot.EventGroupMemberAdd, "outside", map[string]any{"timestamp": 100, "group_openid": "other", "member_openid": "qq1"})
	dispatch(s, qqbot.EventGroupMemberRemove, "outside-leave", map[string]any{"timestamp": 103, "group_openid": "other", "member_openid": "qq2"})
	dispatch(s, qqbot.EventInteractionCreate, "group-button", map[string]any{
		"id": "interaction", "type": 11, "scene": "group", "user_openid": "qq1", "group_openid": "g1",
		"data": map[string]any{"resolved": map[string]string{"button_id": qqbot.BindingButtonID}},
	})
	dispatch(s, qqbot.EventGroupMessageCreate, "group-mail", map[string]any{"id": "m", "content": "one@example.com", "author": map[string]string{"member_openid": "qq1"}})
	if len(qq.replies) != 0 || len(qq.acks) != 0 {
		t.Fatal("membership or group input triggered a binding response")
	}
	if len(qq.leaves) != 1 || qq.leaves[0] != "qq1" {
		t.Fatalf("backend leave calls = %v", qq.leaves)
	}
	rows, total, err := st.ListMembershipEvents(1, 50)
	if err != nil || total != 2 || len(rows) != 2 || rows[0].Present || !rows[1].Present {
		t.Fatalf("records=%+v total=%d err=%v", rows, total, err)
	}
}

func TestLeaveStillRunsWithoutLocalStore(t *testing.T) {
	qq := &senderStub{}
	s := New(nil, qq, qq, map[string]struct{}{"g1": {}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	dispatch(s, qqbot.EventGroupMemberRemove, "leave", map[string]any{"timestamp": 100, "group_openid": "g1", "member_openid": "member"})
	if len(qq.leaves) != 1 || qq.leaves[0] != "member" {
		t.Fatalf("leave lost when store unavailable: %v", qq.leaves)
	}
}

func TestFailedLeaveKeepsCallbackAndReportsFailure(t *testing.T) {
	s, st, qq := setup(t)
	qq.leaveErr = errors.New("backend unavailable")
	var logs strings.Builder
	s.log = slog.New(slog.NewTextHandler(&logs, nil))
	dispatch(s, qqbot.EventGroupMemberRemove, "leave", map[string]any{"timestamp": 100, "group_openid": "g1", "member_openid": "member"})
	_, total, err := st.ListMembershipEvents(1, 50)
	if err != nil || total != 1 || !strings.Contains(logs.String(), "manual follow-up required") {
		t.Fatalf("leave failure lost: total=%d err=%v logs=%s", total, err, logs.String())
	}
}
