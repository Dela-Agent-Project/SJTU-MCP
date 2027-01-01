package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/hpc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var hpcCommand = serviceCommand{
	name:    "hpc",
	summary: "检索交我算超算平台用户手册（无需登录）",
	help: `sjtu-mcp hpc  交我算手册（无需登录）
  hpc search [--topic 栏目] [--query 关键词] [--page 页码]
    start 入门、accounts 账号、login 登录、system 计算与存储、job 作业与队列
    transport 数据传输、studio 可视化平台、app 软件、container 容器、faq 常见问题
    在本机搜栏目、篇名和小节标题，如 --query "Slurm 环境变量"。省略关键词按篇浏览
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runHPC),
}

func runHPC(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &hpc.Client{Public: public}
	switch action {
	case "search":
		pf, page, err := parseListFlags(rest, "topic")
		if err != nil {
			return err
		}
		data, text, err := client.SearchHPCDocs(ctx, hpc.HPCQuery{Topic: pf.values["topic"], Query: pf.values["query"], Page: optionalPage(page)})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
