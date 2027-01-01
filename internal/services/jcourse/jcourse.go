package jcourse

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const jcourseOrigin = "https://course.sjtu.plus"

func (c *Client) jcourseGet(ctx context.Context, key, relPath string, params url.Values) ([]byte, error) {
	u, err := url.Parse(jcourseOrigin + "/api/" + relPath)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	u.RawQuery = params.Encode()
	body, _, err := c.GetJSON(ctx, u, map[string]string{"Authorization": "Bearer " + key})
	return body, err
}

// CheckJCourse verifies a JCourse personal API key online.
func (c *Client) CheckJCourse(ctx context.Context, key string) error {
	_, err := c.currentUserID(ctx, key)
	return err
}

func (c *Client) currentUserID(ctx context.Context, key string) (int, error) {
	body, err := c.jcourseGet(ctx, key, "auth/me", nil)
	if err != nil {
		return 0, err
	}
	var me struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(body, &me); err != nil || me.ID <= 0 || me.Username == "" {
		return 0, core.NewFailure(core.ErrResponse)
	}
	return me.ID, nil
}

type rawJCourseTeacher struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Department string `json:"department"`
	Title      string `json:"title"`
}

type rawJCourseRating struct {
	Score        *float64 `json:"score"`
	Count        int      `json:"count"`
	Avg          *float64 `json:"avg"`
	Distribution []int    `json:"distribution"`
}

type rawJCourseCourse struct {
	ID           int                `json:"id"`
	Code         string             `json:"code"`
	Name         string             `json:"name"`
	Credit       *float64           `json:"credit"`
	Department   string             `json:"department"`
	Language     string             `json:"language"`
	Categories   []string           `json:"categories"`
	TargetYears  []string           `json:"target_years"`
	MainTeacher  *rawJCourseTeacher `json:"main_teacher"`
	LastSemester string             `json:"last_semester"`
	Rating       *rawJCourseRating  `json:"rating"`
}

type rawJCourseDetail struct {
	rawJCourseCourse
	OfferedCourses []struct {
		Semester string `json:"semester"`
	} `json:"offered_courses"`
	SameCodeCourses []rawJCourseCourse `json:"same_code_courses"`
}

