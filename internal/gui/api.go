package gui

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/mod/semver"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/agents"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/webview"
)

const (
	// RepoURL points to the public source repository.
	RepoURL = "https://github.com/Dela-Agent-Project/SJTU-MCP"
	// WebsiteURL points to the official sjtu-mcp website hosted on Cloudflare Workers.
	WebsiteURL = "https://sjtumcp.changyo.me"
	// DelaURL points to the official Dela website featured in Acknowledgements.
	DelaURL = "https://dela.changyo.me"
	// UpdateManifestURL points to the latest release manifest stored in Cloudflare R2.
	UpdateManifestURL = "https://sjtumcp.changyo.me/download/sjtumcp/latest.json"
)

var updateManifestURL = UpdateManifestURL

type releaseAsset struct {
	File   string `json:"file"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type releaseManifest struct {
	Version     string                  `json:"version"`
	Tag         string                  `json:"tag"`
	PublishedAt string                  `json:"publishedAt"`
	Notes       string                  `json:"notes"`
	Assets      map[string]releaseAsset `json:"assets"`
}

// UpdateInfo reports the result of checking for application updates.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	Available      bool   `json:"available"`
	Configured     bool   `json:"configured"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	Message        string `json:"message"`
}

// LoginProgressEvent streams teaching WebView login updates to the frontend.
type LoginProgressEvent struct {
	Service  string `json:"service"`
	Message  string `json:"message"`
	Checking bool   `json:"checking"`
}

var loginProgressEvent = mygo.NewEvent[LoginProgressEvent]("sjtu:login-progress")

const defaultZoom = 1.25

var zoomLevels = []float64{1, 1.1, 1.15, 1.2, defaultZoom, 1.5}

// ToolMeta pairs the registered MCP name with a short description for the desktop UI.
type ToolMeta struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ServiceMeta describes one campus service card and onboarding details for the GUI.
type ServiceMeta struct {
	ID      core.Service `json:"id"`
	Group   string       `json:"group,omitempty"`
	Name    string       `json:"name"`
	Tags    string       `json:"tags"`
	Summary string       `json:"summary"`
	Tools   []ToolMeta   `json:"tools"`
}

// AppMeta contains static metadata and config snippet for initial GUI hydration.
type AppMeta struct {
	Name           string        `json:"name"`
	Version        string        `json:"version"`
	OS             string        `json:"os"`
	Arch           string        `json:"arch"`
	RepoURL        string        `json:"repoUrl"`
	WebsiteURL     string        `json:"websiteUrl"`
	DelaURL        string        `json:"delaUrl"`
	InitialTab     string        `json:"initialTab"`
	DefaultZoom    float64       `json:"defaultZoom"`
	ZoomLevels     []float64     `json:"zoomLevels"`
	Command        string        `json:"command"`
	Args           []string      `json:"args"`
	ConfigSnippet  string        `json:"configSnippet"`
	InstallWarning string        `json:"installWarning,omitempty"`
	DataHome       string        `json:"dataHome"`
	Services       []ServiceMeta `json:"services"`
	PublicServices []ServiceMeta `json:"publicServices"`
}

// ShuiyuanStartResult returns the freshly generated one-time authorization URL.
type ShuiyuanStartResult struct {
	AuthURL string `json:"authUrl"`
}

// ImportOutcome reports the non-destructive import result for one Agent client.
type ImportOutcome struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	Result string `json:"result"`
	OK     bool   `json:"ok"`
	Notice string `json:"notice,omitempty"`
}

// API exposes Go backend capabilities to the embedded MyGO frontend via mygo.Bind.
type API struct {
	svc        *services.Client
	initialTab string

	mu            sync.Mutex
	shuiyuanState *services.ShuiyuanChallenge
}

func NewAPI(svc *services.Client, initialTab string) *API {
	if initialTab == "" {
		initialTab = "services"
	}
	return &API{svc: svc, initialTab: initialTab}
}

