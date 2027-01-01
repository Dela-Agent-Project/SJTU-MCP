package it

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const itSite = "https://net.sjtu.edu.cn"

var itTopics = []struct{ key, title, path, keywords string }{
	{"wifi", "无线网络", "wxwl", "wi-fi eduroam 无线网"},
	{"vpn", "交大VPN", "VPN", "校外访问"},
	{"ethernet", "有线网络", "xywjr", "宿舍 校园网"},
	{"ipv6", "IPv6", "IPv6", ""},
	{"account", "jAccount账号", "jaccountzh", "密码 身份 账户"},
	{"mail", "交大邮箱", "dzyj", "邮件 outlook"},
	{"drive", "交大云盘", "jBoxjdyp", "jbox pan 网盘"},
	{"app", "交我办", "jwbApp", ""},
	{"card", "校园一卡通", "xyykt", "校园卡"},
	{"code", "思源码", "sym", ""},
	{"meeting", "云视频会议", "ysphy", "腾讯会议"},
	{"software", "正版软件", "zbrj", ""},
	{"hpc", "高性能计算服务", "gxnjsfw", "超算"},
	{"cloud", "jCloud交大云", "jCloudjdy", ""},
	{"web", "域名和网站", "ym", ""},
	{"oauth", "jAccount接口", "jAccountjk", ""},
	{"sms", "网络短信", "wldx", ""},
}

var itArticlePath = regexp.MustCompile(`^\.\./info/([0-9]{1,8}/[0-9]{1,10})\.htm$`)
var itArticleID = regexp.MustCompile(`^([a-z0-9]{1,12})/[0-9]{1,8}/[0-9]{1,10}$`)

type ITGuidesQuery struct {
	Service string `json:"service,omitempty" jsonschema:"留空在本机查服务目录。传目录返回的 service（如 wifi、vpn、account、mail、drive、card、hpc）查该项的使用说明和常见问题。"`
	Query   string `json:"query,omitempty" jsonschema:"留空列出全部。选择服务前按服务名或别名筛选，选择后按栏目或文章标题筛选，如 eduroam 或 常见问题。不要传密码等个人信息。"`
}

type ITGuideReadQuery struct {
	ID string `json:"id" jsonschema:"list_sjtu_it_guides 返回的完整文章 id，包含服务标识和两段数字。"`
}

type ITGuide struct {
	Service string `json:"service"`
	Title   string `json:"title"`
	Section string `json:"section,omitempty"`
	ID      string `json:"id,omitempty"`
	URL     string `json:"url"`
	Updated string `json:"updated,omitempty"`
	Body    string `json:"body,omitempty"`
}

type ITGuideList struct {
	Items []ITGuide `json:"items"`
	URL   string    `json:"url"`
	Note  string    `json:"note"`
}

func (c *Client) ListITGuides(ctx context.Context, q ITGuidesQuery) (*ITGuideList, string, error) {
	filter := ""
	if q.Query != "" {
		s, err := shared.ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		filter = shared.NormalizeSearch(s)
	}
	out := &ITGuideList{Items: []ITGuide{}, Note: "选择服务后，用 service 查该项的使用说明和常见问题。"}
	for _, topic := range itTopics {
		target := itSite + "/xxfw/" + topic.path + ".htm"
		if q.Service == "" {
			if strings.Contains(shared.NormalizeSearch(topic.key+" "+topic.title+" "+topic.keywords), filter) {
				out.Items = append(out.Items, ITGuide{Service: topic.key, Title: topic.title, URL: target})
			}
			continue
		}
		if q.Service != topic.key {
			continue
		}
		out.URL = target
		out.Note = topic.title + "。只列当前栏目中的站内文章，服务介绍、外部文档和附件请看原页。"
		doc, err := c.HTML(ctx, target)
		if err != nil {
			return nil, "", err
		}
		if err := out.addGuides(doc, topic.key, topic.title, filter); err != nil {
			return nil, "", err
		}
		break
	}
	if q.Service == "" {
		out.URL = itSite + "/"
	} else if out.URL == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	text := shared.FormatRows(out.Items, nil, func(it ITGuide) string {
		if it.ID == "" {
			return it.Title + "  [service=" + it.Service + "]\n" + it.URL
		}
		return it.Section + " · " + it.Title + "  [" + it.ID + "]\n" + it.URL
	})
	return out, out.Note + "\n" + text + "\n" + out.URL, nil
}

