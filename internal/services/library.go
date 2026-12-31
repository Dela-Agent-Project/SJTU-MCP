package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const librarySite = "https://old.lib.sjtu.edu.cn/f/content/"

type LibraryNoticesQuery struct {
	Query string `json:"query,omitempty" jsonschema:"提交给图书馆新闻通告栏的关键词，如开放、闭馆、考试季；省略查最新一页。"`
	Page  int    `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
}

func (c *Client) LibraryNotices(ctx context.Context, q LibraryNoticesQuery) (*NewsPage, string, error) {
	page, err := ValidatePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	if q.Query != "" {
		if q.Query, err = ValidateKeyword(q.Query); err != nil {
			return nil, "", err
		}
	}
	form := url.Values{"Lid": {"3"}, "pageIndex": {strconv.Itoa(page)}, "keyword": {q.Query}, "type": {""}, "guanyuan": {""}, "lang": {"zh-cn"}}
	body, err := c.publicRequest(ctx, librarySite+"getresultinfo.shtml", form)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Pages   *int `json:"c"`
		Page    int  `json:"dangqianye"`
		Notices []struct {
			ID      int    `json:"id"`
			Column  int    `json:"lId"`
			Title   string `json:"title"`
			Date    string `json:"publishTime"`
			Content string `json:"content"`
			Summary string `json:"zhaiyao"`
		} `json:"detailinfo"`
	}
	if json.Unmarshal(body, &response) != nil || response.Pages == nil || *response.Pages < 0 || response.Page != page ||
		response.Notices == nil || len(response.Notices) > 20 || (*response.Pages >= page) != (len(response.Notices) > 0) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &NewsPage{Category: "library", Page: page, URL: librarySite + "list.shtml?Lid=3", Items: []NewsItem{}}
	if page < *response.Pages && page < 10000 {
		out.NextPage = new(page + 1)
	}
	for _, notice := range response.Notices {
		title := CleanField(notice.Title)
		if notice.ID < 1 || notice.Column != 3 || title == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		id := strconv.Itoa(notice.ID)
		item := NewsItem{ID: id, Title: title, URL: librarySite + "detail.shtml?id=" + id + "&lang=zh-cn"}
		date, _, _ := strings.Cut(notice.Date, " ")
		if _, err := time.Parse(time.DateOnly, date); err == nil {
			item.Date = date
		}
		item.Body = PlainTextHTML(notice.Content, 1000)
		if item.Body == "" {
			item.Body = PlainTextHTML(notice.Summary, 1000)
		}
		if item.Body == "" {
			item.Body = "请在原网页查看图文内容。"
		}
		out.Items = append(out.Items, item)
	}
	text := FormatRows(out.Items, out.NextPage, func(it NewsItem) string {
		return fmt.Sprintf("%s  %s\n%s\n%s\n", it.Date, it.Title, it.URL, it.Body)
	})
	return out, text, nil
}

type LibraryBranchHours struct {
	Campus string `json:"campus"`
	Branch string `json:"branch"`
	Hours  string `json:"hours"`
	Note   string `json:"note,omitempty"`
}

type LibraryHoursResult struct {
	URL   string               `json:"url"`
	Note  string               `json:"note"`
	Items []LibraryBranchHours `json:"items"`
}

func (c *Client) LibraryHours(ctx context.Context, _ struct{}) (*LibraryHoursResult, string, error) {
	doc, err := c.publicHTML(ctx, librarySite+"content.shtml?id=1858")
	if err != nil {
		return nil, "", err
	}
	table := firstTag(doc, "table")
	if table == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &LibraryHoursResult{URL: librarySite + "detail.shtml?id=1858&lang=zh-cn", Note: "这是常规开放表。考试季、节假日或指定日期请另查最新开放通知，以对应日期的通告为准。"}
	// The four columns use independent rowspans, including a shared exam note.
	var values [4]string
	var remaining [4]int
	header := true
	for tr := range table.Descendants() {
		if tr.Type != html.ElementNode || tr.Data != "tr" {
			continue
		}
		col := 0
		for cell := range tr.ChildNodes() {
			if cell.Type != html.ElementNode || cell.Data != "td" && cell.Data != "th" {
				continue
			}
			for col < len(values) && remaining[col] > 0 {
				col++
			}
			if col >= len(values) || hasAttr(cell, "colspan") && attr(cell, "colspan") != "1" {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			span := 1
			if raw := attr(cell, "rowspan"); raw != "" {
				span, err = strconv.Atoi(raw)
				if err != nil || span < 1 || span > 100 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
			}
			values[col], remaining[col] = publicField(cell), span
			col++
		}
		for i := range remaining {
			if remaining[i] == 0 {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			remaining[i]--
		}
		if header {
			if values != [4]string{"校区", "分馆", "开放时间", "备注"} {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			header = false
			continue
		}
		if values[0] == "" || values[1] == "" || values[2] == "" || len(out.Items) >= 100 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		out.Items = append(out.Items, LibraryBranchHours{Campus: values[0], Branch: values[1], Hours: values[2], Note: values[3]})
	}
	if len(out.Items) == 0 || remaining != [4]int{} {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	text := FormatRows(out.Items, nil, func(it LibraryBranchHours) string {
		return strings.TrimSpace(fmt.Sprintf("%s · %s  %s  %s", it.Campus, it.Branch, it.Hours, it.Note))
	})
	return out, text + "\n" + out.Note + "\n" + out.URL, nil
}

type LibraryCount struct {
	Name  string `json:"areaName"`
	Count *int   `json:"inCounter"`
}

type LibraryCountsResult struct {
	URL       string         `json:"url"`
	AsOf      string         `json:"asOf"`
	CheckedAt string         `json:"checkedAt"`
	Stale     bool           `json:"stale"`
	Note      string         `json:"note"`
	Items     []LibraryCount `json:"items"`
}

func (c *Client) LibraryCounts(ctx context.Context, _ struct{}) (*LibraryCountsResult, string, error) {
	raw, err := c.publicRequest(ctx, "https://zgrstj.lib.sjtu.edu.cn/cp", nil)
	if err != nil {
		return nil, "", err
	}
	// Parse the single JSONP envelope without evaluating any JavaScript.
	data, ok := bytes.CutPrefix(bytes.TrimSpace(raw), []byte("CountPerson("))
	if !ok {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	data, ok = bytes.CutSuffix(bytes.TrimSuffix(data, []byte(";")), []byte(")"))
	var response struct {
		Timestamp int64          `json:"timestamp"`
		Numbers   []LibraryCount `json:"numbers"`
	}
	if !ok || json.Unmarshal(data, &response) != nil || len(response.Numbers) == 0 || len(response.Numbers) > 50 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	now := c.now().In(shanghaiLoc)
	asOf := time.UnixMilli(response.Timestamp).In(shanghaiLoc)
	if asOf.Year() < 2000 || asOf.After(now.Add(5*time.Minute)) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &LibraryCountsResult{URL: "https://zgrs.lib.sjtu.edu.cn/", AsOf: asOf.Format(time.RFC3339), CheckedAt: now.Format(time.RFC3339), Stale: now.Sub(asOf) > 10*time.Minute, Items: response.Numbers, Note: "人数为馆方统计快照，不能推断可用座位或开闭馆状态。"}
	if out.Stale {
		out.Note = "该快照已超过 10 分钟，仅供历史参考。" + out.Note
	}
	for i, item := range out.Items {
		name := CleanField(item.Name)
		if item.Count == nil || *item.Count < 0 || name == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		out.Items[i].Name = name
	}
	text := FormatRows(out.Items, nil, func(it LibraryCount) string { return fmt.Sprintf("%s  %d 人", it.Name, *it.Count) })
	return out, "馆方统计时间 " + out.AsOf + "\n" + out.Note + "\n" + text + "\n" + out.URL, nil
}