// JCourseSummary is a projected course summary from course.sjtu.plus.
type JCourseSummary struct {
	RankingScore *float64 `json:"rankingScore,omitempty"`
	ID           int      `json:"id"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Teacher      string   `json:"teacher,omitempty"`
	TeacherID    int      `json:"teacherId,omitempty"`
	Department   string   `json:"department,omitempty"`
	Credits      *float64 `json:"credits,omitempty"`
	Language     string   `json:"language,omitempty"`
	Categories   []string `json:"categories,omitempty"`
	TargetYears  []string `json:"targetYears,omitempty"`
	LastSemester string   `json:"lastSemester,omitempty"`
	Average      *float64 `json:"average"`
	Count        int      `json:"count"`
	URL          string   `json:"url"`
}

// JCourseDetail is a detailed course record including rating distribution and offered semesters.
type JCourseDetail struct {
	JCourseSummary
	Distribution []int            `json:"distribution,omitempty"`
	Semesters    []string         `json:"semesters"`
	Alternatives []JCourseSummary `json:"alternatives"`
}

// JCourseTeacher is a projected teacher record.
type JCourseTeacher struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Department string `json:"department,omitempty"`
	Title      string `json:"title,omitempty"`
}

// JCourseListPage is a paginated response from JCourse.
type JCourseListPage[T any] struct {
	Items    []T  `json:"items"`
	Total    int  `json:"total"`
	NextPage *int `json:"nextPage"`
}

func toJCourseSummary(r rawJCourseCourse) (JCourseSummary, bool) {
	if r.ID <= 0 || len(r.Categories) > 200 || len(r.TargetYears) > 200 {
		return JCourseSummary{}, false
	}
	for _, fields := range [][]string{r.Categories, r.TargetYears} {
		for i, s := range fields {
			fields[i] = shared.CleanField(s)
		}
	}
	var teacher string
	var teacherID int
	if r.MainTeacher != nil {
		teacher = shared.CleanField(r.MainTeacher.Name)
		teacherID = r.MainTeacher.ID
	}
	var avg, ranking *float64
	count := 0
	if r.Rating != nil {
		count = r.Rating.Count
		if count > 0 {
			avg = r.Rating.Avg
			ranking = r.Rating.Score
		}
	}
	return JCourseSummary{
		ID:           r.ID,
		Code:         shared.CleanField(r.Code),
		Name:         shared.CleanField(r.Name),
		Teacher:      teacher,
		TeacherID:    teacherID,
		Department:   shared.CleanField(r.Department),
		Credits:      r.Credit,
		Language:     shared.CleanField(r.Language),
		Categories:   r.Categories,
		TargetYears:  r.TargetYears,
		LastSemester: shared.CleanField(r.LastSemester),
		Average:      avg,
		RankingScore: ranking,
		Count:        count,
		URL:          fmt.Sprintf("%s/course/%d", jcourseOrigin, r.ID),
	}, true
}

func jcourseLine(item JCourseSummary) string {
	teacher := item.Teacher
	if teacher == "" {
		teacher = "未列教师"
	}
	rating := "暂无评分"
	if item.Average != nil {
		rating = fmt.Sprintf("平均星级 %.2f / 5", *item.Average)
	}
	line := fmt.Sprintf("%d  %s %s  %s  %s（%d 条）", item.ID, item.Code, item.Name, teacher, rating, item.Count)
	if item.RankingScore != nil {
		line += fmt.Sprintf("  综合分 %.2f", *item.RankingScore)
	}
	if item.Credits != nil {
		line += fmt.Sprintf("  %g 学分", *item.Credits)
	}
	if item.Language != "" {
		line += "  " + item.Language
	}
	if len(item.Categories) > 0 {
		line += "  " + strings.Join(item.Categories, "、")
	}
	if len(item.TargetYears) > 0 {
		line += "  面向年级 " + strings.Join(item.TargetYears, "、")
	}
	return line
}

func jcourseListPage[T any](
	ctx context.Context,
	c *Client,
	relPath string,
	queryText string,
	pageNum int,
	limitNum int,
	filters url.Values,
) (JCourseListPage[T], error) {
	params, err := pageParams(queryText, pageNum, limitNum, filters)
	if err != nil {
		return JCourseListPage[T]{}, err
	}
	return core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (JCourseListPage[T], error) {
		body, err := c.jcourseGet(ctx, key, relPath, params)
		if err != nil {
			return JCourseListPage[T]{}, err
		}
		return decodePage[T](body, params)
	})
}

func pageParams(queryText string, pageNum, limitNum int, filters url.Values) (url.Values, error) {
	page, err := shared.ValidatePage(pageNum)
	if err != nil {
		return nil, err
	}
	limit, err := shared.ValidateLimit(limitNum, 10, 50)
	if err != nil {
		return nil, err
	}
	params := url.Values{
		"page":      {strconv.Itoa(page)},
		"page_size": {strconv.Itoa(limit)},
	}
	if queryText != "" {
		kw, kwErr := shared.ValidateKeyword(queryText)
		if kwErr != nil {
			return nil, kwErr
		}
		params.Set("q", kw)
	}
	for k, values := range filters {
		for _, v := range values {
			if v == "" && k != "categories" && k != "target_years" {
				continue
			}
			kw, kwErr := shared.ValidateKeyword(v)
			if kwErr != nil {
				return nil, kwErr
			}
			params.Add(k, kw)
		}
	}
	return params, nil
}

func decodePage[T any](body []byte, params url.Values) (JCourseListPage[T], error) {
	var env struct {
		Items    []T  `json:"items"`
		Total    *int `json:"total"`
		Page     int  `json:"page"`
		PageSize int  `json:"page_size"`
	}
	if json.Unmarshal(body, &env) != nil || env.Items == nil || env.Total == nil || *env.Total < 0 ||
		strconv.Itoa(env.Page) != params.Get("page") || strconv.Itoa(env.PageSize) != params.Get("page_size") ||
		len(env.Items) > env.PageSize || len(env.Items) > *env.Total {
		return JCourseListPage[T]{}, core.NewFailure(core.ErrResponse)
	}
	out := JCourseListPage[T]{Items: env.Items, Total: *env.Total}
	if env.Page*env.PageSize < out.Total {
		out.NextPage = new(env.Page + 1)
	}
	return out, nil
}

type JCoursePersonalQuery struct {
	Kind     string  `json:"kind" jsonschema:"按本人要求指定一类。enrolled 为社区选课记录，followed 为本人关注，ignored 为本人忽略。"`
	Semester *string `json:"semester,omitempty" jsonschema:"仅 enrolled 可用。用社区记录中的学期精确匹配，如 2025-2026-1。"`
	Page     *int    `json:"page,omitempty" jsonschema:"页码 1 至 10000，默认 1。"`
	Limit    *int    `json:"limit,omitempty" jsonschema:"每页 1 至 50 条，默认 10 条。"`
}

type JCoursePersonalItem struct {
	Course   JCourseSummary `json:"course"`
	Semester string         `json:"semester,omitempty"`
}

type JCoursePersonalPage struct {
	JCourseListPage[JCoursePersonalItem]
	Kind string `json:"kind"`
	Note string `json:"note"`
}

// MyJCourseCourses reads exactly one community list. Only enrollment is unpaginated upstream.
func (c *Client) MyJCourseCourses(ctx context.Context, q JCoursePersonalQuery) (*JCoursePersonalPage, string, error) {
	page, limit := 1, 10
	if q.Page != nil {
		page = *q.Page
	}
	if q.Limit != nil {
		limit = *q.Limit
	}
	if page < 1 || page > 10000 || limit < 1 || limit > 50 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out := &JCoursePersonalPage{Kind: q.Kind}
	out.Items = make([]JCoursePersonalItem, 0, limit)
	switch q.Kind {
	case "enrolled":
		semester := ""
		if q.Semester != nil {
			var err error
			semester, err = shared.ValidateKeyword(*q.Semester)
			if err != nil {
				return nil, "", err
			}
		}
		out.Note = "选课社区的本人选课记录可能不完整，实际选课结果以教务网为准。"
		body, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) ([]byte, error) {
			return c.jcourseGet(ctx, key, "course/enrolled", nil)
		})
		if err != nil {
			return nil, "", err
		}
		var rows []struct {
			Course   rawJCourseCourse `json:"course"`
			Semester string           `json:"semester"`
		}
		if json.Unmarshal(body, &rows) != nil || rows == nil {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		for _, row := range rows {
			term := shared.CleanField(row.Semester)
			course, ok := toJCourseSummary(row.Course)
			if !ok || course.Name == "" || term == "" {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			if semester != "" && semester != term {
				continue
			}
			out.Total++
			if out.Total > (page-1)*limit && len(out.Items) < limit {
				course.LastSemester = ""
				out.Items = append(out.Items, JCoursePersonalItem{Course: course, Semester: term})
			}
		}
		if out.Total > page*limit {
			out.NextPage = new(page + 1)
		}
	case "followed", "ignored":
		if q.Semester != nil {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
		out.Note = "选课社区中本人关注的课程。"
		if q.Kind == "ignored" {
			out.Note = "选课社区中本人忽略的课程。"
		}
		p, err := jcourseListPage[rawJCourseCourse](ctx, c, "course/"+q.Kind, "", page, limit, nil)
		if err != nil {
			return nil, "", err
		}
		if len(p.Items) > limit || len(p.Items) > p.Total {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		for _, raw := range p.Items {
			course, ok := toJCourseSummary(raw)
			if !ok || course.Name == "" {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			out.Items = append(out.Items, JCoursePersonalItem{Course: course})
		}
		out.Total, out.NextPage = p.Total, p.NextPage
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(item JCoursePersonalItem) string {
		if item.Semester != "" {
			return "本人选课学期 " + item.Semester + "  " + jcourseLine(item.Course)
		}
		return jcourseLine(item.Course)
	})
	return out, out.Note + "\n" + text, nil
}

// JCourseCoursesQuery filters search_jcourse_courses.
type JCourseCoursesQuery struct {
	Query       string   `json:"query,omitempty" jsonschema:"课程名或课程代码关键词。"`
	Department  string   `json:"department,omitempty" jsonschema:"开课院系全名，选项来自 list_jcourse_filters。"`
	Teacher     int      `json:"teacher,omitempty" jsonschema:"选课社区的主讲教师 id，可结合其他条件筛选。"`
	Credit      *float64 `json:"credit,omitempty" jsonschema:"学分数，支持小数。"`
	Language    string   `json:"language,omitempty" jsonschema:"授课语言，使用社区返回的原值。"`
	Categories  []string `json:"categories,omitempty" jsonschema:"课程类别，多个类别中满足任一即可。"`
	TargetYears []string `json:"targetYears,omitempty" jsonschema:"面向年级列表，匹配其中任一年级。用社区返回的字符串。"`
	HasReview   *bool    `json:"hasReview,omitempty" jsonschema:"true 仅有点评，false 仅无点评，省略不限。"`
	OrderBy     string   `json:"orderBy,omitempty" jsonschema:"rating_score 按社区综合分（默认），rating_count 按评价条数。"`
	Ascend      bool     `json:"ascend,omitempty" jsonschema:"使用升序，默认降序。"`
	Page        int      `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit       int      `json:"limit,omitempty" jsonschema:"每页条数，最多 50。"`
}