func (a *API) Meta() AppMeta {
	spec := a.svc.Store.ServerCommand()
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"sjtu": spec,
		},
	}
	pretty, _ := json.MarshalIndent(cfg, "", "  ")
	if spec.Command == "" {
		pretty = nil
	}
	dataHome, _ := a.svc.Store.DataHome()
	return AppMeta{
		Name:           core.DisplayName,
		Version:        core.Version,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		RepoURL:        RepoURL,
		WebsiteURL:     WebsiteURL,
		DelaURL:        DelaURL,
		InitialTab:     a.initialTab,
		DefaultZoom:    defaultZoom,
		ZoomLevels:     zoomLevels,
		Command:        spec.Command,
		Args:           spec.Args,
		ConfigSnippet:  string(pretty),
		InstallWarning: a.svc.Store.InstallWarning,
		DataHome:       dataHome,
		PublicServices: []ServiceMeta{
			{
				ID:    "jwc",
				Group: "教学与资讯",
				Name:  "教务处",
				Tags:  "上课时间 · 校历与调课 · 教学通知与指南",
				Tools: []ToolMeta{
					{Name: "get_sjtu_class_times", Description: "查看各节次起止时间和晚上三节连上安排。"},
					{Name: "get_sjtu_teaching_week", Description: "查两个学年的教学周、考试期、假期和调课通知。"},
					{Name: "list_jwc_notices", Description: "按栏目和标题查看公开通知、指南或历年校历。"},
					{Name: "read_jwc_notice", Description: "阅读教务处正文，查看原文与附件链接。"},
				},
			},
			{
				ID:    "curriculum",
				Group: "教学与资讯",
				Name:  "公开培养计划",
				Tags:  "主修与辅修 · 模块与学分 · 课程与候选项",
				Tools: []ToolMeta{
					{Name: "list_sjtu_curricula", Description: "按专业、学院、专业代码与入学年级查主修培养计划和学分要求。"},
					{Name: "get_sjtu_curriculum", Description: "查看各层级的最低学分、修读备注和关联课程组。"},
					{Name: "list_sjtu_curriculum_courses", Description: "查计划所列课程与建议修读学期，单独筛选课程组候选项。"},
					{Name: "list_sjtu_minors", Description: "按适用年级、专业名或代码查辅修目录与可查年级。"},
					{Name: "get_sjtu_minor_curriculum", Description: "按年级与辅修代码查课程分组、学分要求与课程性质。"},
				},
			},
			{
				ID:    "graduate",
				Group: "教学与资讯",
				Name:  "研究生院",
				Tags:  "培养通知 · 学位学科 · 办事表格",
				Tools: []ToolMeta{
					{Name: "list_sjtu_graduate_notices", Description: "从研究生院六个栏目查询站内公告。"},
					{Name: "read_sjtu_graduate_notice", Description: "查公告正文、原文和附件链接。个人考试另查。"},
					{Name: "search_sjtu_graduate_forms", Description: "查缓考、培养计划、答辩等表格，返回研究生院下载中心的文件链接。"},
				},
			},
			{
				ID:    "templates",
				Group: "教学与资讯",
				Name:  "交大模板",
				Tags:  "通用 PPT 与 Word · 毕设 · 学位论文",
				Tools: []ToolMeta{
					{Name: "search_sjtu_templates", Description: "查校方公布的常用模板和写作资料，另列 SJTUG 社区 LaTeX 示例。"},
				},
			},
			{
				ID:    "lectures",
				Group: "教学与资讯",
				Name:  "学术讲座",
				Tags:  "讲座日程 · 主讲人 · 地点与介绍",
				Tools: []ToolMeta{
					{Name: "list_sjtu_lectures", Description: "按日期、主讲人、地点或主题筛选新闻学术网当页讲座。"},
					{Name: "read_sjtu_lecture", Description: "查看开讲时间、地点、主办单位和讲座介绍。"},
				},
			},
			{
				ID:    "news",
				Group: "教学与资讯",
				Name:  "新闻与通告",
				Tags:  "综合新闻 · 交大要闻 · 探索发现 · 学校通告",
				Tools: []ToolMeta{
					{Name: "list_sjtu_news", Description: "按栏目浏览新闻与学校通告，可筛选当页标题。"},
					{Name: "read_sjtu_news", Description: "根据列表编号阅读纯文本正文，保留原文链接。"},
				},
			},
			{
				ID:    "career",
				Group: "就业与实习",
				Name:  "交大就业网",
				Tags:  "招聘与实习 · 岗位要求 · 宣讲会与双选会",
				Tools: []ToolMeta{
					{Name: "search_sjtu_job_postings", Description: "在交大就业网搜索招聘、实习公告，核对发布日期和截止日。"},
					{Name: "get_sjtu_job_posting", Description: "按公告编号查岗位地点、工作类型、学历和专业要求。"},
					{Name: "list_sjtu_career_events", Description: "查看宣讲会、双选会的时间、地点与原文，支持按举办日期查宣讲会。"},
				},
			},
			{
				ID:    "library",
				Group: "学习空间",
				Name:  "图书馆",
				Tags:  "开放时段 · 人数与通知 · 数据库",
				Tools: []ToolMeta{
					{Name: "search_sjtu_library_databases", Description: "按学科与文献类型找电子数据库和馆方详情页。"},
					{Name: "get_sjtu_library_hours", Description: "查看常规开放时段和考试季说明。"},
					{Name: "search_sjtu_library_notices", Description: "按关键词查节假日安排、临时调整与图书馆新闻。"},
					{Name: "get_sjtu_library_counts", Description: "查看馆方发布的人数快照及统计时间，过期时提示。"},
				},
			},
			{
				ID:    "study",
				Group: "学习空间",
				Name:  "自习教室",
				Tags:  "教学楼 · 教室号 · 上报人数",
				Tools: []ToolMeta{
					{Name: "list_sjtu_study_rooms", Description: "按楼名或房间号筛选自习教室。人数没有统计时间，空座请现场核对。"},
				},
			},
			{
				ID:    "dining",
				Group: "餐饮、运动与出行",
				Name:  "校园餐饮",
				Tags:  "楼层与档口 · 分区餐次 · 就餐指数",
				Tools: []ToolMeta{
					{Name: "list_sjtu_canteens", Description: "按校区或名称查交大生活列出的餐厅。"},
					{Name: "get_sjtu_dining_index", Description: "查供餐餐次、就餐指数及统计时间，过期时不显示指数。"},
					{Name: "search_sjtu_dining_guide", Description: "在后勤指南里查各食堂的楼层、档口和常规时段，附指南发布日期。"},
				},
			},
			{
				ID:    "sports",
				Group: "餐饮、运动与出行",
				Name:  "体育场馆",
				Tags:  "项目筛选 · 场馆目录 · 常规时段",
				Tools: []ToolMeta{
					{Name: "list_sjtu_sports_types", Description: "查看各校区体育场馆平台提供的项目名称。"},
					{Name: "list_sjtu_sports_venues", Description: "查个人和专场活动目录、常规时段。余场需另查。"},
				},
			},
			{
				ID:    "bus",
				Group: "餐饮、运动与出行",
				Name:  "校园交通",
				Tags:  "巴士站点 · 通勤时刻 · 班车指南",
				Tools: []ToolMeta{
					{Name: "list_sjtu_bus_stops", Description: "按方向和站名查闵行校园巴士站点与站序。"},
					{Name: "get_sjtu_bus_timetable", Description: "核对执行日期，查看站点计划时刻。"},
					{Name: "get_sjtu_commute_timetable", Description: "查徐汇与闵行间的通勤表及校方当日参考表。"},
					{Name: "get_sjtu_shuttle_guide", Description: "查校区班车乘车说明和后勤时刻表原图。"},
				},
			},
			{
				ID:    "logistics",
				Group: "餐饮、运动与出行",
				Name:  "后勤通知",
				Tags:  "巴士调整 · 通勤班车 · 假期服务",
				Tools: []ToolMeta{
					{Name: "search_sjtu_logistics_notices", Description: "在后勤中心按标题搜索，按当页的发布日期筛选公开通知，返回原文链接。"},
				},
			},
			{
				ID:    "gates",
				Group: "餐饮、运动与出行",
				Name:  "校门通行",
				Tags:  "校门地址 · 开放时段 · 车辆限制",
				Tools: []ToolMeta{
					{Name: "list_sjtu_gates", Description: "按校区、门名或地址查通行安排和校方限制说明。"},
				},
			},
			{
				ID:    "map",
				Group: "餐饮、运动与出行",
				Name:  "校园地图",
				Tags:  "校区 · 教学楼 · 食堂 · 校门",
				Tools: []ToolMeta{
					{Name: "search_sjtu_places", Description: "按校区搜索公开地点和设施。关键词会发给交大电子地图。"},
					{Name: "get_sjtu_place", Description: "按编号查看地址、常规开放时段或简介。临时变动请核对通知。"},
				},
			},
			{
				ID:    "software",
				Group: "软件与网络",
				Name:  "正版软件",
				Tags:  "软件目录 · 支持系统 · 授权说明",
				Tools: []ToolMeta{
					{Name: "list_sjtu_software", Description: "按分类、名称和简介查校方正版软件目录。"},
					{Name: "get_sjtu_software", Description: "查看页面标注的系统、版本、授权关键词和帮助栏目。"},
				},
			},
			{
				ID:    "mirrors",
				Group: "软件与网络",
				Name:  "开源镜像",
				Tags:  "镜像目录 · 同步状态 · 使用帮助",
				Tools: []ToolMeta{
					{Name: "search_sjtu_mirrors", Description: "查镜像上次成功时间和配置帮助链接，不修改软件源。"},
				},
			},
			{
				ID:    "it",
				Group: "软件与网络",
				Name:  "网络信息中心",
				Tags:  "账号与邮箱 · 校园网 · 信息服务指南",
				Tools: []ToolMeta{
					{Name: "list_sjtu_it_guides", Description: "选服务后查当前使用说明和常见问题。"},
					{Name: "read_sjtu_it_guide", Description: "阅读站内指南、更新时间和原文链接。图片和附件请看原页。"},
				},
			},
			{
				ID:    "hpc",
				Group: "软件与网络",
				Name:  "交我算",
				Tags:  "超算入门 · 计算作业 · 编程与软件",
				Tools: []ToolMeta{
					{Name: "search_sjtu_hpc_docs", Description: "按栏目、篇名和小节查超算平台手册与常见问题。"},
				},
			},
			{
				ID:    "guides",
				Group: "学生社区",
				Name:  "课程笔记与校园经验",
				Tags:  "课程笔记 · SJTU Wiki · 交大生存手册",
				Tools: []ToolMeta{
					{Name: "search_sjtu_course_notes", Description: "按学科、课程号或名称离线查学生公开分享的往年笔记。"},
					{Name: "search_sjtu_student_guides", Description: "搜索学生编写的章节和原文链接。现行政策请以学校通知为准。"},
				},
			},
		},
		Services: []ServiceMeta{
			{
				ID:      core.ServiceTeaching,
				Name:    core.ServiceNames[core.ServiceTeaching],
				Tags:    "课表 · 考试 · 成绩与学业 · 开课信息",
				Summary: "用独立窗口登录 jAccount，查询课表、考试、成绩、修业进度和开课信息，下载培养方案原件。",
				Tools: []ToolMeta{
					{Name: "get_sjtu_timetable", Description: "按学期、教学周、星期或日期查询本科课表。按日期查时另列已知放假通知和调课参考。"},
					{Name: "list_sjtu_free_periods", Description: "查看未排课的连续节次。已知调课日取当天和参考课表的共同空档。"},
					{Name: "export_sjtu_timetable_calendar", Description: "确认后在本机保存本周、指定周或整学期的明文 .ics 课表。"},
					{Name: "exam_schedule", Description: "查询当前或指定学期已公布的考试时间、校区、考场和考核方式。"},
					{Name: "export_sjtu_exam_calendar", Description: "经确认，在本机明文保存指定学期的考试日历。时间待定的考试单独计数。"},
					{Name: "grades", Description: "查看本人成绩、学分及绩点，支持按学期筛选。"},
					{Name: "grade_details", Description: "查询一门课的总评和各项成绩。"},
					{Name: "gpa", Description: "按学校统计规则查询 GPA、学积分、排名和计入的课程。"},
					{Name: "study_progress", Description: "查看各修业模块的学分要求、已获学分和课程修读状态。"},
					{Name: "training_plan", Description: "按入学年份和专业或课程查询培养计划，可筛选建议修读学期。"},
					{Name: "program_plans", Description: "查询各专业培养方案、最低学分要求和可下载的原件。"},
					{Name: "download_plan", Description: "下载指定培养方案的 PDF 或 DOCX 原件到本机下载目录，不覆盖已有文件。"},
					{Name: "course_equivalences", Description: "按课程名或代码查询学校公布的课程替代关系和启用状态。"},
					{Name: "offerings", Description: "按学期、课程、院系、年级或教学班查询官方开课信息。"},
					{Name: "syllabi", Description: "按学期和课程名称或代码搜索教学大纲，查看负责人。"},
					{Name: "syllabus", Description: "查看课程简介、考核方式、章节内容和教材。"},
					{Name: "teaching_progress", Description: "按课程代码、教师、教学班或教学周查看教学进度记录。"},
				},
			},
			{
				ID:      core.ServiceCanvas,
				Name:    core.ServiceNames[core.ServiceCanvas],
				Tags:    "章节与页面 · 作业截止 · 测验 · 课件",
				Summary: "查课程大纲、考核设置、作业、测验和课件链接。个人访问令牌加密保存在本机。",
				Tools: []ToolMeta{
					{Name: "list_canvas_courses", Description: "查看可访问的课程，按课程名、课程代码或学期筛选。"},
					{Name: "get_canvas_syllabus", Description: "阅读课程大纲文字，图片和附件请看原页。"},
					{Name: "list_canvas_assignment_groups", Description: "核对分组、舍弃规则及已启用的权重。最终考核方式以课程大纲为准。"},
					{Name: "list_canvas_deadlines", Description: "按上海日期逐课查截止时间和提交状态，单列未查到的课程。"},
					{Name: "export_canvas_deadline_calendar", Description: "确认后把有截止时间的作业导出到本机明文 .ics 文件。"},
					{Name: "list_canvas_missing_assignments", Description: "看 Canvas 标记的缺交作业，可筛选仍允许提交的项目。"},
					{Name: "list_canvas_assignments", Description: "查看课程作业、要求、截止时间和自己的提交状态。"},
					{Name: "list_canvas_assignment_grades", Description: "仅在你要求查分时，列出指定课程已向你公布的作业分数和等级。"},
					{Name: "list_canvas_quizzes", Description: "查经典测验安排、限时与尝试次数设置。不进入答题或读取试题。"},
					{Name: "list_canvas_announcements", Description: "查看课程公告的标题、发布时间和正文。"},
					{Name: "list_canvas_recent_announcements", Description: "按时间查看多门课程近期的公告标题，单列未查到的课程编号。"},
					{Name: "list_canvas_discussions", Description: "列出主题、回复数与本人未读状态。不读取回复内容。"},
					{Name: "list_canvas_folders", Description: "查看课程文件夹路径、父目录编号、直接子目录和文件计数。"},
					{Name: "list_canvas_files", Description: "按名称或所在文件夹查课件，获取对应的 Canvas 页面链接。"},
					{Name: "list_canvas_modules", Description: "按教师编排查看章节顺序和本人学习状态。"},
					{Name: "list_canvas_module_items", Description: "按章节查文件、作业、讨论和页面。"},
					{Name: "list_canvas_pages", Description: "按标题查课程页面目录和页面短名。"},
					{Name: "read_canvas_page", Description: "确认后读指定页面正文，Canvas 可能记为已查看并更新章节进度。"},
				},
			},
			{
				ID:      core.ServiceJCourse,
				Name:    core.ServiceNames[core.ServiceJCourse],
				Tags:    "课程评分 · 教师 · 同学点评",
				Summary: "查询选课社区的课程评分分布、开课学期与同学评价，API Key 加密保存在本机。",
				Tools: []ToolMeta{
					{Name: "list_my_jcourse_courses", Description: "单独查看本人的社区选课记录、关注或忽略清单。"},
					{Name: "list_jcourse_filters", Description: "查看课程、教师和单门课点评的筛选项及数量。"},
					{Name: "search_jcourse_courses", Description: "按主讲教师、课程名、学分和授课语言等条件筛课，可按综合分或点评条数排序。"},
					{Name: "get_jcourse_course", Description: "查看课程学分、开课学期、评分分布和同代码课程。"},
					{Name: "list_jcourse_hot_courses", Description: "查看周榜或月榜，分别展示社区活跃分、课程评分和点评条数。"},
					{Name: "get_jcourse_review_trend", Description: "查看各学期的平均星级和评价条数。"},
					{Name: "list_jcourse_reviews", Description: "按学期、星级和关键词查看同学对一门课的点评。"},
					{Name: "search_jcourse_reviews", Description: "搜全站可见点评，或只看本人已关注课程的点评。"},
					{Name: "get_jcourse_review", Description: "用点评编号阅读一条长评，隐藏作者编号和个人投票。"},
					{Name: "search_jcourse_teachers", Description: "按姓名、职称和院系查找教师。"},
				},
			},
			{
				ID:      core.ServiceShuiyuan,
				Name:    core.ServiceNames[core.ServiceShuiyuan],
				Tags:    "分类 · 主题 · 搜索 · 读帖",
				Summary: "仅申请只读访问权限，供 AI 助手检索与阅读公开主题；非官方客户端须先取得社区许可。",
				Tools: []ToolMeta{
					{Name: "list_shuiyuan_categories", Description: "列出当前账号可以访问的水源社区分类。"},
					{Name: "list_shuiyuan_topics", Description: "查看最新主题，也可以按分类筛选。"},
					{Name: "search_shuiyuan_topics", Description: "按关键词搜索社区主题，查看相关内容摘要。"},
					{Name: "read_shuiyuan_topic", Description: "阅读指定主题的正文和回复，支持分页查看。"},
				},
			},
			{
				ID:      core.ServiceMail,
				Name:    core.ServiceNames[core.ServiceMail],
				Tags:    "计数 · 查信 · 读正文 · 下载附件",
				Summary: "通过加密只读 IMAP 在线查信、读信与下载附件，不改变已读状态，不建本地邮件库。",
				Tools: []ToolMeta{
					{Name: "list_sjtu_mail_folders", Description: "查看邮箱文件夹及各文件夹的邮件数量。"},
					{Name: "count_sjtu_mail", Description: "按未读、星标、发件人或收件日期等条件统计，只返回邮件数量。"},
					{Name: "search_sjtu_mail", Description: "搜索指定文件夹的邮件，支持未读与星标筛选，查看主题、发件人、日期和附件清单。"},
					{Name: "read_sjtu_mail", Description: "阅读邮件正文和附件信息，保留邮件原有的已读状态。"},
					{Name: "download_sjtu_mail_attachment", Description: "将指定附件下载到本机，单个文件最大为 50 MiB，不覆盖已有文件。"},
				},
			},
		},
	}
}

