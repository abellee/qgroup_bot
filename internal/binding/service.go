// Package binding records membership events and handles account binding in C2C only.
package binding

import (
	"context"
	"encoding/json"
	"log/slog"

	"qgroup-bot/internal/qqbot"
	"qgroup-bot/internal/store"
)

type Sender interface {
	ReplyC2C(context.Context, string, string, string, string) error
	AcknowledgeInteraction(context.Context, string) error
}

type Directory interface {
	LeaveQQGroup(context.Context, string) error
}

type Service struct {
	st     *store.Store
	qq     Sender
	dir    Directory
	groups map[string]struct{}
	log    *slog.Logger
}

func New(st *store.Store, qq Sender, dir Directory, groups map[string]struct{}, log *slog.Logger) *Service {
	return &Service{st: st, qq: qq, dir: dir, groups: groups, log: log}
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
		} else if err := s.st.RecordMembership(store.MembershipEvent{EventID: env.ID, GroupOpenID: ev.GroupOpenID, MemberOpenID: ev.MemberOpenID,
			Present: env.T == qqbot.EventGroupMemberAdd, Timestamp: ev.Timestamp, Callback: env.Raw}); err != nil {
			s.log.Error("membership save failed", "error", err)
		}
		if env.T == qqbot.EventGroupMemberRemove {
			if err := s.dir.LeaveQQGroup(ctx, ev.MemberOpenID); err != nil {
				s.log.Error("backend membership leave failed: manual follow-up required", "event_id", env.ID, "group_openid", ev.GroupOpenID, "member_openid", ev.MemberOpenID, "error", err)
			} else {
				s.log.Info("backend membership left", "event_id", env.ID, "group_openid", ev.GroupOpenID, "member_openid", ev.MemberOpenID)
			}
		}
	case qqbot.EventC2CMessageCreate:
		var ev qqbot.C2CMessageEvent
		if err := json.Unmarshal(env.D, &ev); err != nil || ev.ID == "" || ev.Author.UserOpenID == "" {
			s.log.Warn("invalid C2C message", "id", env.ID)
			return
		}
		s.reply(ctx, ev.Author.UserOpenID, ev.ID, "", bindingUnavailable)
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
		s.reply(ctx, ev.UserOpenID, "", env.ID, bindingUnavailable)
	}
}

const bindingUnavailable = "绑定码由 sub2api 系统生成。绑定功能暂未接通，请稍后再试。"

func (s *Service) reply(ctx context.Context, userOpenID, msgID, eventID, text string) {
	if err := s.qq.ReplyC2C(ctx, userOpenID, msgID, eventID, text); err != nil {
		s.log.Error("binding reply failed", "error", err)
	}
}
