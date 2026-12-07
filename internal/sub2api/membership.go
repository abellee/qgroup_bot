package sub2api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

func (c *Client) BindQQGroup(ctx context.Context, email, groupID, memberID, nickname string) error {
	return c.postMembership(ctx, "bind", map[string]string{
		"qq_email": email, "group_id": groupID, "member_id": memberID, "qq_nickname": nickname,
	})
}

func (c *Client) LeaveQQGroup(ctx context.Context, memberID string) error {
	return c.postMembership(ctx, "leave", map[string]string{"member_id": memberID})
}

func (c *Client) postMembership(ctx context.Context, action string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/admin/qqbot/chat-group/"+action, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("x-api-key", c.adminKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("sub2api membership %s: %w", action, err)
	}
	defer resp.Body.Close()
	var out struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return fmt.Errorf("decode membership %s response: %w", action, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || string(out.Code) != "0" {
		return fmt.Errorf("sub2api membership %s failed: http=%d code=%s message=%s", action, resp.StatusCode, out.Code, out.Message)
	}
	return nil
}
