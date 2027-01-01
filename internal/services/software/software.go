package software

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const softwareSite = "https://software.sjtu.edu.cn"

var softwareID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}/[A-Za-z0-9_-]{1,64}$`)
var systemLabel = regexp.MustCompile(`^[a-zA-Z0-9 .()、，,。/]{1,90}$`)
var versionLabel = regexp.MustCompile(`^[a-zA-Z0-9 .()版]{1,40}$`)
var softwareRestrictedText = regexp.MustCompile(`(?i)(?:https?://|ftp://|www\.|激活码|授权码|提取码|密钥|序列号|产品密匙|product key|[a-z0-9]{5}(?:-[a-z0-9]{5}){4})`)

type SoftwareQuery struct {
	Query string `json:"query,omitempty" jsonschema:"按软件名、分类或简介在本机筛选，如 MATLAB、办公软件、科学计算。"`
}

type SoftwareDetailQuery struct {
	ID string `json:"id" jsonschema:"从 list_sjtu_software 选择的完整 id，区分大小写。"`
}

type CampusSoftware struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Category   string   `json:"category"`
	Summary    string   `json:"summary,omitempty"`
	URL        string   `json:"url"`
	Systems    string   `json:"systems,omitempty"`
	Version    string   `json:"listedVersion,omitempty"`
	Activation []string `json:"activationReferences,omitempty"`
	Sections   []string `json:"sections,omitempty"`
}

type SoftwareList struct {
	URL   string           `json:"url"`
	Items []CampusSoftware `json:"items"`
}

func (c *Client) ListSoftware(ctx context.Context, q SoftwareQuery) (*SoftwareList, string, error) {
	var filter string
	if q.Query != "" {
		s, err := shared.ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		filter = shared.NormalizeSearch(s)
	}
	out := &SoftwareList{URL: softwareSite + "/List/rjlb", Items: []CampusSoftware{}}
	doc, err := c.HTML(ctx, out.URL)
	if err != nil {
		return nil, "", err
	}
	seen := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || !slices.Contains(strings.Fields(shared.Attr(n, "class")), "all-li") {
			continue
		}
		a := shared.FirstTag(n, "a")
		if a == nil {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		path := shared.Attr(a, "href")
		id, ok := strings.CutPrefix(path, "/List/")
		item := CampusSoftware{ID: id, URL: softwareSite + path, Name: shared.PublicField(shared.FirstTag(a, "h4")), Category: shared.PublicField(shared.FirstTag(a, "span")), Summary: shared.PublicField(shared.FirstTag(a, "p"))}
		if !ok || !softwareID.MatchString(id) || seen[id] || item.Name == "" || item.Category == "" || len(seen) >= 100 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[id] = true
		if softwareRestrictedText.MatchString(shared.NormalizeSearch(item.Summary)) {
			item.Summary = ""
		}
		if strings.Contains(shared.NormalizeSearch(item.Name+" "+item.Category+" "+item.Summary), filter) {
			out.Items = append(out.Items, item)
		}
	}
	if len(seen) == 0 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	text := shared.FormatRows(out.Items, nil, func(it CampusSoftware) string {
		return fmt.Sprintf("%s · %s  [%s]\n%s\n%s", it.Category, it.Name, it.ID, it.Summary, it.URL)
	})
	return out, text + "\n目录收录不代表个人拥有许可，请在授权中心核对使用条件。\n" + out.URL, nil
}

func (c *Client) SoftwareDetail(ctx context.Context, q SoftwareDetailQuery) (*CampusSoftware, string, error) {
	if !softwareID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	list, _, err := c.ListSoftware(ctx, SoftwareQuery{})
	if err != nil {
		return nil, "", err
	}
	i := slices.IndexFunc(list.Items, func(row CampusSoftware) bool { return row.ID == q.ID })
	if i < 0 {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	item := list.Items[i]
	doc, err := c.HTML(ctx, item.URL)
	if err != nil {
		return nil, "", err
	}
	if shared.PublicField(shared.FirstTag(shared.FirstClass(doc, "ruan-tt"), "h4")) != item.Name {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	for box := range doc.Descendants() {
		if box.Type != html.ElementNode || !slices.Contains(strings.Fields(shared.Attr(box, "class")), "re-top") {
			continue
		}
		heading := shared.PublicField(shared.FirstTag(box, "h4"))
		switch heading {
		case "软件版本", "注意事项", "如何安装", "如何激活", "使用说明", "常见问题", "教学小视频", "软件下载":
			if !slices.Contains(item.Sections, heading) {
				item.Sections = append(item.Sections, heading)
			}
		}
		if heading != "注意事项" {
			continue
		}
		// Only extract labeled metadata. The rest may include download
		// links, activation codes and instructions for changing the system.
		for _, line := range strings.Split(shared.PlainTextNode(shared.FirstClass(box.Parent, "rj-con"), 4096), "\n") {
			key, value, ok := strings.Cut(strings.ReplaceAll(line, "：", ":"), ":")
			key = strings.TrimSpace(key)
			value = strings.TrimSpace(value)
			if !ok || value == "" || len(value) > 300 {
				continue
			}
			switch key {
			case "支持系统":
				if systemLabel.MatchString(value) && !strings.Contains(value, "//") {
					item.Systems = value
				}
			case "最新版本", "版本":
				if versionLabel.MatchString(value) && strings.ContainsAny(value, "0123456789") && (key == "最新版本" || item.Version == "") {
					item.Version = value
				}
			case "激活方式", "授权方式":
				for _, tag := range []string{"jAccount", "交大邮箱", "校园网", "VPN", "企业账号", "激活码"} {
					if strings.Contains(value, tag) && !slices.Contains(item.Activation, tag) {
						item.Activation = append(item.Activation, tag)
					}
				}
			}
		}
	}
	if len(item.Sections) == 0 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	lines := []string{item.Category + " · " + item.Name}
	if item.Version != "" {
		lines = append(lines, "页面标注版本  "+item.Version)
	}
	if item.Systems != "" {
		lines = append(lines, "支持系统  "+item.Systems)
	}
	if len(item.Activation) > 0 {
		lines = append(lines, "授权说明提及  "+strings.Join(item.Activation, "、"))
	}
	lines = append(lines, "可查栏目  "+strings.Join(item.Sections, "、"), "未标出的条件请看原页。实际授权、可用版本和使用范围以校方说明为准。", item.URL)
	return &item, strings.Join(lines, "\n"), nil
}