// SearchJCourseCourses searches courses or lists courses taught by a specific teacher ID.
func (c *Client) SearchJCourseCourses(ctx context.Context, q JCourseCoursesQuery) (JCourseListPage[JCourseSummary], string, error) {
	if q.Teacher < 0 || len(q.Categories) > 50 || len(q.TargetYears) > 50 || (q.OrderBy != "" && q.OrderBy != "rating_score" && q.OrderBy != "rating_count") {
		return JCourseListPage[JCourseSummary]{}, "", core.NewFailure(core.ErrUsage)
	}
	filters := url.Values{"department": {q.Department}, "language": {q.Language}, "categories": q.Categories, "target_years": q.TargetYears, "order_by": {q.OrderBy}}
	if q.Credit != nil {
		if *q.Credit < 0 || *q.Credit > math.MaxFloat32 || math.IsNaN(*q.Credit) {
			return JCourseListPage[JCourseSummary]{}, "", core.NewFailure(core.ErrUsage)
		}
		filters.Set("credit", strconv.FormatFloat(*q.Credit, 'f', -1, 32))
	}
	if q.HasReview != nil {
		if *q.HasReview {
			filters.Set("has_review", "1")
		} else {
			filters.Set("has_review", "0")
		}
	}
	if q.Ascend {
		filters.Set("ascend", "1")
	}
	path := "course/"
	if q.Teacher > 0 {
		path = fmt.Sprintf("teacher/%d/course", q.Teacher)
	}
	rawPage, err := jcourseListPage[rawJCourseCourse](ctx, c, path, q.Query, q.Page, q.Limit, filters)
	if err != nil {
		return JCourseListPage[JCourseSummary]{}, "", err
	}
	items := make([]JCourseSummary, 0, len(rawPage.Items))
	for _, r := range rawPage.Items {
		s, ok := toJCourseSummary(r)
		if !ok {
			return JCourseListPage[JCourseSummary]{}, "", core.NewFailure(core.ErrResponse)
		}
		items = append(items, s)
	}
	out := JCourseListPage[JCourseSummary]{Items: items, Total: rawPage.Total, NextPage: rawPage.NextPage}
	return out, shared.FormatRows(out.Items, out.NextPage, jcourseLine), nil
}

