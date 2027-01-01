package notices

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/graduate"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/logistics"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/news"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type RecentNoticesQuery struct {
	Days  *int   `json:"days,omitempty" jsonschema:"含上海今天在内的最近 1 至 90 天，默认 7 天。各栏目只读首页。"`
	Query string `json:"query,omitempty" jsonschema:"本机按标题筛选关键词，例如 寒假，关键词不会发给各网站。"`
}

type RecentNotice struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Date   string `json:"date"`
	URL    string `json:"url"`
}

type RecentNoticesResult struct {
	Start       string         `json:"start"`
	End         string         `json:"end"`
	Checked     []string       `json:"checkedSources"`
	Unavailable []string       `json:"unavailableSources"`
	Undated     int            `json:"undatedSkipped"`
	Items       []RecentNotice `json:"items"`
	Note        string         `json:"note"`
}

// Read one front page per site. An empty slice is a successful check, nil a
// failed one. Never send a user's keyword or fetch article bodies here.
func (c *Client) ListRecentNotices(ctx context.Context, q RecentNoticesQuery) (*RecentNoticesResult, string, error) {
	days := 7
	if q.Days != nil {
		days = *q.Days
	}
	_, filter, err := shared.PageFilter(q.Query, 0)
	if err != nil || days < 1 || days > 90 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	today := c.Time().In(shared.Shanghai)
	out := &RecentNoticesResult{
		Start: today.AddDate(0, 0, 1-days).Format(time.DateOnly), End: today.Format(time.DateOnly),
		Checked: []string{}, Unavailable: []string{}, Items: []RecentNotice{},
		Note: "仅汇总各栏目首页可识别的公开站内通知。按发布日期筛选，可能漏掉后续页或站外通知。执行日期请看原文。",
	}
	var school, jwcItems, graduateItems, logisticsItems []shared.NewsItem
	var wg sync.WaitGroup
	wg.Go(func() {
		if p, _, err := (&news.Client{Public: c.Public}).ListNews(ctx, news.NewsQuery{Category: "notices"}); err == nil {
			school = p.Items
		}
	})
	wg.Go(func() {
		if p, _, err := (&jwc.Client{Public: c.Public}).ListJWCNotices(ctx, jwc.JWCQuery{}); err == nil {
			jwcItems = p.Items
		}
	})
	wg.Go(func() {
		if p, _, err := (&graduate.Client{Public: c.Public}).GraduateNotices(ctx, graduate.GraduateQuery{}); err == nil {
			graduateItems = p.Items
		}
	})
	wg.Go(func() {
		if p, _, err := (&logistics.Client{Public: c.Public}).SearchLogisticsNotices(ctx, logistics.LogisticsQuery{}); err == nil {
			logisticsItems = p.Items
		}
	})
	wg.Wait()
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	seen := map[string]bool{}
	merge := func(source string, rows []shared.NewsItem) {
		if rows == nil {
			out.Unavailable = append(out.Unavailable, source)
			return
		}
		out.Checked = append(out.Checked, source)
		for _, row := range rows {
			if row.Date == "" {
				out.Undated++
				continue
			}
			if row.Date < out.Start || row.Date > out.End || seen[row.URL] || !strings.Contains(shared.NormalizeSearch(row.Title), filter) {
				continue
			}
			seen[row.URL] = true
			out.Items = append(out.Items, RecentNotice{Source: source, ID: row.ID, Title: row.Title, Date: row.Date, URL: row.URL})
		}
	}
	merge("学校通告", school)
	merge("教务处", jwcItems)
	merge("研究生院", graduateItems)
	merge("后勤中心", logisticsItems)
	if len(out.Checked) == 0 {
		return nil, "", &core.Failure{Code: core.ErrNetwork, Message: "学校、教务处、研究生院和后勤中心的通知首页均未能读取，请稍后重试或到原站查看。"}
	}
	slices.SortStableFunc(out.Items, func(a, b RecentNotice) int { return strings.Compare(b.Date, a.Date) })
	if len(out.Unavailable) > 0 {
		out.Note = "结果不完整。未查到的栏目有" + strings.Join(out.Unavailable, "、") + "。" + out.Note
	}
	if out.Undated > 0 {
		out.Note += fmt.Sprintf("已跳过 %d 条未识别发布日期的通知。", out.Undated)
	}
	header := fmt.Sprintf("%s 至 %s（上海）  已查%s，共 %d 条匹配通知。\n%s\n", out.Start, out.End, strings.Join(out.Checked, "、"), len(out.Items), out.Note)
	text := shared.FormatRows(out.Items, nil, func(it RecentNotice) string {
		return fmt.Sprintf("%s  %s  %s  [%s]\n%s", it.Date, it.Source, it.Title, it.ID, it.URL)
	})
	return out, header + text, nil
}
