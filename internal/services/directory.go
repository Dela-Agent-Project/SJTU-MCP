package services

import "strings"

// DirectoryEntry is a campus link. Only the local directory groups links by category.
type DirectoryEntry struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
}

type directoryRecord struct {
	name     string
	url      string
	keywords string
}

var campusDirectory = []struct {
	category string
	sites    []directoryRecord
}{
	{"课程与教务", []directoryRecord{
		{"教学信息服务网", "https://i.sjtu.edu.cn/", "本科生 选课 课表 考试 成绩 教务 上课 地点 时间表 教学计划 timetable schedule grades exams"},
		{"Canvas 在线教学平台", "https://oc.sjtu.edu.cn/", "课程 作业 课件 测验 考核 截止 课程公告 assignments courses ddl"},
		{"交大课程视频", "https://v.sjtu.edu.cn/", "课堂录像 回放 录播 课程回放 video lectures recordings"},
		{"教务处", "https://jwc.sjtu.edu.cn/", "本科 选课 转专业 辅修 通知 办事指南 校历 教学通知 academic calendar"},
		{"本科历年校历", "https://jwc.sjtu.edu.cn/jxxl/lnxl.htm", "学期 教学周 调休 放假 考试周 calendar"},
		{"本科培养计划", "https://mentor.sjtu.edu.cn/jwc/plans/", "主修 辅修 学分 课程要求 专业 curriculum minors"},
		{"研究生院", "https://www.gs.sjtu.edu.cn/", "研院 硕士 博士 学位 培养 通知 graduate"},
		{"研究生管理信息系统", "https://yjs.sjtu.edu.cn/gsapp/sys/emaphome/portal/index.do", "研究生 研教 研究生选课 研究生课表 成绩 学籍 培养 yjs"},
		{"研究生院下载中心", "https://www.gs.sjtu.edu.cn/xzzx/pygl", "研究生 表格 学位 答辩 缓考 申请表 培养管理"},
		{"校园活动平台", "https://activity.sjtu.edu.cn/", "第二课堂 二课 活动报名 讲座 社团 activity"},
	}},
	{"学校与资讯", []directoryRecord{
		{"上海交通大学主页", "https://www.sjtu.edu.cn/", "交大官网 学校首页 机构"},
		{"院系设置", "https://www.sjtu.edu.cn/yxsz/index.html", "学院 学系 学部 院系官网 专业"},
		{"交大新闻学术网", "https://news.sjtu.edu.cn/", "新闻 交大要闻 科学研究 news"},
		{"学校通知公告", "https://www.sjtu.edu.cn/tg/index.html", "放假 学校通告 学校通知"},
		{"学术讲座", "https://news.sjtu.edu.cn/xsjz/index.html", "报告会 讲座预告 主讲人 seminar lectures"},
		{"学生就业服务和职业发展中心", "https://www.job.sjtu.edu.cn/career/index", "学生就业网 招聘 宣讲会 双选会 招聘会 实习 求职 岗位 校招 就业指导 career jobs internship"},
		{"国际合作与交流处", "https://global.sjtu.edu.cn/", "国际交流 海外交流 留学 交换 出国 study abroad"},
	}},
	{"图书与写作", []directoryRecord{
		{"图书馆", "https://www.lib.sjtu.edu.cn/", "借书 馆藏 文献 数据库 阅读 library books"},
		{"图书馆馆藏检索", "https://86sjt-primo.hosted.exlibrisgroup.com.cn/primo-explore/search?vid=book", "图书搜索 查书 借书 馆藏书刊 检索 纸质书 书刊 图书馆 primo books"},
		{"图书馆电子数据库", "https://www.lib.sjtu.edu.cn/engine2/shjt/data-base/list", "知网 文献 论文 中文期刊 数据库 电子资源 cnki web of science"},
		{"图书馆在馆人数", "https://zgrs.lib.sjtu.edu.cn/", "自习 人流 拥挤度 入馆人次 人数 读者"},
		{"交大 LaTeX", "https://latex.sjtu.edu.cn/", "交大LaTeX 在线协作 写作 论文排版 overleaf tex"},
		{"学校视觉形象与模板", "https://vi.sjtu.edu.cn/index.php/articles/bulletin/13", "校徽 校标 标识 校名 PPT 模板 演示文稿 幻灯片 Word VI logo"},
	}},
	{"校园生活与出行", []directoryRecord{
		{"校园电子地图", "https://map.sjtu.edu.cn/", "闵行 徐汇 张江 七宝 校区 地点 楼宇 导航 自习教室 空教室 校园巴士 站点 map"},
		{"交大生活", "https://campuslife.sjtu.edu.cn/ui/index", "食堂 餐厅 就餐指数 就餐人数 就餐时段 餐饮 拥挤度 用餐 排队"},
		{"校门开放情况", "https://campuslife.sjtu.edu.cn/ui/gate", "校门 通行 门禁 机动车 开放时间"},
		{"校区通勤", "https://campuslife.sjtu.edu.cn/ui/commuting?id=1", "闵行 徐汇 通勤车 校车 班车 时刻表"},
		{"后勤班车指南", "https://houqin.sjtu.edu.cn/web/fwdh/jtzn", "校区班车 校车 交通 车次 时刻表 乘车点 bus"},
		{"体育场馆预约平台", "https://sports.sjtu.edu.cn/pc/", "运动 场地 预约 游泳 羽毛球 体育馆 sports"},
		{"智慧后勤保障中心", "https://houqin.sjtu.edu.cn/web/index", "宿舍 物业 报修 餐饮 班车 后勤通知"},
		{"校医院", "https://hospital.sjtu.edu.cn/web/index", "医院 门诊 校医 校园医疗 医保 就医"},
	}},
	{"办事与协作", []directoryRecord{
		{"交我办", "https://my.sjtu.edu.cn/", "办事大厅 网上办事 校园服务 数字交大 证明 报销 my sjtu portal"},
		{"jAccount 账号管理", "https://jaccount.sjtu.edu.cn/profile/", "统一身份认证 校园账号 账户 密码 account"},
		{"校园卡", "https://card.sjtu.edu.cn/", "一卡通 校园卡 服务"},
		{"交大邮箱", "https://mail.sjtu.edu.cn/", "邮件 交大邮箱 email webmail outlook"},
		{"交大云盘", "https://pan.sjtu.edu.cn/", "网盘 文件共享 cloud drive"},
		{"交大问卷", WJListURL, "智能问卷服务平台 调查 调研 survey questionnaire"},
		{"交大云视频会议", "https://meeting.sjtu.edu.cn/my-meeting", "在线会议 腾讯会议 预约会议 meeting"},
	}},
	{"软件与网络", []directoryRecord{
		{"网络信息中心", "https://net.sjtu.edu.cn/", "校园网 网络服务 VPN WiFi 无线网 有线网 eduroam 办理指南"},
		{"交大 VPN 指南", "https://net.sjtu.edu.cn/xxfw/VPN.htm", "交大VPN 校外访问 远程连接 虚拟专用网"},
		{"正版软件授权中心", "https://software.sjtu.edu.cn/List/rjlb", "正版软件 下载 微软 Office Windows MATLAB 激活 software"},
		{"SJTUG 开源镜像站", "https://mirror.sjtu.edu.cn/", "开源软件 Linux 用户组 软件源 加速 PyPI pip apt Conda Ubuntu mirror"},
		{"交大云", "https://jcloud.sjtu.edu.cn/", "云计算 云服务器 虚拟机 jcloud"},
		{"交我算超算平台", "https://hpc.sjtu.edu.cn/", "高性能计算 集群 超级计算 加入 HPC GPU"},
		{"超算平台用户手册", "https://docs.hpc.sjtu.edu.cn/", "交我算 技术文档 用户指南 Slurm GPU HPC"},
		{"校园龙虾技能集市", "https://claw.sjtu.edu.cn/sjtu-skills/", "OpenClaw 人工智能 校园技能 助手 agents skills"},
	}},
	{"学生社区", []directoryRecord{
		{"水源社区", "https://shuiyuan.sjtu.edu.cn/", "论坛 讨论区 forum"},
		{"选课社区", "https://course.sjtu.plus/", "jcourse 点评 评教 课程评价 教师"},
		{"传承 · 交大", "https://share.dyweb.sjtu.cn/", "传承交大 传承·交大 往年试卷 复习资料 课程资料 共享 资料站"},
		{"SJTU Wiki", "https://sjtu.wiki/navigation", "快速导航 学生指南 校园百科 新生攻略 经验"},
		{"上海交大生存手册", "https://survivesjtu.gitbook.io/survivesjtumanual", "学生经验 新生指南 大学生活 保研 留学 survive"},
	}},
}