func (a *API) CheckAll(ctx context.Context) services.StatusSummary {
	return a.svc.CheckAllServices(ctx)
}

func (a *API) CheckOne(ctx context.Context, service string) (services.ServiceState, error) {
	id, ok := core.ParseService(service)
	if !ok {
		return services.ServiceState{}, core.NewFailure(core.ErrUsage)
	}
	return a.svc.CheckService(ctx, id), nil
}

func (a *API) LoginTeaching(ctx context.Context) (services.ServiceState, error) {
	caller := mygo.CallerWindow(ctx)
	err := webview.LoginTeachingInApp(ctx, a.svc, func(msg string, checking bool) {
		if caller != nil {
			_ = loginProgressEvent.Emit(caller, LoginProgressEvent{
				Service:  string(core.ServiceTeaching),
				Message:  msg,
				Checking: checking,
			})
		}
	})
	if err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: core.ServiceTeaching, State: "connected", Message: "已连接"}, nil
}

func (a *API) LoginToken(ctx context.Context, service, token string) (services.ServiceState, error) {
	id, ok := core.ParseService(service)
	if !ok || (id != core.ServiceCanvas && id != core.ServiceJCourse) {
		return services.ServiceState{}, core.NewFailure(core.ErrUsage)
	}
	if err := a.svc.LoginToken(ctx, id, token); err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: id, State: "connected", Message: "已连接"}, nil
}

