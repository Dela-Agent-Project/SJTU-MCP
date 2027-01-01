package cli

import (
	"context"
	"io"
	"strconv"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/share"
)

var shareCommand = serviceCommand{
	name:    "share",
	summary: "查询传承交大资料、评价和个人积分，兑换或下载单份资料",
	help: `sjtu-mcp login share  在独立窗口使用 jAccount 登录传承交大
  share points
    查看本人积分余额。
  share mine --kind purchases|uploads|point_logs [--page 页码] [--type materials|redeem|bonus|transfer] [--limit 条数]
    已兑换和上传资料每页固定 6 条。仅积分流水支持 --type 和 --limit（1 至 50，默认 10）。
  share courses --query 课名或课号
    关键词会发往传承交大。课程编号与其他站点不同。
  share materials --course 课程编号 [--query 关键词] [--class 班级编号 | --unarchived] [--page 页码]
    查看资料编号、标价、赞踩、评论数和本人兑换状态。
  share feedback --id 资料编号 [--comment-id 主评论编号] [--page 页码]
    查看资料赞踩和评论，传入主评论编号可查看该条下的回复。
  share purchase --id 资料编号 [--points 清单标价]
    直接兑换一份资料并扣除积分，通常不可退。可用 --points 指定接受的标价。
  share download --id 资料编号 [--output 本机目录或文件路径]
    直接下载已拥有的资料。默认保存在 SJTU-MCP 下载目录，不会自动兑换或扣分。
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Share, runShare),
}

func runShare(ctx context.Context, client *share.Client, action string, rest []string, out io.Writer) error {
	switch action {
	case "points":
		pf, err := parseQueryFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.GetSharePoints(ctx, struct{}{})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "mine":
		pf, err := parseQueryFlags(rest, "kind", "type", "page", "limit")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := share.ShareMyRecordsQuery{Kind: pf.values["kind"], PointType: pf.values["type"], Page: optionalPage(page), Limit: optionalPage(limit)}
		data, text, err := client.ListShareMyRecords(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "feedback", "purchase", "download":
		pf, err := parseStrictFlags(rest, map[string]bool{
			"id": true, "comment-id": action == "feedback", "page": action == "feedback",
			"points": action == "purchase", "output": action == "download",
		}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) != 0 {
			return core.NewFailure(core.ErrUsage)
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		var data any
		var text string
		switch action {
		case "feedback":
			q := share.ShareFeedbackQuery{ID: id}
			for key, dest := range map[string]**int{"comment-id": &q.CommentID, "page": &q.Page} {
				if v, ok := pf.values[key]; ok {
					value, err := parsePosInt(v)
					if err != nil {
						return err
					}
					*dest = &value
				}
			}
			data, text, err = client.GetShareMaterialFeedback(ctx, q)
		case "purchase":
			q := share.SharePurchaseQuery{ID: id}
			if v, ok := pf.values["points"]; ok {
				points, parseErr := strconv.Atoi(v)
				if parseErr != nil || !digitsOnly.MatchString(v) {
					return core.NewFailure(core.ErrUsage)
				}
				q.ExpectedPoints = &points
			}
			data, text, err = client.PurchaseShareMaterial(ctx, q)
		case "download":
			data, text, err = client.DownloadShareMaterial(ctx, share.ShareDownloadQuery{ID: id, Output: pf.values["output"]})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "courses", "materials":
		materials := action == "materials"
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "course": materials, "page": materials, "class": materials}, map[string]bool{"json": true, "unarchived": materials})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if !materials {
			data, text, err = client.SearchShareCourses(ctx, share.ShareCourseQuery{Query: pf.values["query"]})
		} else {
			course, e := parsePosInt(pf.values["course"])
			if e != nil {
				return e
			}
			q := share.ShareMaterialsQuery{Course: course, Query: pf.values["query"], Unarchived: pf.bools["unarchived"]}
			if v, ok := pf.values["class"]; ok {
				id, e := parsePosInt(v)
				if e != nil {
					return e
				}
				q.Class = &id
			}
			if v, ok := pf.values["page"]; ok {
				page, e := parsePosInt(v)
				if e != nil {
					return e
				}
				q.Page = &page
			}
			data, text, err = client.ListShareMaterials(ctx, q)
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
