package qqbot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

func (c *Client) ReplyC2C(ctx context.Context, userOpenID, msgID, eventID, content string) error {
	if userOpenID == "" || (msgID == "") == (eventID == "") {
		return fmt.Errorf("C2C reply requires a user and exactly one reply credential")
	}
	payload := map[string]any{"msg_type": 0, "content": content}
	if msgID != "" {
		payload["msg_id"] = msgID
	} else {
		payload["event_id"] = eventID
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v2/users/"+url.PathEscape(userOpenID)+"/messages", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "QQBot "+token)
	return c.do(req, nil)
}

// EnsureBindingMenu appends the C2C menu entry without replacing existing items.
func (c *Client) EnsureBindingMenu(ctx context.Context) error {
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v2/menu", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "QQBot "+token)
	var out struct {
		Menu json.RawMessage `json:"menu"`
	}
	if err := c.do(req, &out); err != nil {
		return err
	}
	if len(out.Menu) == 0 {
		return fmt.Errorf("menu response is missing menu")
	}
	var menu map[string]json.RawMessage
	if err := json.Unmarshal(out.Menu, &menu); err != nil {
		return err
	}
	var items []json.RawMessage
	if raw := menu["items"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &items); err != nil {
			return err
		}
	}
	for _, raw := range items {
		var item struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			Message string `json:"send_message"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}
		if item.Type == "send_message" && item.Message == "/绑定" {
			return nil
		}
		if item.Name == "绑定账号" {
			return fmt.Errorf("a different binding menu already exists; refusing to overwrite it")
		}
	}
	if len(items) >= 10 {
		return fmt.Errorf("C2C menu already has 10 items")
	}
	items = append(items, json.RawMessage(`{"type":"send_message","name":"绑定账号","send_message":"/绑定"}`))
	if menu == nil {
		menu = map[string]json.RawMessage{}
	}
	menu["items"], err = json.Marshal(items)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"menu": menu})
	if err != nil {
		return err
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodPut, c.base+"/v2/menu", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "QQBot "+token)
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, nil)
}
