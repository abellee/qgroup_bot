// Package binding records membership events and handles account binding in C2C only.
package binding

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"qgroup-bot/internal/qqbot"
	"qgroup-bot/internal/store"
)

type Sender interface {
	ReplyC2C(context.Context, string, string, string, string) error
	AcknowledgeInteraction(context.Context, string) error
}

type Service struct {
	st     *store.Store
	qq     Sender
	groups map[string]struct{}
	log    *slog.Logger
}

func New(st *store.Store, qq Sender, groups map[string]struct{}, log *slog.Logger) *Service {
	return &Service{st: st, qq: qq, groups: groups, log: log}
}

func (s *Service) HandleEvent(ctx context.Context, env *qqbot.Envelope) {
	switch env.T {
	case qqbot.EventGroupMemberAdd, qqbot.EventGroupMemberRemove:
		var ev qqbot.MemberEvent
		if err := json.Unmarshal(env.D, &ev); err != nil || ev.Timestamp <= 0 || ev.MemberOpenID == "" || env.ID == "" {
			s.log.Warn("invalid membership event", "id", env.ID)
			return
		}
		if _, ok := s.groups[ev.GroupOpenID]; !ok {
			return
		}
		s.log.Info("group membership event", "t", env.T, "group_openid", ev.GroupOpenID, "member_openid", ev.MemberOpenID, "timestamp", ev.Timestamp)
		if s.st == nil {
			s.log.Error("membership store unavailable")
			return
		}
		if err := s.st.RecordMembership(store.MembershipEvent{EventID: env.ID, GroupOpenID: ev.GroupOpenID, MemberOpenID: ev.MemberOpenID,
			Present: env.T == qqbot.EventGroupMemberAdd, Timestamp: ev.Timestamp, Callback: env.Raw}); err != nil {
			s.log.Error("membership save failed", "error", err)
		}
	case qqbot.EventC2CMessageCreate:
		var ev qqbot.C2CMessageEvent
		if err := json.Unmarshal(env.D, &ev); err != nil || ev.ID == "" || ev.Author.UserOpenID == "" {
			s.log.Warn("invalid C2C message", "id", env.ID)
			return
		}
		s.reply(ctx, ev.Author.UserOpenID, ev.ID, "", s.handleInput(ctx, ev.Author.UserOpenID, strings.TrimSpace(ev.Content)))
	case qqbot.EventInteractionCreate:
		var ev qqbot.InteractionEvent
		if err := json.Unmarshal(env.D, &ev); err != nil {
			s.log.Warn("invalid interaction", "id", env.ID)
			return
		}
		if (ev.Type != 11 && ev.Type != 12) || ev.UserOpenID == "" || ev.GroupOpenID != "" || ev.MemberOpenID != "" || ev.ID == "" || env.ID == "" {
			return
		}
		if ev.Scene != "c2c" && ev.ChatType != 2 {
			return
		}
		r := ev.Data.Resolved
		if r.ButtonData != qqbot.BindingButtonID && r.ButtonID != qqbot.BindingButtonID && r.FeatureID != qqbot.BindingButtonID {
			return
		}
		if err := s.qq.AcknowledgeInteraction(ctx, ev.ID); err != nil {
			s.log.Error("binding button acknowledgement failed", "error", err)
			return
		}
		s.reply(ctx, ev.UserOpenID, "", env.ID, s.begin(ev.UserOpenID))
	}
}

func (s *Service) begin(userOpenID string) string {
	if s.st == nil {
		return "绑定服务暂时不可用，请稍后再试。"
	}
	bound, err := s.st.IsMemberBound(userOpenID)
	if err != nil {
		s.log.Error("binding lookup failed", "error", err)
		return "查询失败，请稍后重试。"
	}
	if bound {
		return "你已完成绑定，无需重复绑定。"
	}
	if err := s.st.BeginBinding(userOpenID, time.Now().Add(5*time.Minute)); err != nil {
		s.log.Error("binding request save failed", "error", err)
		return "暂时无法开始绑定，请稍后重试。"
	}
	return "请在 5 分钟内发送机器人管理后台生成的绑定码。"
}

func (s *Service) handleInput(ctx context.Context, userOpenID, text string) string {
	if text == "绑定" || text == "/绑定" || text == "绑定账号" {
		return s.begin(userOpenID)
	}
	if s.st == nil {
		return "绑定服务暂时不可用，请稍后再试。"
	}
	bound, err := s.st.IsMemberBound(userOpenID)
	if err != nil {
		s.log.Error("binding lookup failed", "error", err)
		return "查询失败，请稍后重试。"
	}
	if bound {
		return "你已完成绑定，无需重复绑定。"
	}
	pending, err := s.st.AwaitingBinding(userOpenID)
	if err != nil {
		s.log.Error("binding request lookup failed", "error", err)
		return "绑定服务暂时不可用，请稍后重试。"
	}
	if !pending {
		return "请点击下方菜单的“绑定账号”并发送绑定指令，再输入绑定码。也可以直接发送 /绑定。"
	}
	if len(text) != 32 {
		return "请输入完整的 32 位绑定码，不要输入邮箱。"
	}
	err = s.st.BindCode(userOpenID, text)
	switch {
	case errors.Is(err, store.ErrMemberBound):
		return "你已完成绑定，无需重复绑定。"
	case errors.Is(err, store.ErrInvalidCode):
		return "绑定码无效、已使用或已过期，请检查后重试。"
	case errors.Is(err, store.ErrBindingExpired):
		return "绑定已过期，请重新点击“绑定账号”按钮。"
	case err != nil:
		s.log.Error("binding save failed", "error", err)
		return "绑定保存失败，请稍后重试。"
	default:
		s.log.Info("QQ binding completed", "user_openid", userOpenID)
		return "绑定成功。"
	}
}

func (s *Service) reply(ctx context.Context, userOpenID, msgID, eventID, text string) {
	if err := s.qq.ReplyC2C(ctx, userOpenID, msgID, eventID, text); err != nil {
		s.log.Error("binding reply failed", "error", err)
	}
}
