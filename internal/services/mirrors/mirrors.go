package mirrors

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const mirrorSite = "https://mirror.sjtu.edu.cn"

var mirrorName = regexp.MustCompile(`^[A-Za-z0-9_+-][A-Za-z0-9_.+-]*(?:/[A-Za-z0-9_+-][A-Za-z0-9_.+-]*)*$`)
var mirrorExternalHelp = regexp.MustCompile(`^https://help\.mirrors\.cernet\.edu\.cn/[A-Za-z0-9_+-][A-Za-z0-9_.+-]*/(?:\?mirror=(?:SJTU-FTP|SJTUG-Siyuan|SJTUG-Zhiyuan))?$`)

type MirrorsQuery struct {
	Query string `json:"query,omitempty" jsonschema:"按项目名筛选，如 ubuntu、pypi、npm。支持 pip、python、cargo、rustup 别名。留空列出目录。"`
	Page  int    `json:"page,omitempty" jsonschema:"页码从 1 开始，每页 15 条。"`
}

type Mirror struct {
	Name        string `json:"name"`
	Server      string `json:"server,omitempty"`
	Status      string `json:"status"`
	LastSuccess string `json:"lastSuccess,omitempty"`
	LastAttempt string `json:"lastAttempt,omitempty"`
	URL         string `json:"url,omitempty"`
	HelpURL     string `json:"helpUrl,omitempty"`
}

type MirrorsPage struct {
	Items    []Mirror `json:"items"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	NextPage *int     `json:"nextPage,omitempty"`
	Note     string   `json:"note"`
}

func (c *Client) SearchMirrors(ctx context.Context, q MirrorsQuery) (*MirrorsPage, string, error) {
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	switch filter {
	case "pip", "python":
		filter = "pypi"
	case "cargo":
		filter = "crates.io"
	case "rustup":
		filter = "rust-static"
	}
	body, err := c.GetJSON(ctx, mirrorSite+"/api/lug-summary.json", "")
	if err != nil {
		return nil, "", err
	}
	var data struct {
		Repos []struct {
			Name                string
			Server              string
			Result              *bool
			Idle                *bool
			State               string
			LastFinished        time.Time
			LastAttemptFinished time.Time
		}
	}
	if json.Unmarshal(body, &data) != nil || len(data.Repos) == 0 || len(data.Repos) > 2000 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	hosts := map[string]string{"Siyuan": mirrorSite, "Zhiyuan": "https://mirrors.sjtug.sjtu.edu.cn", "FTP": "https://ftp.sjtu.edu.cn"}
	entries := map[string]Mirror{}
	for _, repo := range data.Repos {
		host := hosts[repo.Server]
		if host == "" || len(repo.Name) > 180 || !mirrorName.MatchString(repo.Name) || entries[repo.Name].Name != "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		item := Mirror{Name: repo.Name, Server: repo.Server, URL: host + "/" + repo.Name, Status: "状态未知"}
		// Follow the site's display order. An in-progress job can still
		// carry Result and LastFinished from an earlier successful sync.
		switch {
		case repo.State == "unavailable":
		case repo.State == "running" || repo.State == "stopping" || (repo.Idle != nil && !*repo.Idle):
			item.Status = "正在同步"
		case repo.State == "retrying":
			item.Status = "等待重试"
		case repo.State == "idle" && repo.Result != nil:
			if *repo.Result {
				item.Status = "同步成功"
			} else {
				item.Status = "同步失败"
			}
		}
		if !repo.LastFinished.IsZero() {
			item.LastSuccess = repo.LastFinished.In(shared.Shanghai).Format(time.RFC3339)
		}
		if !repo.LastAttemptFinished.IsZero() {
			item.LastAttempt = repo.LastAttemptFinished.In(shared.Shanghai).Format(time.RFC3339)
		}
		entries[item.Name] = item
	}
	out := &MirrorsPage{Items: []Mirror{}, Page: page, Note: "同步状态不代表当前可访问。仓库链接供浏览，配置请查使用帮助。"}
	doc, err := c.HTML(ctx, mirrorSite+"/docs")
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	helpCount := 0
	if err == nil {
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode || n.Data != "a" || !slices.Contains(strings.Fields(shared.Attr(n, "class")), "docs-link") {
				continue
			}
			name, link := shared.PublicField(shared.FirstClass(n, "docs-link-name")), shared.Attr(n, "href")
			if len(name) > 180 || !mirrorName.MatchString(name) || entries[name].HelpURL != "" {
				continue
			}
			if link == "/docs/"+name {
				link = mirrorSite + link
			} else if !mirrorExternalHelp.MatchString(link) {
				continue
			}
			item := entries[name]
			if item.Name == "" {
				item = Mirror{Name: name, Status: "无同步记录"}
			}
			item.HelpURL = link
			entries[name] = item
			helpCount++
		}
	}
	if helpCount == 0 {
		out.Note += " 本次未获取到使用帮助，仅列出同步目录。"
	}
	names := []string{}
	for name := range entries {
		if strings.Contains(shared.NormalizeSearch(name), filter) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	out.Total = len(names)
	const size = 15
	start := (page - 1) * size
	for i := start; i < min(start+size, out.Total); i++ {
		out.Items = append(out.Items, entries[names[i]])
	}
	if start+size < out.Total {
		out.NextPage = new(page + 1)
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(item Mirror) string {
		lines := []string{strings.TrimSpace(item.Name + "  " + item.Status + "  " + item.Server)}
		if item.LastSuccess != "" {
			lines = append(lines, "上次成功  "+shared.LocalTime(item.LastSuccess))
		}
		if item.LastAttempt != "" && item.LastAttempt != item.LastSuccess {
			lines = append(lines, "上次尝试结束  "+shared.LocalTime(item.LastAttempt))
		}
		if item.URL != "" {
			lines = append(lines, "仓库  "+item.URL)
		}
		if item.HelpURL != "" {
			lines = append(lines, "帮助  "+item.HelpURL)
		}
		return strings.Join(lines, "\n")
	})
	if len(out.Items) == 0 && out.Total > 0 {
		text = "页码超出范围，请查看前面的页码。"
	}
	return out, fmt.Sprintf("共 %d 项  %s\n%s\n%s", out.Total, out.Note, text, mirrorSite), nil
}
