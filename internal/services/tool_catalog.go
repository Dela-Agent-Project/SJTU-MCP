package services

import (
	"slices"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// SelectServices validates a comma-separated selection. Only nil selects all services.
func SelectServices(filter *string) ([]ServiceMeta, error) {
	public := append(PublicServices(), DirectoryService())
	all := append(public, AccountServices()...)
	if filter == nil {
		return all, nil
	}
	wanted := map[string]bool{}
	for part := range strings.SplitSeq(*filter, ",") {
		id := strings.TrimSpace(part)
		if id == "" || wanted[id] {
			return nil, core.NewFailure(core.ErrUsage)
		}
		wanted[id] = true
	}
	includePublic := wanted["public"]
	delete(wanted, "public")
	var out []ServiceMeta
	for i, svc := range all {
		id := string(svc.ID)
		if wanted[id] || includePublic && i < len(public) {
			out = append(out, svc)
			delete(wanted, id)
		}
	}
	if len(wanted) > 0 || len(out) == 0 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	return out, nil
}

// ScopedServerCommand validates the same launch options for printed and imported configurations.
func (c *Client) ScopedServerCommand(raw string) (core.ServerSpec, error) {
	if _, err := SelectServices(&raw); err != nil {
		return core.ServerSpec{}, err
	}
	if c.Store.UpdateBlocked {
		return core.ServerSpec{}, &core.Failure{Code: core.ErrStorage, Message: "本机更新未完成，暂时无法生成按服务启用的配置。请关闭可能占用旧版程序的客户端，再启动新版重试。"}
	}
	spec := c.Store.ServerCommand()
	spec.Args = append(spec.Args, "--services", raw)
	return spec, nil
}

// ToolMeta pairs the registered MCP name with a short description for the shared catalog.
type ToolMeta struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	StudentOnly bool     `json:"studentOnly,omitempty"`
	Roles       []string `json:"roles,omitempty"`
}

// ServiceMeta describes a service shared by the GUI and command line.
type ServiceMeta struct {
	ID      core.Service `json:"id"`
	Group   string       `json:"group,omitempty"`
	Name    string       `json:"name"`
	Tags    string       `json:"tags"`
	Summary string       `json:"summary"`
	Tools   []ToolMeta   `json:"tools"`
}

// DirectoryService describes the standalone directory tab.
func DirectoryService() ServiceMeta {
	return ServiceMeta{
		ID: "directory", Group: "校园网址", Name: "校园网址", Tags: "分类 · 站名 · 用途",
		Tools: []ToolMeta{{Name: "search_sjtu_services", Description: "在本机搜索校园网站和学生社区，返回名称、分类与原文入口。"}},
	}
}