func (a *API) StartShuiyuanAuth() (ShuiyuanStartResult, error) {
	ch, err := services.NewShuiyuanAuthorization()
	if err != nil {
		return ShuiyuanStartResult{}, core.SafeFailure(err)
	}
	a.mu.Lock()
	a.shuiyuanState = ch
	a.mu.Unlock()
	go func(target string) { _ = mygo.Shell.OpenExternal(target) }(ch.URL)
	return ShuiyuanStartResult{AuthURL: ch.URL}, nil
}

func (a *API) CompleteShuiyuanAuth(ctx context.Context, ciphertext string) (services.ServiceState, error) {
	a.mu.Lock()
	ch := a.shuiyuanState
	a.mu.Unlock()
	if ch == nil {
		return services.ServiceState{}, core.NewFailure(core.ErrAuthorization)
	}
	if err := a.svc.LoginShuiyuan(ctx, ch, ciphertext); err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	a.mu.Lock()
	if a.shuiyuanState == ch {
		a.shuiyuanState = nil
	}
	a.mu.Unlock()
	return services.ServiceState{ID: core.ServiceShuiyuan, State: "connected", Message: "已连接"}, nil
}

func (a *API) LoginMail(ctx context.Context, address, password string) (services.ServiceState, error) {
	if err := a.svc.LoginMail(ctx, address, password); err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: core.ServiceMail, State: "connected", Message: "已连接"}, nil
}

