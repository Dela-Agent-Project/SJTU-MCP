package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/library"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var libraryCommand = serviceCommand{
	name:    "library",
	summary: "查馆藏、数据库、开放时间、通告和在馆人数（无需登录）",
	help: `sjtu-mcp library  图书馆（无需登录）
  library borrowing [--query 关键词]
    查借阅、续借、预约等公开规则。在本机筛选完整条款。
  library hours
    各分馆常规开放时段。考试季、节假日或指定日期以最新通告为准
  library notices [--query 关键词] [--page 页码]
    在图书馆新闻通告栏搜索，每篇最多返回前 1000 字
  library counts
    在馆人数和馆方统计时间，过期数据只供历史参考
  library books --query 书名或作者或ISBN [--page 页码]
    关键词发给馆方公开目录，每页 10 条。使用 --json 可复制 id
  library holdings --id 书目编号 [--page 页码]
    按版本查副本位置、索书号、流通规则和借出情况，每页 20 件
  library databases [--query 关键词] [--page 页码]
    在本机按名称、学科、文献类型和语种筛选。示例 --query "工学 会议文献"
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runLibrary),
}

func runLibrary(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &library.Client{Public: public}
	switch action {
	case "borrowing":
		pf, err := parseQueryFlags(rest, "query")
		if err != nil {
			return err
		}
		data, text, err := client.LibraryBorrowing(ctx, library.BorrowingQuery{Query: pf.values["query"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "hours", "counts":
		pf, err := parseQueryFlags(rest)
		if err != nil {
			return err
		}
		var data any
		var text string
		if action == "hours" {
			data, text, err = client.LibraryHours(ctx, struct{}{})
		} else {
			data, text, err = client.LibraryCounts(ctx, struct{}{})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "books":
		pf, page, err := parseListFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.SearchLibraryBooks(ctx, library.BooksQuery{Query: pf.values["query"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "holdings":
		pf, err := parseQueryFlags(rest, "id", "page")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := client.GetLibraryHoldings(ctx, library.HoldingsQuery{ID: pf.values["id"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "notices", "databases":
		pf, page, err := parseListFlags(rest)
		if err != nil {
			return err
		}
		var data any
		var text string
		if action == "databases" {
			data, text, err = client.LibraryDatabases(ctx, library.LibraryDatabasesQuery{Query: pf.values["query"], Page: page})
		} else {
			data, text, err = client.LibraryNotices(ctx, library.LibraryNoticesQuery{Query: pf.values["query"], Page: page})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
