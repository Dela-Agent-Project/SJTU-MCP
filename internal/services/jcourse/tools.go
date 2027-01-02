package jcourse

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:      core.ServiceJCourse,
		Group:   "账号服务",
		Name:    core.ServiceNames[core.ServiceJCourse],
		Tags:    "课程评分 · 教师 · 点评 · 积分",
		Summary: "查课程、教师、点评和积分。发布评价、投票和修改个人记录须本人在本机确认。",
		Tools: []shared.ToolMeta{
			{Name: "get_jcourse_teacher", Description: "按选课社区教师编号读取教师信息。"},
			{Name: "list_jcourse_announcements", Description: "查看选课社区的当前公告。"},
			{Name: "write_jcourse", Description: "发布、修改或删除点评，投票，修改关注状态，增删个人社区选课记录。不会改变教务选课。须本人本机确认，不得自动重试。"},

			{Name: "list_my_jcourse_courses", Description: "单独查看本人的社区选课记录、关注或忽略清单。"},
			{Name: "list_my_jcourse_reviews", Description: "查本人发布的点评，可按关键词、学期和星级筛选。"},
			{Name: "get_my_jcourse_points", Description: "查看选课社区积分余额和变动记录。"},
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
	}
}