func (out *ITGuideList) addGuides(doc *html.Node, service, name, filter string) error {
	title, top, content := shared.FirstTag(doc, "title"), shared.FirstClass(doc, "fu-top"), shared.FirstClass(doc, "fu-con")
	if title == nil || title.FirstChild == nil || !strings.HasPrefix(title.FirstChild.Data, name+"-") || top == nil || content == nil {
		return core.NewFailure(core.ErrResponse)
	}
	// Only match panels to visible tab labels. The VPN page still
	// contains additional legacy lists after the last labeled panel.
	var tabs []string
	for n := range top.Descendants() {
		if n.Type == html.ElementNode && n.Data == "li" {
			tabs = append(tabs, shared.PublicField(n))
		}
	}
	if len(tabs) < 2 || len(tabs) > 3 || (tabs[0] != "服务介绍" && tabs[0] != "概述") {
		return core.NewFailure(core.ErrResponse)
	}
	seen := map[string]bool{}
	panel := 0
	for n := range content.ChildNodes() {
		if panel == len(tabs) {
			break
		}
		if n.Type != html.ElementNode || !slices.Contains(strings.Fields(shared.Attr(n, "class")), "fu-one") {
			continue
		}
		section := tabs[panel]
		panel++
		if panel == 1 {
			continue
		}
		if section != "使用说明" && section != "常见问题" && !(service == "ipv6" && section == "服务介绍") {
			return core.NewFailure(core.ErrResponse)
		}
		list := shared.FirstClass(n, "data-list")
		if list == nil {
			return core.NewFailure(core.ErrResponse)
		}
		for a := range list.Descendants() {
			if a.Type != html.ElementNode || a.Data != "a" {
				continue
			}
			match := itArticlePath.FindStringSubmatch(shared.Attr(a, "href"))
			if match == nil || seen[match[1]] {
				continue
			}
			label := shared.PublicField(a)
			if label == "" || len(seen) >= 100 {
				return core.NewFailure(core.ErrResponse)
			}
			seen[match[1]] = true
			if strings.Contains(shared.NormalizeSearch(section+" "+label), filter) {
				out.Items = append(out.Items, ITGuide{Service: service, Section: section, Title: label, ID: service + "/" + match[1], URL: itSite + "/info/" + match[1] + ".htm"})
			}
		}
	}
	if panel != len(tabs) || (len(seen) == 0 && service != "sms") {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

func (c *Client) ReadITGuide(ctx context.Context, q ITGuideReadQuery) (*ITGuide, string, error) {
	m := itArticleID.FindStringSubmatch(q.ID)
	if m == nil {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	guides, _, err := c.ListITGuides(ctx, ITGuidesQuery{Service: m[1]})
	if err != nil {
		return nil, "", err
	}
	i := slices.IndexFunc(guides.Items, func(row ITGuide) bool { return row.ID == q.ID })
	if i < 0 {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	item := guides.Items[i]
	doc, err := c.HTML(ctx, item.URL)
	if err != nil {
		return nil, "", err
	}
	title := shared.PublicField(shared.FirstClass(doc, "view-title"))
	if title == "" || shared.NormalizeSearch(title) != shared.NormalizeSearch(item.Title) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	item.Updated = strings.TrimSpace(strings.TrimPrefix(shared.PublicField(shared.FirstClass(doc, "view-info")), "更新日期："))
	body := shared.FirstClass(doc, "v_news_content")
	if body == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	item.Body = shared.PlainTextNode(body, 6000)
	if item.Body == "" {
		item.Body = "此页没有可提取的文字，请查看原文。"
	}
	text := item.Title + "\n" + item.Updated + "\n" + item.Body + "\n" + item.URL
	return &item, text, nil
}