func (a *API) Logout(ctx context.Context, service string, revoke bool) error {
	if revoke {
		if service != string(core.ServiceShuiyuan) {
			return core.NewFailure(core.ErrUsage)
		}
		if err := a.svc.RevokeAndLogoutShuiyuan(ctx); err != nil {
			return core.SafeFailure(err)
		}
		return nil
	}
	var target core.Service
	if service != "" {
		var ok bool
		target, ok = core.ParseService(service)
		if !ok {
			return core.NewFailure(core.ErrUsage)
		}
	}
	if err := a.svc.Store.Logout(ctx, target, ""); err != nil {
		return core.SafeFailure(err)
	}
	return nil
}

func (a *API) ListAgents() []agents.Target {
	return agents.DiscoverTargets("", nil)
}

func (a *API) ImportAgents(names []string) []ImportOutcome {
	targets := agents.DiscoverTargets("", nil)
	byName := make(map[string]agents.Target, len(targets))
	for _, t := range targets {
		byName[t.Name] = t
	}
	spec := a.svc.Store.ServerCommand()
	outcomes := make([]ImportOutcome, 0, len(names))
	for _, name := range names {
		t, ok := byName[name]
		if !ok {
			continue
		}
		res := "未找到本机程序，请重新启动"
		if spec.Command != "" {
			res = agents.ImportServer(t, spec)
		}
		isOK := res == "已导入" || res == "已存在"
		notice := ""
		if isOK && t.Name == "WorkBuddy" {
			notice = "请在 WorkBuddy 的 MCP 设置中手动启用 sjtu"
		}
		outcomes = append(outcomes, ImportOutcome{
			Name:   t.Name,
			File:   t.File,
			Result: res,
			OK:     isOK,
			Notice: notice,
		})
	}
	return outcomes
}

