package cli

import (
	"context"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"
)

var panCommand = serviceCommand{
	name:    "pan",
	summary: "浏览、下载、上传交大云盘文件及创建目录",
	help: `sjtu-mcp login pan  在独立窗口使用 jAccount 登录交大云盘
  pan list [--path 路径]                               查看目录内容（默认为 /）
  pan info [--path 路径]                               查看文件或目录元数据
  pan download --path 路径 --confirm-save              下载文件到本机下载目录（不限制大小）
  pan mkdir --path 路径                                创建新目录（冲突时默认不覆盖）
  pan upload --path 云盘路径 --file 本机路径 [--overwrite]  上传本机普通文件（默认不覆盖）
  --json 输出结构化结果`,
	run: runPan,
}

func runPan(ctx context.Context, svc *services.Client, action string, rest []string, streams IO) error {
	c := svc.Pan()
	var data any
	var msg string
	var err error
	var pf parsedFlags
	switch action {
	case "list":
		pf, err = parseQueryFlags(rest, "path")
		if err != nil {
			return err
		}
		data, msg, err = c.List(ctx, pan.PanPathQuery{Path: pf.values["path"]})
	case "info":
		pf, err = parseQueryFlags(rest, "path")
		if err != nil {
			return err
		}
		data, msg, err = c.Info(ctx, pan.PanPathQuery{Path: pf.values["path"]})
	case "mkdir":
		pf, err = parseQueryFlags(rest, "path")
		if err != nil {
			return err
		}
		data, msg, err = c.Mkdir(ctx, pan.PanPathQuery{Path: pf.values["path"]})
	case "download":
		pf, err = parseStrictFlags(rest, map[string]bool{"path": true}, map[string]bool{"confirm-save": true, "json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, msg, err = c.Download(ctx, pan.PanDownloadQuery{
			Path:        pf.values["path"],
			ConfirmSave: pf.bools["confirm-save"],
		})
	case "upload":
		pf, err = parseStrictFlags(rest, map[string]bool{"path": true, "file": true}, map[string]bool{"overwrite": true, "json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, msg, err = c.Upload(ctx, pan.PanUploadQuery{
			Path:      pf.values["path"],
			LocalPath: pf.values["file"],
			Overwrite: pf.bools["overwrite"],
		})
	default:
		return core.NewFailure(core.ErrUsage)
	}
	if err != nil {
		return err
	}
	return writeOut(streams.Stdout, pf.bools["json"], data, msg)
}
