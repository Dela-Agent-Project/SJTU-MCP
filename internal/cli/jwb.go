package cli

import (
	"context"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwb"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/webview"
)

var jwbCommand = serviceCommand{
	name: "jwb", summary: "登录或退出交我办独立会话",
	help: `sjtu-mcp jwb login [--json]
  需要时显示交我办本人登录窗口。登录状态由本机 WebView 保存。
sjtu-mcp jwb logout [--json]
  单独清除本机交我办会话，不影响学校待办。`,
	run: func(ctx context.Context, _ *services.Client, action string, rest []string, streams IO) error {
		flags, err := parseStrictFlags(rest, nil, map[string]bool{"json": true})
		if err != nil || len(flags.positionals) != 0 || (action != "login" && action != "logout") {
			return core.NewFailure(core.ErrUsage)
		}
		var status string
		want, msg := "signed_out", "已清除交我办后台会话。"
		if action == "login" {
			client := &jwb.JWB{Background: webview.RunBackgroundForm}
			r, _, err := client.Access(ctx, jwb.Access{Action: "login"})
			if err != nil {
				return err
			}
			status = r.Status
			want, msg = "ready", "交我办后台会话已连接。"
		} else {
			r, err := webview.RunBackgroundForm(ctx, jwb.JWBRequest{Op: "logout"})
			if err != nil {
				return err
			}
			status = r.Status
		}
		if status == "busy" {
			return core.NewFailure(core.ErrBusy)
		}
		if status != want {
			return &core.Failure{Code: core.ErrWebView, Message: "未能确认交我办后台会话状态。"}
		}
		return writeOut(streams.Stdout, flags.bools["json"], map[string]string{"status": status}, msg)
	},
}