func (a *API) SearchDirectory(query string) []services.DirectoryEntry {
	return services.SearchDirectory(query)
}

func (a *API) RunDoctor() webview.DoctorReport {
	return webview.RunDoctor(a.svc.Store)
}

// SetWindowButtonsTheme keeps the Windows caption buttons legible when the
// desktop preference differs from the OS. Other windows keep their own theme.
func (a *API) SetWindowButtonsTheme(ctx context.Context, theme string) {
	if win := mygo.CallerWindow(ctx); win != nil {
		source := mygo.ThemeSource(theme)
		if source != mygo.ThemeLight && source != mygo.ThemeDark {
			source = mygo.ThemeSystem
		}
		win.SetWindowButtonsTheme(source)
	}
}

// SetZoom snaps saved preferences (including the old 90% option) to a supported level.
func (a *API) SetZoom(ctx context.Context, factor float64) float64 {
	zoom := defaultZoom
	if !math.IsNaN(factor) && !math.IsInf(factor, 0) {
		for _, level := range zoomLevels {
			if math.Abs(level-factor) < math.Abs(zoom-factor) {
				zoom = level
			}
		}
	}
	if win := mygo.CallerWindow(ctx); win != nil && win.Page() != nil {
		win.Page().SetZoomFactor(zoom)
	}
	return zoom
}

