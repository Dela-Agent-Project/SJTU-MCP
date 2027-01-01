package logistics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const logisticsSite = "https://houqin.sjtu.edu.cn/web/news/"

var logisticsID = regexp.MustCompile(`^[a-zA-Z0-9_]{1,32}/[0-9]{1,20}$`)

type LogisticsQuery struct {
	Query  string `json:"query,omitempty" jsonschema:"标题关键词发送给后勤中心，如 巴士、班车、寒假。留空浏览最近通知。"`
	Since  string `json:"since,omitempty" jsonschema:"本机筛选当前页的发布日期下限，包含当天。填写 YYYY-MM-DD 或 today。"`
	Before string `json:"before,omitempty" jsonschema:"本机筛选当前页的发布日期上限，不含当天。填写 YYYY-MM-DD。"`
	Page   *int   `json:"page,omitempty" jsonschema:"原站页码，从 1 开始，每页最多 10 条。"`
}

type LogisticsPage struct {
	URL         string            `json:"url"`
	Page        int               `json:"page"`
	NextPage    *int              `json:"nextPage,omitempty"`
	SourceTotal int               `json:"sourceTotal"`
	Items       []shared.NewsItem `json:"items"`
	Note        string            `json:"note"`
}

func (c *Client) SearchLogisticsNotices(ctx context.Context, q LogisticsQuery) (*LogisticsPage, string, error) {
	usage := core.NewFailure(core.ErrUsage)
	page := 1
	if q.Page != nil {
		page = *q.Page
		if page < 1 || page > 10000 {
			return nil, "", usage
		}
	}
	if q.Since == "today" {
		q.Since = shared.ShanghaiDay(c.Time())
	}
	for _, date := range []string{q.Since, q.Before} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return nil, "", usage
			}
		}
	}
	if q.Before != "" && q.Since >= q.Before {
		return nil, "", usage
	}
	form := url.Values{}
	if q.Query != "" {
		query, err := shared.ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		form.Set("newsTitle", query)
	}
	const size = 10
	target := fmt.Sprintf("%ssearch/tzgg/%d/%d", logisticsSite, page, size)
	body, err := c.PostForm(ctx, target, form)
	if err != nil {
		return nil, "", err
	}
	var res struct {
		Code int `json:"code"`
		Data struct {
			Total    *int `json:"total,string"`
			Page     int  `json:"pageNum"`
			Pages    int  `json:"pages"`
			PageSize int  `json:"pageSize"`
			Next     int  `json:"nextPage"`
			List     []struct {
				ID         string `json:"newsId"`
				Kind       string `json:"newsType"`
				Title      string `json:"newsTitle"`
				Date       string `json:"releaseDate"`
				Visibility string `json:"viewType"`
				Public     string `json:"viewTypeName"`
				State      string `json:"fbzt"`
			} `json:"list"`
		} `json:"data"`
	}
	bad := core.NewFailure(core.ErrResponse)
	if json.Unmarshal(body, &res) != nil || res.Code != 200 || res.Data.Total == nil {
		return nil, "", bad
	}
	data, total := res.Data, *res.Data.Total
	if total < 0 || total > 10000*size || data.Page != page || data.Pages != (total+size-1)/size || data.PageSize != size || data.List == nil || len(data.List) != min(size, max(0, total-(page-1)*size)) {
		return nil, "", bad
	}
	out := &LogisticsPage{URL: logisticsSite + "tzgg", Page: page, SourceTotal: total, Items: []shared.NewsItem{}, Note: "标题搜索由后勤中心提供。总数和翻页按原站计算，日期仅筛选当前页的发布日期。实际执行时间请看原文。"}
	if page < data.Pages {
		if data.Next != page+1 {
			return nil, "", bad
		}
		out.NextPage = &data.Next
	} else if data.Next != 0 {
		return nil, "", bad
	}
	if page > max(1, data.Pages) {
		out.Note = "页码超出范围。" + out.Note
	}
	seen := map[string]bool{}
	skipped := 0
	for _, row := range data.List {
		if row.Visibility != "10" || row.Public != "公开查看" || row.State != "已发布" {
			skipped++
			continue
		}
		id := row.Kind + "/" + row.ID
		title := shared.CleanField(row.Title)
		if _, err := time.Parse(time.DateOnly, row.Date); err != nil || title == "" || !logisticsID.MatchString(id) || seen[id] {
			return nil, "", bad
		}
		seen[id] = true
		if row.Date < q.Since || q.Before != "" && row.Date >= q.Before {
			continue
		}
		out.Items = append(out.Items, shared.NewsItem{ID: id, Title: title, Date: row.Date, URL: logisticsSite + "view/" + id})
	}
	if skipped > 0 {
		out.Note += fmt.Sprintf("当页有 %d 条未明确标为公开且已发布，已跳过。", skipped)
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(item shared.NewsItem) string { return item.Date + "  " + item.Title + "\n" + item.URL })
	return out, fmt.Sprintf("后勤通知  原站共 %d 条  第 %d 页\n%s\n%s", total, page, out.Note, text), nil
}