// GetJCourseDetail fetches course detail, rating distribution, semesters, and same-code alternatives.
func (c *Client) GetJCourseDetail(ctx context.Context, courseID int) (JCourseDetail, string, error) {
	if courseID <= 0 {
		return JCourseDetail{}, "", core.NewFailure(core.ErrUsage)
	}
	detail, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (JCourseDetail, error) {
		body, err := c.jcourseGet(ctx, key, fmt.Sprintf("course/%d", courseID), nil)
		if err != nil {
			return JCourseDetail{}, err
		}
		var raw rawJCourseDetail
		if err := json.Unmarshal(body, &raw); err != nil || raw.ID != courseID {
			return JCourseDetail{}, core.NewFailure(core.ErrResponse)
		}
		summary, ok := toJCourseSummary(raw.rawJCourseCourse)
		if !ok {
			return JCourseDetail{}, core.NewFailure(core.ErrResponse)
		}
		semesters := make([]string, 0, len(raw.OfferedCourses))
		for _, o := range raw.OfferedCourses {
			semesters = append(semesters, shared.CleanField(o.Semester))
		}
		alts := make([]JCourseSummary, 0, len(raw.SameCodeCourses))
		for _, alt := range raw.SameCodeCourses {
			if a, aok := toJCourseSummary(alt); aok {
				alts = append(alts, a)
			}
		}
		var dist []int
		if raw.Rating != nil {
			dist = raw.Rating.Distribution
		}
		return JCourseDetail{
			JCourseSummary: summary,
			Distribution:   dist,
			Semesters:      semesters,
			Alternatives:   alts,
		}, nil
	})
	if err != nil {
		return detail, "", err
	}
	semText := strings.Join(detail.Semesters, "、")
	if semText == "" {
		semText = detail.LastSemester
	}
	if semText == "" {
		semText = "未列出"
	}
	distText := "未列出"
	if len(detail.Distribution) > 0 {
		parts := make([]string, len(detail.Distribution))
		for i, n := range detail.Distribution {
			parts[i] = strconv.Itoa(n)
		}
		distText = strings.Join(parts, " / ")
	}
	lines := []string{
		jcourseLine(detail.JCourseSummary),
		detail.Department,
		"开课学期  " + semText,
		"一至五星人数  " + distText,
		detail.URL,
	}
	for _, alt := range detail.Alternatives {
		lines = append(lines, "同课号  "+jcourseLine(alt))
	}
	return detail, strings.Join(lines, "\n"), nil
}