// GetZoom returns the current native WebView zoom factor.
func (a *API) GetZoom(ctx context.Context) float64 {
	if win := mygo.CallerWindow(ctx); win != nil && win.Page() != nil {
		if z := win.Page().ZoomFactor(); z > 0 {
			return math.Round(z*100) / 100
		}
	}
	return defaultZoom
}

func isAllowedExternalURL(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	allowed := strings.HasSuffix(host, ".sjtu.edu.cn") ||
		host == "sjtu.edu.cn" ||
		host == "course.sjtu.plus" ||
		host == "github.com"
	if !allowed && WebsiteURL != "" {
		if wu, err := url.Parse(WebsiteURL); err == nil && strings.EqualFold(wu.Hostname(), host) {
			allowed = true
		}
	}
	if !allowed && DelaURL != "" {
		if du, err := url.Parse(DelaURL); err == nil && strings.EqualFold(du.Hostname(), host) {
			allowed = true
		}
	}
	// External catalogs and student sites only get their exact built-in link.
	if !allowed && !services.IsDirectoryURL(rawURL) {
		return "", false
	}
	return u.String(), true
}

func isAllowedDownloadURL(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "github.com" {
		return u.String(), true
	}
	if wu, err := url.Parse(WebsiteURL); err == nil && strings.EqualFold(wu.Hostname(), host) {
		return u.String(), true
	}
	return "", false
}

