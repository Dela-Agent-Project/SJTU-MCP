package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"unicode/utf8"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

const wjHelp = `sjtu-mcp wj preview --stdin [--json]    从标准输入读一份 UTF-8 JSON，仅在本机校验、预览，未上传
  {"title":"活动时间","questions":[{"kind":"single","title":"何时方便？","options":["上午","下午"]}]}
sjtu-mcp login wj                       在独立窗口使用 jAccount 登录交大问卷
sjtu-mcp wj list [--query 标题] [--page 页码] [--json]    本人创建的问卷，每页 20 份
sjtu-mcp wj get --id 问卷编号 [--json]    核对状态、回收数和预览入口，不读取答卷
sjtu-mcp wj stats --id 问卷编号 [--json]    仅读取前 20 道基础选择题的选项统计
sjtu-mcp wj create --stdin --confirm-create    新建一份线上草稿，不发布
sjtu-mcp wj review --id 问卷编号    读取线上审核稿和版本
sjtu-mcp wj publish --id 问卷编号 --revision 审核版本 --confirm-publish    仅在本人确认后发布`

func runWJ(ctx context.Context, svc *services.Client, args []string, streams IO) error {
	pf, err := parseStrictFlags(args, map[string]bool{"query": true, "page": true, "id": true, "revision": true}, map[string]bool{"json": true, "stdin": true, "help": true, "confirm-create": true, "confirm-publish": true})
	if err != nil || len(pf.positionals) > 1 {
		return core.NewFailure(core.ErrUsage)
	}
	asJSON := pf.bools["json"]
	if pf.bools["help"] || len(pf.positionals) == 0 && len(pf.values) == 0 && !pf.bools["stdin"] {
		return writeOut(streams.Stdout, asJSON, map[string]string{"help": wjHelp}, wjHelp)
	}
	if len(pf.positionals) != 1 {
		return core.NewFailure(core.ErrUsage)
	}
	var data any
	var msg string
	action := pf.positionals[0]
	if pf.bools["confirm-create"] != (action == "create") || pf.bools["confirm-publish"] != (action == "publish") {
		return core.NewFailure(core.ErrUsage)
	}
	if _, ok := pf.values["revision"]; ok != (action == "publish") {
		return core.NewFailure(core.ErrUsage)
	}
	switch action {
	case "list":
		if _, hasID := pf.values["id"]; hasID || pf.bools["stdin"] {
			return core.NewFailure(core.ErrUsage)
		}
		q := services.WJListQuery{Query: pf.values["query"]}
		if val, ok := pf.values["page"]; ok {
			q.Page, err = parsePosInt(val)
			if err != nil {
				return err
			}
		}
		data, msg, err = svc.ListWJ(ctx, q)
	case "publish":
		id, bad := parsePosInt(pf.values["id"])
		if bad != nil || len(pf.values) != 2 || pf.bools["stdin"] {
			return core.NewFailure(core.ErrUsage)
		}
		data, msg, err = svc.PublishWJ(ctx, services.WJPublish{ID: id, Version: pf.values["revision"], ConfirmPublish: pf.bools["confirm-publish"]})
	case "get", "review", "stats":
		id, bad := parsePosInt(pf.values["id"])
		if bad != nil || len(pf.values) != 1 || pf.bools["stdin"] {
			return core.NewFailure(core.ErrUsage)
		}
		if action == "stats" {
			data, msg, err = svc.WJStats(ctx, services.WJQuery{ID: id})
		} else if action == "review" {
			data, msg, err = svc.ReviewWJ(ctx, services.WJQuery{ID: id})
		} else {
			data, msg, err = svc.GetWJ(ctx, services.WJQuery{ID: id})
		}
	case "preview", "create":
		if !pf.bools["stdin"] || len(pf.values) != 0 {
			return core.NewFailure(core.ErrUsage)
		}
		const limit = 128 << 10
		raw, readErr := io.ReadAll(io.LimitReader(streams.Stdin, limit+1))
		if readErr != nil || len(raw) > limit || !utf8.Valid(raw) {
			return &core.Failure{Code: core.ErrUsage, Message: "请使用不超过 128 KiB 的 UTF-8 问卷 JSON。"}
		}
		var draft services.WJDraft
		d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
		d.DisallowUnknownFields()
		if d.Decode(&draft) != nil || d.Decode(new(any)) != io.EOF {
			return &core.Failure{Code: core.ErrUsage, Message: "请传入一份完整的问卷 JSON，检查字段名和类型。"}
		}
		if action == "create" {
			data, msg, err = svc.CreateWJ(ctx, services.WJCreate{Draft: draft, ConfirmCreate: pf.bools["confirm-create"]})
		} else {
			data, msg, err = services.PreviewWJ(ctx, draft)
		}
	default:
		return core.NewFailure(core.ErrUsage)
	}
	if err != nil {
		return err
	}
	return writeOut(streams.Stdout, asJSON, data, msg)
}
