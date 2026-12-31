package services

import "strings"

// DirectoryEntry represents one public SJTU campus web service entry.
type DirectoryEntry struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type directoryRecord struct {
	name     string
	url      string
	keywords string
}

var campusDirectory = []directoryRecord{
	{
		name:     "教学信息服务网",
		url:      "https://i.sjtu.edu.cn/",
		keywords: "选课 课表 考试 成绩 教务 上课 地点 时间表 timetable schedule grades exams",
	},
	{
		name:     "Canvas 在线教学平台",
		url:      "https://oc.sjtu.edu.cn/",
		keywords: "课程 作业 课件 assignments courses",
	},
	{
		name:     "交大课程视频",
		url:      "https://v.sjtu.edu.cn/",
		keywords: "课堂录像 回放 录播 课程回放 video lectures recordings",
	},
	{
		name:     "教务处",
		url:      "https://jwc.sjtu.edu.cn/",
		keywords: "校历 教学通知 academic calendar",
	},
	{
		name:     "交我办",
		url:      "https://my.sjtu.edu.cn/",
		keywords: "办事大厅 校园服务 my sjtu portal",
	},
	{
		name:     "图书馆",
		url:      "https://www.lib.sjtu.edu.cn/",
		keywords: "借书 馆藏 文献 数据库 library books",
	},
	{
		name:     "交大邮箱",
		url:      "https://mail.sjtu.edu.cn/",
		keywords: "邮件 交大邮箱 email webmail outlook",
	},
	{
		name:     "交大云盘",
		url:      "https://pan.sjtu.edu.cn/",
		keywords: "网盘 文件共享 cloud drive",
	},
	{
		name:     "网络信息中心",
		url:      "https://net.sjtu.edu.cn/",
		keywords: "校园网 网络服务 VPN WiFi",
	},
	{
		name:     "水源社区",
		url:      "https://shuiyuan.sjtu.edu.cn/",
		keywords: "论坛 讨论区 forum",
	},
	{
		name:     "选课社区",
		url:      "https://course.sjtu.plus/",
		keywords: "jcourse 点评 评教 课程评价 教师",
	},
}

// SearchDirectory searches the local SJTU campus URL catalog using NFKC multi-term matching.
func SearchDirectory(query string) []DirectoryEntry {
	terms := strings.Fields(NormalizeSearch(query))
	out := make([]DirectoryEntry, 0, len(campusDirectory))
	for _, item := range campusDirectory {
		haystack := NormalizeSearch(item.name + " " + item.url + " " + item.keywords)
		matched := true
		for _, term := range terms {
			if !strings.Contains(haystack, term) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, DirectoryEntry{Name: item.name, URL: item.url})
		}
	}
	return out
}

// FormatDirectory formats search results for CLI and MCP text output.
func FormatDirectory(items []DirectoryEntry) string {
	if len(items) == 0 {
		return "未找到匹配的服务。留空关键词可查看全部入口。"
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, item.Name+"  "+item.URL)
	}
	return strings.Join(lines, "\n")
}