// CheckUpdate checks the R2 release manifest served through sjtumcp.changyo.me.
func (a *API) CheckUpdate(ctx context.Context) UpdateInfo {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, updateManifestURL, nil)
	if err != nil {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", core.AppName+"/"+core.Version)

	client := a.svc.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Available:      false,
			Message:        "暂未发布正式安装包，当前版本 v" + core.Version,
		}
	}
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}
	var manifest releaseManifest
	if err := json.Unmarshal(raw, &manifest); err != nil || strings.TrimSpace(manifest.Version) == "" {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}

	latest := strings.TrimPrefix(strings.TrimSpace(manifest.Version), "v")
	if semver.Compare("v"+latest, "v"+strings.TrimPrefix(core.Version, "v")) > 0 {
		dlURL := WebsiteURL
		platformKey := runtime.GOOS + "-" + runtime.GOARCH
		if asset, ok := manifest.Assets[platformKey]; ok {
			if safe, ok := isAllowedDownloadURL(asset.URL); ok {
				dlURL = safe
			}
		}
		return UpdateInfo{
			CurrentVersion: core.Version,
			LatestVersion:  latest,
			Available:      true,
			Configured:     true,
			DownloadURL:    dlURL,
			Message:        "发现新版本 v" + latest,
		}
	}

	return UpdateInfo{
		CurrentVersion: core.Version,
		LatestVersion:  latest,
		Available:      false,
		Configured:     true,
		Message:        "当前已是最新版本 (v" + core.Version + ")",
	}
}

// OpenWebsite opens the configured official website in the default browser.
func (a *API) OpenWebsite() error {
	if WebsiteURL == "" {
		return core.NewFailure(core.ErrUsage)
	}
	return a.OpenExternal(WebsiteURL)
}

var openExternalURL = mygo.Shell.OpenExternal

func (a *API) OpenExternal(rawURL string) error {
	safe, ok := isAllowedExternalURL(rawURL)
	if !ok {
		return core.NewFailure(core.ErrUsage)
	}
	return openExternalURL(safe)
}
