package services

import (
	"context"
	"strings"
	"sync"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// ServiceState is the live online status of one campus service.
type ServiceState struct {
	ID      core.Service     `json:"id"`
	Role    string           `json:"role,omitempty"`
	State   string           `json:"state"` // "signed_out" | "connected" | "expired" | "unavailable"
	Code    core.FailureCode `json:"code,omitempty"`
	Message string           `json:"message"`
}

// StatusSummary aggregates live status across all five services.
type StatusSummary struct {
	State    string         `json:"state"`
	Services []ServiceState `json:"services"`
}

// CheckService checks a single campus service online using stored credentials.
func (c *Client) CheckService(ctx context.Context, svc core.Service) ServiceState {
	var err error
	var role string
	switch svc {
	case core.ServiceTeaching:
		_, err = core.WithTeachingSession(ctx, c.Store, func(jar *core.CookieJar) (struct{}, error) {
			role = jar.Role
			return struct{}{}, c.checkTeaching(ctx, jar)
		})
		if core.IsFailureCode(err, core.ErrChanged) || core.IsFailureCode(err, core.ErrSignedOut) {
			role = ""
		}
	case core.ServiceCanvas:
		_, err = core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(tok, _ string) (struct{}, error) {
			return struct{}{}, c.CheckCanvas(ctx, tok)
		})
	case core.ServiceJCourse:
		_, err = core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (struct{}, error) {
			return struct{}{}, c.CheckJCourse(ctx, key)
		})
	case core.ServiceShuiyuan:
		_, err = core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (struct{}, error) {
			return struct{}{}, c.CheckShuiyuan(ctx, auth)
		})
	case core.ServiceMail:
		_, err = core.WithCredential(ctx, c.Store, core.ServiceMail, core.ValidateMail, func(cred core.MailCredential, _ string) (struct{}, error) {
			return struct{}{}, c.CheckMail(ctx, cred)
		})
	default:
		err = core.NewFailure(core.ErrUsage)
	}
	if err == nil {
		return ServiceState{ID: svc, Role: role, State: "connected", Message: "已连接"}
	}
	f := core.SafeFailure(err)
	if f.Code == core.ErrSignedOut || f.Code == core.ErrExpired {
		return ServiceState{ID: svc, Role: role, State: string(f.Code), Code: f.Code, Message: f.Message}
	}
	return ServiceState{ID: svc, Role: role, State: "unavailable", Code: f.Code, Message: "暂时无法验证。" + f.Message}
}

// CheckAllServices checks all five services concurrently and computes an aggregate state.
func (c *Client) CheckAllServices(ctx context.Context) StatusSummary {
	results := make([]ServiceState, len(core.ServiceIDs))
	var wg sync.WaitGroup
	for i, svc := range core.ServiceIDs {
		wg.Add(1)
		go func(idx int, id core.Service) {
			defer wg.Done()
			results[idx] = c.CheckService(ctx, id)
		}(i, svc)
	}
	wg.Wait()

	state := "signed_out"
	hasConnected, hasUnavailable, hasExpired := false, false, false
	for _, r := range results {
		switch r.State {
		case "connected":
			hasConnected = true
		case "unavailable":
			hasUnavailable = true
		case "expired":
			hasExpired = true
		}
	}
	switch {
	case hasConnected:
		state = "connected"
	case hasUnavailable:
		state = "unavailable"
	case hasExpired:
		state = "expired"
	}
	return StatusSummary{State: state, Services: results}
}

// FormatStatusLines renders service states for CLI output.
func FormatStatusLines(items []ServiceState) string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		label := core.ServiceNames[item.ID]
		detail := strings.TrimPrefix(item.Message, label+" ")
		switch item.Role {
		case core.RoleStudent:
			label += "（学生）"
		case core.RoleTeacher:
			label += "（教师）"
		}
		lines = append(lines, label+"  "+detail)
	}
	return strings.Join(lines, "\n")
}

// LoginToken verifies a Canvas or JCourse token online before saving it.
func (c *Client) LoginToken(ctx context.Context, svc core.Service, token string) error {
	if svc != core.ServiceCanvas && svc != core.ServiceJCourse {
		return core.NewFailure(core.ErrUsage)
	}
	if err := c.Store.CheckDirectory(); err != nil {
		return err
	}
	if err := c.Store.CheckKeychain(); err != nil {
		return err
	}
	clean, err := core.ValidateToken(token)
	if err != nil {
		return err
	}
	if svc == core.ServiceCanvas {
		if err := c.CheckCanvas(ctx, clean); err != nil {
			if core.IsFailureCode(err, core.ErrExpired) {
				return core.NewFailure(core.ErrExpired, svc)
			}
			return err
		}
	} else {
		if err := c.CheckJCourse(ctx, clean); err != nil {
			if core.IsFailureCode(err, core.ErrExpired) {
				return core.NewFailure(core.ErrExpired, svc)
			}
			return err
		}
	}
	return c.Store.SaveToken(ctx, svc, clean)
}

// LoginShuiyuan decrypts, verifies online, and saves a Shuiyuan User API Key.
func (c *Client) LoginShuiyuan(ctx context.Context, challenge *ShuiyuanChallenge, ciphertext string) error {
	if err := c.Store.CheckDirectory(); err != nil {
		return err
	}
	if err := c.Store.CheckKeychain(); err != nil {
		return err
	}
	cred, err := challenge.Decode(ciphertext)
	if err != nil {
		return err
	}
	if err := c.CheckShuiyuan(ctx, cred); err != nil {
		if core.IsFailureCode(err, core.ErrExpired) {
			return core.NewFailure(core.ErrExpired, core.ServiceShuiyuan)
		}
		return err
	}
	return c.Store.SaveShuiyuan(ctx, cred)
}

// LoginMail validates, verifies via TLS IMAP, and saves SJTU mail credentials.
func (c *Client) LoginMail(ctx context.Context, address, password string) error {
	if err := c.Store.CheckDirectory(); err != nil {
		return err
	}
	if err := c.Store.CheckKeychain(); err != nil {
		return err
	}
	cred, err := core.ValidateMail(core.MailCredential{Address: address, Password: password})
	if err != nil {
		return err
	}
	if err := c.CheckMail(ctx, cred); err != nil {
		if core.IsFailureCode(err, core.ErrExpired) {
			return core.NewFailure(core.ErrExpired, core.ServiceMail)
		}
		return err
	}
	return c.Store.SaveMail(ctx, cred)
}

// RevokeAndLogoutShuiyuan revokes the remote Shuiyuan key before clearing local storage.
func (c *Client) RevokeAndLogoutShuiyuan(ctx context.Context) error {
	loginID, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, id string) (string, error) {
		if err := c.RevokeShuiyuan(ctx, auth); err != nil {
			return "", err
		}
		return id, nil
	})
	if err != nil {
		return err
	}
	return c.Store.Logout(ctx, core.ServiceShuiyuan, loginID)
}
