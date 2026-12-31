package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const jcourseOrigin = "https://course.sjtu.plus"

func (c *Client) jcourseGet(ctx context.Context, key, relPath string, params map[string]string) ([]byte, error) {
	u, err := url.Parse(jcourseOrigin + "/api/" + relPath)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	body, _, err := c.GetJSON(ctx, u, map[string]string{"Authorization": "Bearer " + key})
	return body, err
}

// CheckJCourse verifies a JCourse personal API key online.
func (c *Client) CheckJCourse(ctx context.Context, key string) error {
	body, err := c.jcourseGet(ctx, key, "auth/me", nil)
	if err != nil {
		return err
	}
	var me struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(body, &me); err != nil || me.ID <= 0 || me.Username == "" {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

type rawJCourseTeacher struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Department string `json:"department"`
	Title      string `json:"title"`
}

type rawJCourseRating struct {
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
	ID           int      `json:"id"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Teacher      string   `json:"teacher,omitempty"`
	TeacherID    int      `json:"teacherId,omitempty"`
	Department   string   `json:"department,omitempty"`
	Credits      *float64 `json:"credits,omitempty"`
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

// JCourseReview is a student course review.
type JCourseReview struct {
	ID        int     `json:"id"`
	CourseID  int     `json:"course_id"`
	Semester  string  `json:"semester,omitempty"`
	Rating    float64 `json:"rating"`
	Score     string  `json:"score,omitempty"`
	Content   string  `json:"content"`
	CreatedAt string  `json:"created_at,omitempty"`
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
	if r.ID <= 0 {
		return JCourseSummary{}, false
	}
	var teacher string
	var teacherID int
	if r.MainTeacher != nil {
		teacher = CleanField(r.MainTeacher.Name)
		teacherID = r.MainTeacher.ID
	}
	var avg *float64
	count := 0
	if r.Rating != nil {
		count = r.Rating.Count
		if count > 0 {
			avg = r.Rating.Avg
		}
	}
	return JCourseSummary{
		ID:           r.ID,
		Code:         CleanField(r.Code),
		Name:         CleanField(r.Name),
		Teacher:      teacher,
		TeacherID:    teacherID,
		Department:   CleanField(r.Department),
		Credits:      r.Credit,
		LastSemester: CleanField(r.LastSemester),
		Average:      avg,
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
		rating = fmt.Sprintf("评分 %.2f / 5", *item.Average)
	}
	return fmt.Sprintf("%d  %s %s  %s  %s（%d 条）", item.ID, item.Code, item.Name, teacher, rating, item.Count)
}

func jcourseListPage[T any](
	ctx context.Context,
	c *Client,
	relPath string,
	queryText string,
	pageNum int,
	limitNum int,
	filters map[string]string,
) (JCourseListPage[T], error) {
	page, err := ValidatePage(pageNum)
	if err != nil {
		return JCourseListPage[T]{}, err
	}
	limit, err := ValidateLimit(limitNum, 10, 50)
	if err != nil {
		return JCourseListPage[T]{}, err
	}
	params := map[string]string{
		"page":      strconv.Itoa(page),
		"page_size": strconv.Itoa(limit),
	}
	if queryText != "" {
		kw, kwErr := ValidateKeyword(queryText)
		if kwErr != nil {
			return JCourseListPage[T]{}, kwErr
		}
		params["q"] = kw
	}
	for k, v := range filters {
		if v != "" {
			kw, kwErr := ValidateKeyword(v)
			if kwErr != nil {
				return JCourseListPage[T]{}, kwErr
			}
			params[k] = kw
		}
	}
	return core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (JCourseListPage[T], error) {
		body, err := c.jcourseGet(ctx, key, relPath, params)
		if err != nil {
			return JCourseListPage[T]{}, err
		}
		var env struct {
			Items    json.RawMessage `json:"items"`
			Total    *int            `json:"total"`
			Page     *int            `json:"page"`
			PageSize *int            `json:"page_size"`
		}
		if err := json.Unmarshal(body, &env); err != nil ||
			env.Total == nil || *env.Total < 0 ||
			env.Page == nil || *env.Page != page ||
			env.PageSize == nil || *env.PageSize <= 0 ||
			len(env.Items) == 0 || env.Items[0] != '[' {
			return JCourseListPage[T]{}, core.NewFailure(core.ErrResponse)
		}
		var items []T
		if err := json.Unmarshal(env.Items, &items); err != nil {
			return JCourseListPage[T]{}, core.NewFailure(core.ErrResponse)
		}
		var nextPage *int
		if (*env.Page)*(*env.PageSize) < *env.Total {
			n := page + 1
			nextPage = &n
		}
		return JCourseListPage[T]{Items: items, Total: *env.Total, NextPage: nextPage}, nil
	})
}

// JCourseCoursesQuery filters search_jcourse_courses.
type JCourseCoursesQuery struct {
	Query      string `json:"query,omitempty"`
	Department string `json:"department,omitempty"`
	Teacher    int    `json:"teacher,omitempty"`
	Page       int    `json:"page,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

// SearchJCourseCourses searches courses or lists courses taught by a specific teacher ID.
func (c *Client) SearchJCourseCourses(ctx context.Context, q JCourseCoursesQuery) (JCourseListPage[JCourseSummary], string, error) {
	if q.Teacher < 0 {
		return JCourseListPage[JCourseSummary]{}, "", core.NewFailure(core.ErrUsage)
	}
	if q.Teacher > 0 && (q.Query != "" || q.Department != "") {
		return JCourseListPage[JCourseSummary]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := "course/"
	if q.Teacher > 0 {
		path = fmt.Sprintf("teacher/%d/course", q.Teacher)
	}
	rawPage, err := jcourseListPage[rawJCourseCourse](ctx, c, path, q.Query, q.Page, q.Limit, map[string]string{"department": q.Department})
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
	return out, FormatRows(out.Items, out.NextPage, jcourseLine), nil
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
			semesters = append(semesters, CleanField(o.Semester))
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
	credits := "未知"
	if detail.Credits != nil {
		credits = strconv.FormatFloat(*detail.Credits, 'f', -1, 64)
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
		fmt.Sprintf("%s  %s 学分", detail.Department, credits),
		"开课学期  " + semText,
		"一至五星人数  " + distText,
		detail.URL,
	}
	for _, alt := range detail.Alternatives {
		lines = append(lines, "同课号  "+jcourseLine(alt))
	}
	return detail, strings.Join(lines, "\n"), nil
}

// JCourseReviewsQuery filters list_jcourse_reviews.
type JCourseReviewsQuery struct {
	Course   int    `json:"course"`
	Query    string `json:"query,omitempty"`
	Semester string `json:"semester,omitempty"`
	Page     int    `json:"page,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

// ListJCourseReviews lists student reviews for a JCourse course.
func (c *Client) ListJCourseReviews(ctx context.Context, q JCourseReviewsQuery) (JCourseListPage[JCourseReview], string, error) {
	if q.Course <= 0 {
		return JCourseListPage[JCourseReview]{}, "", core.NewFailure(core.ErrUsage)
	}
	rawPage, err := jcourseListPage[JCourseReview](ctx, c, fmt.Sprintf("course/%d/review", q.Course), q.Query, q.Page, q.Limit, map[string]string{"semester": q.Semester})
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	for i := range rawPage.Items {
		if rawPage.Items[i].ID <= 0 || rawPage.Items[i].CourseID != q.Course {
			return JCourseListPage[JCourseReview]{}, "", core.NewFailure(core.ErrResponse)
		}
		rawPage.Items[i].Semester = CleanField(rawPage.Items[i].Semester)
		rawPage.Items[i].Score = CleanField(rawPage.Items[i].Score)
		rawPage.Items[i].Content = CleanText(rawPage.Items[i].Content, 4000)
		rawPage.Items[i].CreatedAt = CleanField(rawPage.Items[i].CreatedAt)
	}
	text := FormatRows(rawPage.Items, rawPage.NextPage, func(r JCourseReview) string {
		score := ""
		if r.Score != "" {
			score = "  自报成绩 " + r.Score
		}
		return fmt.Sprintf("%s  %v 星%s\n%s", r.Semester, r.Rating, score, r.Content)
	})
	return rawPage, text, nil
}

// JCourseTeachersQuery filters search_jcourse_teachers.
type JCourseTeachersQuery struct {
	Query      string `json:"query,omitempty"`
	Department string `json:"department,omitempty"`
	Page       int    `json:"page,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

// SearchJCourseTeachers searches teachers by name or department.
func (c *Client) SearchJCourseTeachers(ctx context.Context, q JCourseTeachersQuery) (JCourseListPage[JCourseTeacher], string, error) {
	rawPage, err := jcourseListPage[rawJCourseTeacher](ctx, c, "teacher/", q.Query, q.Page, q.Limit, map[string]string{"department": q.Department})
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
			Name:       CleanField(r.Name),
			Department: CleanField(r.Department),
			Title:      CleanField(r.Title),
		})
	}
	out := JCourseListPage[JCourseTeacher]{Items: items, Total: rawPage.Total, NextPage: rawPage.NextPage}
	text := FormatRows(out.Items, out.NextPage, func(t JCourseTeacher) string {
		return strings.TrimRight(fmt.Sprintf("%d  %s  %s  %s", t.ID, t.Name, t.Department, t.Title), " ")
	})
	return out, text, nil
}
