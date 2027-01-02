package cli

import (
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jcourse"
)

var jcourseCommand = serviceCommand{
	name:    "jcourse",
	summary: "查课程、点评和教师",
	help: `sjtu-mcp login jcourse  连接服务
  jcourse mine --kind enrolled|followed|ignored [--semester 学期] [--page 页码] [--limit 条数]
    查本人的社区选课记录、关注或忽略清单。仅 enrolled 支持指定学期
  jcourse points [--page 页码] [--limit 条数]
    查看本人选课社区积分余额和变动记录
  jcourse filters [--scope courses|teachers|reviews] [--course 课程编号] [--query 关键词]
    列出社区当前维护的筛选项和数量
    查询 reviews 时需提供课程编号，查看点评学期与各星级的条数
  jcourse courses [--query 关键词] [--department 院系] [--teacher 主讲教师编号] [--page 页码] [--limit 条数]
    支持 --credit 学分、--language 授课语言、--categories 类别列表、--years 年级列表
    列表用英文逗号分隔。可加 --has-review true|false 筛选是否有点评
    用 --order-by rating_score|rating_count 选综合分或点评条数排序，默认降序，可加 --ascend
  jcourse course --course <值>
    查看课程详情与评分分布
  jcourse hot [--period week|month] [--limit 条数]
    查看本周或本月的社区活跃榜，默认周榜前 5 名
  jcourse trend --course 课程编号
    查各学期平均星级和点评条数，仅统计标明学期的点评
  jcourse reviews --course 课程编号
    查看单门课的点评
  jcourse my-reviews
    查询本人发布的历史点评
  jcourse feed [--followed]
    搜全站可见点评，加 --followed 只查本人关注课程。全站结果排除本人已忽略课程
    reviews、my-reviews 和 feed 都支持 --query 关键词、--semester 学期、--rating 星级、--page 页码、--limit 条数
    可用 --order-by created_at|updated_at|like_count|rating 排序，加 --ascend 改为升序
  jcourse review --id 点评编号
    按列表中的点评编号阅读单条长评，最多 12000 字
  jcourse teachers [--query <值>] [--department <值>] [--title 职称] [--page <值>] [--limit <值>]
    搜索教师
  jcourse teacher --teacher 教师编号
    查看教师基本信息
  jcourse announcements
    查看选课社区公告
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).JCourse, runJCourse),
}

var creditNumber = regexp.MustCompile(`^\d+(\.\d+)?$`)

func runJCourse(ctx context.Context, client *jcourse.Client, action string, rest []string, out io.Writer) error {
	switch action {
	case "mine":
		pf, err := parseQueryFlags(rest, "kind", "semester", "page", "limit")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := jcourse.JCoursePersonalQuery{Kind: pf.values["kind"]}
		if page > 0 {
			q.Page = &page
		}
		if limit > 0 {
			q.Limit = &limit
		}
		if semester, ok := pf.values["semester"]; ok {
			q.Semester = &semester
		}
		data, text, err := client.MyJCourseCourses(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "points":
		pf, err := parseQueryFlags(rest, "page", "limit")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.MyPoints(ctx, jcourse.PointsQuery{Page: optionalPage(page), Limit: optionalPage(limit)})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "filters":
		pf, err := parseQueryFlags(rest, "scope", "query", "course")
		if err != nil {
			return err
		}
		course, err := intFlag(pf.values, "course")
		if err != nil {
			return err
		}
		q := jcourse.JCourseFiltersQuery{Scope: pf.values["scope"], Query: pf.values["query"]}
		if course > 0 {
			q.Course = &course
		}
		data, text, err := client.JCourseFilters(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "courses":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "department": true, "teacher": true, "page": true, "limit": true,
			"credit": true, "language": true, "categories": true, "years": true, "has-review": true, "order-by": true}, map[string]bool{"json": true, "ascend": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		teacher, err := intFlag(pf.values, "teacher")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := jcourse.JCourseCoursesQuery{
			Query: pf.values["query"], Department: pf.values["department"], Teacher: teacher, Page: page, Limit: limit,
			Language: pf.values["language"], OrderBy: pf.values["order-by"], Ascend: pf.bools["ascend"],
		}
		if v, ok := pf.values["credit"]; ok {
			n, err := strconv.ParseFloat(v, 32)
			if err != nil || !creditNumber.MatchString(v) {
				return core.NewFailure(core.ErrUsage)
			}
			q.Credit = &n
		}
		if v, ok := pf.values["has-review"]; ok {
			if v != "true" && v != "false" {
				return core.NewFailure(core.ErrUsage)
			}
			q.HasReview = new(v == "true")
		}
		if v, ok := pf.values["categories"]; ok {
			q.Categories = strings.Split(v, ",")
		}
		if v, ok := pf.values["years"]; ok {
			q.TargetYears = strings.Split(v, ",")
		}
		data, text, err := client.SearchJCourseCourses(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "hot":
		pf, err := parseQueryFlags(rest, "period", "limit")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := jcourse.JCourseHotQuery{Period: pf.values["period"]}
		if limit > 0 {
			q.Limit = &limit
		}
		data, text, err := client.JCourseHot(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "course", "trend":
		pf, err := parseQueryFlags(rest, "course")
		if err != nil {
			return err
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		var data any
		var text string
		if action == "trend" {
			data, text, err = client.JCourseTrend(ctx, course)
		} else {
			data, text, err = client.GetJCourseDetail(ctx, course)
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "review":
		pf, err := parseQueryFlags(rest, "id")
		if err != nil {
			return err
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := client.GetJCourseReview(ctx, jcourse.JCourseReviewQuery{ID: id})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "reviews", "feed", "my-reviews":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": action == "reviews", "query": true, "semester": true, "page": true, "limit": true, "order-by": true, "rating": true}, map[string]bool{"json": true, "ascend": true, "followed": action == "feed"})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		rating, err := intFlag(pf.values, "rating")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := jcourse.JCourseReviewSearch{Query: pf.values["query"], Semester: pf.values["semester"], Page: page, Limit: limit, OrderBy: pf.values["order-by"], Ascend: pf.bools["ascend"]}
		if rating > 0 {
			q.Rating = &rating
		}
		var data any
		var text string
		if action == "reviews" {
			course, parseErr := parsePosInt(pf.values["course"])
			if parseErr != nil {
				return parseErr
			}
			data, text, err = client.ListJCourseReviews(ctx, jcourse.JCourseReviewsQuery{Course: course, JCourseReviewSearch: q})
		} else if action == "my-reviews" {
			data, text, err = client.MyReviews(ctx, q)
		} else {
			data, text, err = client.SearchJCourseReviews(ctx, jcourse.JCourseFeedQuery{FollowedOnly: pf.bools["followed"], JCourseReviewSearch: q})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "teachers":
		pf, page, err := parseListFlags(rest, "department", "title", "limit")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.SearchJCourseTeachers(ctx, jcourse.JCourseTeachersQuery{
			Query: pf.values["query"], Department: pf.values["department"], Title: pf.values["title"], Page: page, Limit: limit,
		})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "teacher":
		pf, err := parseQueryFlags(rest, "teacher")
		if err != nil {
			return err
		}
		teacher, err := parsePosInt(pf.values["teacher"])
		if err != nil {
			return err
		}
		data, text, err := client.GetJCourseTeacher(ctx, jcourse.JCourseTeacherQuery{Teacher: teacher})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "announcements":
		pf, err := parseQueryFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.ListJCourseAnnouncements(ctx)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
