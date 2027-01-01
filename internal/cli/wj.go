package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"unicode/utf8"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/wj"
)

var wjCommand = serviceCommand{
	name:    "wj",
	summary: "预览、创建和发布本人问卷，查看回收统计",
	help: `sjtu-mcp login wj  在独立窗口使用 jAccount 登录交大问卷
  wj list [--query 标题] [--page 页码]   查看本人创建的问卷
  wj get --id 编号                     查看回收数和编辑、预览入口
  wj stats --id 编号                   查看前 20 道基础选择题的选项统计
  wj preview --stdin                   本机预览 JSON 草稿，不上传
  wj create --stdin                    直接创建一份线上草稿，不发布
  wj review --id 编号                  查看线上草稿、填写设置和版本
  wj publish --id 编号 [--revision 版本]  直接发布，指定版本时若有变化则停止
  --json 输出结构化结果
  草稿示例  {"title":"活动报名","questions":[{"kind":"text","title":"备注"}]}`,
	run: runWJ,
}

func runWJ(ctx context.Context, svc *services.Client, action string, rest []string, streams IO) error {
	c := svc.WJ()
	var data any
	var msg string
	var err error
	var pf parsedFlags
	switch action {
	case "preview", "create":
		pf, err = parseStrictFlags(rest, nil, map[string]bool{"stdin": true, "json": true})
		if err != nil || len(pf.positionals) != 0 || !pf.bools["stdin"] {
			return core.NewFailure(core.ErrUsage)
		}
		const limit = 128 << 10
		raw, errRead := io.ReadAll(io.LimitReader(streams.Stdin, limit+1))
		if errRead != nil || len(raw) > limit || !utf8.Valid(raw) {
			return &core.Failure{Code: core.ErrUsage, Message: "请使用不超过 128 KiB 的 UTF-8 问卷 JSON。"}
		}
		var draft wj.Draft
		decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&draft) != nil || decoder.Decode(new(any)) != io.EOF {
			return &core.Failure{Code: core.ErrUsage, Message: "请传入一份完整的问卷 JSON，检查字段名和类型。"}
		}
		if action == "preview" {
			data, msg, err = wj.PreviewDraft(ctx, draft)
		} else {
			data, msg, err = c.Create(ctx, draft)
		}
	case "list":
		var page int
		pf, page, err = parseListFlags(rest)
		if err != nil {
			return err
		}
		data, msg, err = c.List(ctx, wj.ListQuery{Query: pf.values["query"], Page: page})
	case "get", "review", "stats", "publish":
		if action == "publish" {
			pf, err = parseQueryFlags(rest, "id", "revision")
		} else {
			pf, err = parseQueryFlags(rest, "id")
		}
		if err != nil {
			return err
		}
		id, idErr := parsePosInt(pf.values["id"])
		if idErr != nil {
			return idErr
		}
		switch action {
		case "get":
			data, msg, err = c.Get(ctx, wj.Query{ID: id})
		case "review":
			data, msg, err = c.Review(ctx, wj.Query{ID: id})
		case "stats":
			data, msg, err = c.Stats(ctx, wj.Query{ID: id})
		case "publish":
			revision, supplied := pf.values["revision"]
			if supplied && revision == "" {
				return core.NewFailure(core.ErrUsage)
			}
			data, msg, err = c.Publish(ctx, wj.PublishQuery{ID: id, Version: wj.Revision(revision)})
		}
	default:
		return core.NewFailure(core.ErrUsage)
	}
	if err != nil {
		return err
	}
	return writeOut(streams.Stdout, pf.bools["json"], data, msg)
}