// PublicServices lists the account-free service cards. The directory has its own tab.
func PublicServices() []ServiceMeta {
	return []ServiceMeta{
		{
			ID:    "jwc",
			Group: "教学与资讯",
			Name:  "教务处",
			Tags:  "上课时间 · 校历与调课 · 教学通知与指南",
			Tools: []ToolMeta{
				{Name: "get_sjtu_class_times", Description: "查看各节次起止时间和晚上三节连上安排。"},
				{Name: "get_sjtu_teaching_week", Description: "按校历查指定日期的教学周、考试期、假期和调课通知。"},
				{Name: "get_sjtu_academic_calendar", Description: "看整学年校历、考试期、寒暑假和调课日期。"},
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
			ID:    "notices",
			Group: "教学与资讯",
			Name:  "近期通知汇总",
			Tags:  "学校通告 · 教务处 · 研究生院 · 后勤中心",
			Tools: []ToolMeta{
				{Name: "list_sjtu_recent_notices", Description: "按发布日期合并四个栏目首页的公开通知，关键词仅用于本机筛选标题。"},
			},
		},
		{
			ID:    "news",
			Group: "教学与资讯",
			Name:  "新闻与通告",
			Tags:  "综合新闻 · 交大要闻 · 探索发现 · 学校通告",
			Tools: []ToolMeta{
				{Name: "get_sjtu_university_info", Description: "查学校简介或办学地点、校区地址、邮编及总机。"},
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
				{Name: "get_sjtu_library_hours", Description: "查看图书馆常规开放时间和考试季说明。"},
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
				{Name: "list_sjtu_study_rooms", Description: "按楼名或房间号查自习教室。人数缺少统计时间，找空教室时请现场核实。"},
			},
		},
		{
			ID:    "dining",
			Group: "餐饮、运动与出行",
			Name:  "校园餐饮",
			Tags:  "楼层与档口 · 分区餐次 · 就餐指数",
			Tools: []ToolMeta{
				{Name: "list_sjtu_canteens", Description: "按校区或名称查食堂目录和餐厅编号。"},
				{Name: "get_sjtu_dining_index", Description: "查食堂分区的餐次、就餐指数及统计时间，过期时不显示指数。"},
				{Name: "compare_sjtu_dining_indices", Description: "比较 2 至 4 家食堂的分区就餐指数和统计时间。至少两家有当前指数时列出指数最低的分区（含并列）。"},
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
				{Name: "get_sjtu_bus_routes", Description: "按闵行校园巴士两站查路线、方向、站数和途经站。"},
				{Name: "get_sjtu_bus_timetable", Description: "查闵行校园巴士各站时刻表和执行日期，实际到站以现场为准。"},
				{Name: "get_sjtu_commute_timetable", Description: "查徐汇与闵行间的校车时刻表和当日通勤班车参考表。"},
				{Name: "get_sjtu_shuttle_guide", Description: "查跨校区班车乘车说明和后勤发布的校车时刻表原图。"},
			},
		},
		{
			ID:    "logistics",
			Group: "餐饮、运动与出行",
			Name:  "后勤通知",
			Tags:  "巴士调整 · 通勤班车 · 假期服务",
			Tools: []ToolMeta{
				{Name: "search_sjtu_logistics_notices", Description: "按标题搜索巴士、班车等后勤通知，按当页发布日期筛选，返回原文链接。"},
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
				{Name: "list_sjtu_it_guides", Description: "查校园网、eduroam、VPN、校园卡、邮箱等服务的使用说明和常见问题。"},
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
				{Name: "search_sjtu_student_guides", Description: "查 SJTU Wiki 和交大生存手册的章节与原文链接。现行政策请以学校通知为准。"},
			},
		},
	}
}

// AccountServices lists services connecting to a personal campus account.
func AccountServices() []ServiceMeta {
	accounts := []ServiceMeta{
		{
			ID:      core.ServiceTeaching,
			Group:   "账号服务",
			Name:    core.ServiceNames[core.ServiceTeaching],
			Tags:    "本科与研究生课表 · 考试 · 成绩与学业 · 开课信息",
			Summary: "用 jAccount 选择本科生、研究生或教师身份登录。课表和考试默认按所选身份查询。成绩和修业进度仅支持本科生。",
			Tools: []ToolMeta{
				{Name: "get_sjtu_timetable", Description: "按学期、教学周、星期或日期查询本科或研究生课表。按日期查时另列已知放假通知和调课参考。"},
				{Name: "list_sjtu_free_periods", Description: "查看本科或研究生课表未排课的连续节次。已知调课日取当天和参考课表的共同空档。"},
				{Name: "export_sjtu_timetable_calendar", Description: "确认后在本机保存本周、指定周或整学期的本科或研究生课表日历，格式为明文 .ics。"},
				{Name: "exam_schedule", Description: "按登录身份查询当前或指定学期已公布的本科或研究生考试时间、考场和考核方式。"},
				{Name: "export_sjtu_exam_calendar", Description: "经确认，在本机明文保存指定学期的本科考试日历。时间待定的考试单独计数。"},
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
			Group:   "账号服务",
			Name:    core.ServiceNames[core.ServiceCanvas],
			Tags:    "章节与页面 · 作业截止 · 测验 · 课件",
			Summary: "查课程大纲、考核设置、作业、测验和课件链接。个人访问令牌加密保存在本机。",
			Tools: []ToolMeta{
				{Name: "list_canvas_courses", Description: "查看可访问的课程，按课程名、课程代码或学期筛选。"},
				{Name: "get_canvas_syllabus", Description: "阅读课程大纲文字，图片和附件请看原页。"},
				{Name: "list_canvas_assignment_groups", Description: "核对分组、舍弃规则及已启用的权重。最终考核方式以课程大纲为准。"},
				{Name: "get_canvas_assignment_summary", Description: "按状态统计全部作业及七天内到期数，不列标题和分数。"},
				{Name: "list_canvas_deadlines", Description: "按上海日期逐课查作业截止时间（DDL）和提交状态，单列未查到的课程。"},
				{Name: "export_canvas_deadline_calendar", Description: "确认后把有截止时间的作业导出为本机明文 .ics 日历。"},
				{Name: "list_canvas_missing_assignments", Description: "看 Canvas 标记的缺交作业，可筛选仍允许提交的项目。"},
				{Name: "list_canvas_assignments", Description: "查看课程作业、要求、截止时间和自己的提交状态。"},
				{Name: "get_canvas_assignment_requirements", Description: "查看单份作业的提交方式、文件格式、开放与关闭时间、评分标准和说明中的课程文件编号。"},
				{Name: "list_canvas_assignment_grades", Description: "仅在你要求查分时，列出指定课程已向你公布的作业分数和等级。"},
				{Name: "list_canvas_events", Description: "按日期查一门课的日历事件、时间和地点，可筛选标题和地点。"},
				{Name: "list_canvas_quizzes", Description: "查经典测验安排、限时与尝试次数设置。不进入答题或读取试题。"},
				{Name: "list_canvas_announcements", Description: "查看课程公告的标题、发布时间和正文。"},
				{Name: "list_canvas_recent_announcements", Description: "按时间查看多门课程近期的公告标题，单列未查到的课程编号。"},
				{Name: "list_canvas_discussions", Description: "列出主题、回复数与本人未读状态。不读取回复内容。"},
				{Name: "list_canvas_folders", Description: "查看课程文件夹路径、父目录编号、直接子目录和文件计数。"},
				{Name: "list_canvas_files", Description: "按名称或所在文件夹查课件，获取对应的 Canvas 页面链接。"},
				{Name: "download_canvas_file", Description: "确认后保存一份课程课件或作业附件到本机，访问可能计入章节进度。"},
				{Name: "list_canvas_modules", Description: "按教师编排查看章节顺序和本人学习状态。"},
				{Name: "list_canvas_module_items", Description: "按章节查文件、作业、讨论和页面。"},
				{Name: "list_canvas_pages", Description: "按标题查课程页面目录和页面短名。"},
				{Name: "read_canvas_page", Description: "确认后读指定页面正文，Canvas 可能记为已查看并更新章节进度。"},
			},
		},
		{
			ID:      core.ServiceJCourse,
			Group:   "账号服务",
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
			Group:   "账号服务",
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
			Group:   "账号服务",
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
		{
			ID: core.ServiceActivity, Group: "账号服务", Name: core.ServiceNames[core.ServiceActivity],
			Tags: "活动分类 · 热门 · 报名状态", Summary: "按类型、名额查活动和本人报名状态，仅在原页报名。",
			Tools: []ToolMeta{
				{Name: "list_sjtu_activity_types", Description: "列出当前账号可以查询的活动类型和编号。"},
				{Name: "list_sjtu_activities", Description: "按类型列出活动，支持可报名和热门筛选，关键词只匹配当前页。"},
				{Name: "get_sjtu_activity", Description: "按编号查询活动安排、报名方式、名额与本人报名状态。"},
			},
		},
		{
			ID: core.ServiceWJ, Group: "账号服务", Name: core.ServiceNames[core.ServiceWJ],
			Tags: "本人问卷 · 审核 · 发布 · 回收数", Summary: "可新建线上草稿、核对并发布问卷。可查询回收数和选项统计，不读取个人答卷。",
			Tools: []ToolMeta{
				{Name: "list_sjtu_questionnaires", Description: "按标题筛选本人创建的问卷，查看发布状态和回收数。"},
				{Name: "get_sjtu_questionnaire", Description: "查看本人指定问卷的状态、编辑页和预览链接。"},
				{Name: "get_sjtu_questionnaire_choice_stats", Description: "查询本人问卷前 20 道基础选择题的选项统计，不读取单份答卷。"},
				{Name: "create_sjtu_questionnaire_draft", Description: "经确认新建一份线上草稿，回读题目和填写设置，不发布。"},
				{Name: "review_sjtu_questionnaire", Description: "获取本人未发布、无答卷的基础问卷审核稿和版本。"},
				{Name: "publish_sjtu_questionnaire", Description: "用户明确确认后，按审核版本发布并返回填写链接。"},
				{Name: "preview_sjtu_questionnaire_draft", Description: "本地检查填空、单选、多选题和显示条件，生成审核稿，不登录、不上传。"},
			},
		},
		{
			ID: core.ServiceShare, Group: "账号服务", Name: core.ServiceNames[core.ServiceShare],
			Tags: "课程 · 往年资料 · 赞踩与评论 · 积分兑换 · 下载", Summary: "查资料、标价和评价，按用户要求兑换资料或下载到指定位置。",
			Tools: []ToolMeta{
				{Name: "search_sjtu_share_courses", Description: "按实际课名或课号检索课程，最多 50 项。"},
				{Name: "list_sjtu_share_materials", Description: "按教师、资料名、类型和班级筛选，查看标价、赞踩和评论数。"},
				{Name: "get_sjtu_share_material_feedback", Description: "查看单份资料的点赞数、点踩数、评论正文和回复，无需兑换。"},
				{Name: "purchase_sjtu_share_material", Description: "按用户同意的标价直接兑换一份资料，可能扣除积分。"},
				{Name: "download_sjtu_share_material", Description: "将一份已拥有的资料保存到指定位置或默认目录，不会自动兑换。"},
			},
		},
	}
	for _, service := range accounts {
		if service.ID == core.ServiceTeaching {
			for i, tool := range service.Tools {
				roles := TeachingToolRoles(tool.Name)
				service.Tools[i].Roles = roles
				service.Tools[i].StudentOnly = !slices.Contains(roles, core.RoleTeacher)
			}
		}
	}
	return accounts
}

// TeachingToolRoles describes the catalog. The service checks the actual session on each call.
func TeachingToolRoles(name string) []string {
	switch name {
	case "get_sjtu_timetable", "list_sjtu_free_periods", "export_sjtu_timetable_calendar", "exam_schedule":
		return []string{core.RoleStudent, core.RoleGraduate}
	case "export_sjtu_exam_calendar", "grades", "grade_details", "gpa", "study_progress":
		return []string{core.RoleStudent}
	case "training_plan", "program_plans", "download_plan", "course_equivalences",
		"offerings", "syllabi", "syllabus", "teaching_progress":
		return []string{core.RoleStudent, core.RoleTeacher}
	}
	return nil
}

func TeachingRoleLabel(roles []string) string {
	names := make([]string, len(roles))
	for i, role := range roles {
		names[i] = core.TeachingRoleName(role)
	}
	return strings.Join(names, "、")
}