// IsDirectoryURL permits only a verbatim link in the built-in catalog.
func IsDirectoryURL(raw string) bool {
	for _, group := range campusDirectory {
		for _, site := range group.sites {
			if site.url == raw {
				return true
			}
		}
	}
	return false
}

// SearchDirectory searches the local SJTU campus URL catalog using NFKC multi-term matching.
func SearchDirectory(query string) []DirectoryEntry {
	terms := strings.Fields(NormalizeSearch(query))
	out := []DirectoryEntry{}
	for _, group := range campusDirectory {
	sites:
		for _, item := range group.sites {
			haystack := NormalizeSearch(group.category + " " + item.name + " " + item.url + " " + item.keywords)
			for _, term := range terms {
				if !strings.Contains(haystack, term) {
					continue sites
				}
			}
			out = append(out, DirectoryEntry{Name: item.name, URL: item.url, Category: group.category})
		}
	}
	return out
}

// FormatDirectory keeps individual results and ungrouped attachment links compact.
func FormatDirectory(items []DirectoryEntry) string {
	if len(items) == 0 {
		return "未找到匹配的服务。留空关键词可查看全部入口。"
	}
	lines := make([]string, 0, len(items))
	var category string
	for _, item := range items {
		if len(items) > 1 && item.Category != "" && item.Category != category {
			category = item.Category
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, "【"+category+"】")
		}
		lines = append(lines, item.Name+"  "+item.URL)
	}
	return strings.Join(lines, "\n")
}