// JCourseTeachersQuery filters search_jcourse_teachers.
type JCourseTeachersQuery struct {
	Query      string `json:"query,omitempty" jsonschema:"教师姓名关键词。"`
	Department string `json:"department,omitempty" jsonschema:"所属院系。"`
	Title      string `json:"title,omitempty" jsonschema:"教师职称，使用 list_jcourse_filters 返回的值。"`
	Page       int    `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit      int    `json:"limit,omitempty" jsonschema:"每页条数，最多 50。"`
}

// SearchJCourseTeachers searches teachers by name or department.
func (c *Client) SearchJCourseTeachers(ctx context.Context, q JCourseTeachersQuery) (JCourseListPage[JCourseTeacher], string, error) {
	rawPage, err := jcourseListPage[rawJCourseTeacher](ctx, c, "teacher/", q.Query, q.Page, q.Limit, url.Values{"department": {q.Department}, "title": {q.Title}})
	if err != nil {
		return JCourseListPage[JCourseTeacher]{}, "", err
	}
	items := make([]JCourseTeacher, 0, len(rawPage.Items))
	for _, r := range rawPage.Items {
		if r.ID <= 0 {
			return JCourseListPage[JCourseTeacher]{}, "", core.NewFailure(core.ErrResponse)
		}
		items = append(items, JCourseTeacher{
			ID:         r.ID,
			Name:       shared.CleanField(r.Name),
			Department: shared.CleanField(r.Department),
			Title:      shared.CleanField(r.Title),
		})
	}
	out := JCourseListPage[JCourseTeacher]{Items: items, Total: rawPage.Total, NextPage: rawPage.NextPage}
	text := shared.FormatRows(out.Items, out.NextPage, func(t JCourseTeacher) string {
		return strings.TrimRight(fmt.Sprintf("%d  %s  %s  %s", t.ID, t.Name, t.Department, t.Title), " ")
	})
	return out, text, nil
}
