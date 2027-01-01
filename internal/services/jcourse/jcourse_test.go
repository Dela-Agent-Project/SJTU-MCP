package jcourse

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func jcourseFixture(t *testing.T, transport servicetest.Transport) *Client {
	t.Helper()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(t.Context(), core.ServiceJCourse, "fixture-jcourse"); err != nil {
		t.Fatal(err)
	}
	client := core.NewManualHTTPClient()
	client.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "course.sjtu.plus" || !strings.HasPrefix(r.URL.Path, "/api/") || r.Header.Get("Authorization") != "Bearer fixture-jcourse" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "fixture-jcourse") {
			t.Fatal("unexpected jCourse request")
		}
		return transport(r)
	})
	return &Client{Session: account.Session{Store: store, HTTP: client}}
}

func TestMyJCourseListsAndTerms(t *testing.T) {
	const course = `{"id":9,"name":"数据结构","last_semester":"2026-2027-1","main_teacher":{"id":12,"name":"教师甲"}}`
	wantURI := "/api/course/enrolled"
	data := `[{"id":234567,"course":` + course + `,"semester":"2024-2025-2","created_at":"secret-marker"},{"course":` + course + `,"semester":"2025-2026-1"}]`
	calls := 0
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.RequestURI() != wantURI {
			t.Fatalf("got %q want %q", r.URL.RequestURI(), wantURI)
		}
		return servicetest.JSON(200, data), nil
	})
	q := JCoursePersonalQuery{Kind: "enrolled", Limit: new(1)}
	p, text, err := c.MyJCourseCourses(t.Context(), q)
	if err != nil || len(p.Items) != 1 || p.Total != 2 || p.NextPage == nil || *p.NextPage != 2 || p.Items[0].Semester != "2024-2025-2" || p.Items[0].Course.Teacher != "教师甲" || !strings.Contains(text, "教务网") {
		t.Fatal(p, text, err)
	}
	raw, _ := json.Marshal(p)
	for _, s := range []string{"234567", "secret-marker", "fixture-jcourse", "2026-2027-1", "2025-2026-1"} {
		if strings.Contains(string(raw)+text, s) {
			t.Fatalf("unexpected field %s", s)
		}
	}
	q.Page = new(2)
	p, _, err = c.MyJCourseCourses(t.Context(), q)
	if err != nil || p.Total != 2 || len(p.Items) != 1 || p.Items[0].Semester != "2025-2026-1" || p.NextPage != nil {
		t.Fatal(p, err)
	}
	q.Page, q.Semester = new(1), new("2025-2026-1")
	p, text, err = c.MyJCourseCourses(t.Context(), q)
	if err != nil || p.Total != 1 || len(p.Items) != 1 || !strings.Contains(text, "本人选课学期 2025-2026-1") || p.NextPage != nil {
		t.Fatal(p, text, err)
	}
	data = "[]"
	p, text, err = c.MyJCourseCourses(t.Context(), q)
	if err != nil || p.Items == nil || p.Total != 0 || !strings.Contains(text, "没有匹配") {
		t.Fatal(p, text, err)
	}
	data = `{"items":[` + course + `],"page":2,"page_size":1,"total":3}`
	for _, kind := range []string{"followed", "ignored"} {
		wantURI = "/api/course/" + kind + "?page=2&page_size=1"
		p, text, err = c.MyJCourseCourses(t.Context(), JCoursePersonalQuery{Kind: kind, Page: new(2), Limit: new(1)})
		if err != nil || p.Kind != kind || p.Total != 3 || p.NextPage == nil || *p.NextPage != 3 || len(p.Items) != 1 || p.Items[0].Semester != "" || p.Items[0].Course.ID != 9 || !strings.Contains(text, "数据结构") {
			t.Fatal(p, text, err)
		}
	}
	if calls != 6 {
		t.Fatalf("want one GET per list, got %d", calls)
	}
}

func TestMyJCourseRejectsAmbiguousAndBrokenLists(t *testing.T) {
	calls := 0
	data := ""
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		return servicetest.JSON(200, data), nil
	})
	for _, q := range []JCoursePersonalQuery{{}, {Kind: "../auth"}, {Kind: "enrolled", Semester: new("  ")}, {Kind: "ignored", Semester: new("2025-2026-1")}, {Kind: "ignored", Limit: new(0)}, {Kind: "enrolled", Page: new(0)}, {Kind: "enrolled", Limit: new(51)}, {Kind: "followed", Page: new(-1)}} {
		if p, text, err := c.MyJCourseCourses(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || p != nil || text != "" || calls != 0 {
			t.Fatal(q, p, text, err, calls)
		}
	}
	for _, data = range []string{`null`, `{}`, `[{"course":{"id":1,"name":"A"}}]`, `[{"semester":"2025-2026-1"}]`, `[{"semester":"2025-2026-1","course":{"id":1,"name":"private"}},null]`} {
		if p, text, err := c.MyJCourseCourses(t.Context(), JCoursePersonalQuery{Kind: "enrolled"}); p != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(p, text, err)
		}
	}
	data = `{"items":[{"id":2,"name":"A"}],"page":1,"page_size":10,"total":3}`
	if p, text, err := c.MyJCourseCourses(t.Context(), JCoursePersonalQuery{Kind: "followed", Limit: new(1)}); p != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(p, text, err)
	}
	data = `{"items":[{"id":2}],"page":1,"page_size":10,"total":1}`
	if p, text, err := c.MyJCourseCourses(t.Context(), JCoursePersonalQuery{Kind: "ignored"}); p != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(p, text, err)
	}
}

func TestJCourseReviewSourcesAndRedaction(t *testing.T) {
	wantPath := "/api/course/9/review"
	row := `{"id":72,"course_id":9,"semester":"2025-2026-1","rating":4,"score":"A","content":"小组项目","created_at":"2025-08-31T16:00:00Z","updated_at":"2025-09-01T16:00:00Z",
	"user_id":987654,"vote":{"like_count":12,"my_vote":1},"moderator_remark":"secret-marker","course":{"id":9,"name":"计算机","main_teacher":{"name":"教师甲"}}}`
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/course/9/review/filter":
			return servicetest.JSON(200, `{"semesters":[{"name":"2025-2026-1","count":5}],"ratings":[{"name":"4","count":2},{"name":"2","count":0}]}`), nil
		case "/api/review/72":
			if len(q) != 0 {
				t.Fatal(q)
			}
			return servicetest.JSON(200, row), nil
		case "/api/course/9/review", "/api/review", "/api/review/followed":
			if r.URL.Path != wantPath {
				t.Fatalf("got %s want %s", r.URL.Path, wantPath)
			}
			if q.Get("rating") != "4" || q.Get("order_by") != "like_count" || q.Get("q") != "项目" || q.Get("semester") != "2025-2026-1" || q.Get("ascend") != "1" {
				t.Fatal(q)
			}
			value := row
			if wantPath == "/api/course/9/review" {
				if start, _, ok := strings.Cut(row, `,"course":`); ok {
					value = start + "}"
				}
			}
			return servicetest.JSON(200, `{"page":1,"page_size":10,"total":1,"items":[`+value+`]}`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	options, text, err := c.JCourseFilters(t.Context(), JCourseFiltersQuery{Scope: "reviews", Course: new(9)})
	if err != nil || len(options.Groups) != 2 || !strings.Contains(text, "2（0）") {
		t.Fatal(options, text, err)
	}
	q := JCourseReviewSearch{Rating: new(4), Query: "项目", Semester: "2025-2026-1", OrderBy: "like_count", Ascend: true}
	list, text, err := c.ListJCourseReviews(t.Context(), JCourseReviewsQuery{Course: 9, JCourseReviewSearch: q})
	raw, _ := json.Marshal(list)
	if err != nil || len(list.Items) != 1 || list.Items[0].CourseName != "" || !strings.Contains(text, "自报成绩 A") || !strings.Contains(text, "12 人赞同") || !strings.Contains(text, "更新 2025/09/02 00:00") {
		t.Fatal(list, text, err)
	}
	for _, v := range []string{"user_id", "987654", "my_vote", "moderator_remark", "secret-marker"} {
		if strings.Contains(text+string(raw), v) {
			t.Fatal(text, string(raw))
		}
	}
	for _, follow := range []bool{false, true} {
		wantPath = "/api/review"
		if follow {
			wantPath += "/followed"
		}
		p, text, err := c.SearchJCourseReviews(t.Context(), JCourseFeedQuery{FollowedOnly: follow, JCourseReviewSearch: q})
		if err != nil || len(p.Items) != 1 || p.Items[0].CourseName != "计算机" || strings.Contains(text, "本人关注") != follow || strings.Contains(text, "已忽略") == follow {
			t.Fatal(p, text, err)
		}
	}
	wantPath = "/api/course/9/review"
	row = strings.Replace(row, "小组项目", strings.Repeat("字", 12005), 1)
	item, text, err := c.GetJCourseReview(t.Context(), JCourseReviewQuery{ID: 72})
	if err != nil || item.CourseID != 9 || len([]rune(item.Content)) != 12001 || strings.Contains(text, "secret-marker") {
		t.Fatal(err)
	}
	list, _, err = c.ListJCourseReviews(t.Context(), JCourseReviewsQuery{Course: 9, JCourseReviewSearch: q})
	if err != nil || len(list.Items) != 1 || len([]rune(list.Items[0].Content)) != 4001 {
		t.Fatal(err)
	}
	row = `{"id":72,"course_id":9,"rating":4,"course":{"id":8}}`
	if p, _, err := c.GetJCourseReview(t.Context(), JCourseReviewQuery{ID: 72}); p != nil || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(p, err)
	}
	row = `{"id":73,"course_id":8,"rating":4,"semester":"2025-2026-1"}`
	if p, _, err := c.GetJCourseReview(t.Context(), JCourseReviewQuery{ID: 72}); p != nil || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(p, err)
	}
	if p, _, err := c.ListJCourseReviews(t.Context(), JCourseReviewsQuery{Course: 9, JCourseReviewSearch: q}); len(p.Items) > 0 || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(p, err)
	}
}

func TestJCourseOptionsAndCombinedFilters(t *testing.T) {
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/course/filter":
			if len(q) != 0 {
				t.Fatal(q)
			}
			return servicetest.JSON(200, `{"departments":[{"name":"数学科学学院","count":5}],"credits":[{"name":"2.5","count":4}],"categories":[{"name":"CORE","count":2}],"target_years":[{"name":"2026","count":7}],"languages":[{"name":"中文","count":2}],"semesters":[{"name":"2025-2026-1","count":2}],"private":"secret-marker"}`), nil
		case "/api/teacher/filter":
			return servicetest.JSON(200, `{"departments":null,"titles":[{"name":"教授","count":10}]}`), nil
		case "/api/teacher/23/course":
			if q.Get("department") != "数学科学学院" || q.Get("language") != "中文" || q.Get("q") != "数学" || q.Get("credit") != "2.5" || q.Get("ascend") != "1" || q.Get("has_review") != "0" || q.Get("order_by") != "rating_count" ||
				strings.Join(q["target_years"], ",") != "2025,2026" || strings.Join(q["categories"], ",") != "CORE,A&B" || q.Has("B") {
				t.Fatal(q)
			}
			return servicetest.JSON(200, `{"page":1,"page_size":10,"total":12,"items":[{"id":55,"name":"数学","credit":2.5,"language":"中文","categories":["CORE"],"target_years":["2026"],"main_teacher":{"id":23,"name":"某老师"}}]}`), nil
		case "/api/teacher/":
			if q.Get("title") != "教授" || q.Get("department") != "数学科学学院" {
				t.Fatal(q)
			}
			return servicetest.JSON(200, `{"page":1,"page_size":10,"total":0,"items":[]}`), nil
		case "/api/course/":
			if r.URL.RawQuery != "page=1&page_size=10" {
				t.Fatal(q)
			}
			return servicetest.JSON(200, `{"page":1,"page_size":10,"total":0,"items":[]}`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	opts, text, err := c.JCourseFilters(t.Context(), JCourseFiltersQuery{Query: "ｃｏｒｅ"})
	if err != nil || len(opts.Groups) != 1 || opts.Groups[0].Parameter != "categories" || !strings.Contains(text, "CORE（2）") || strings.Contains(text, "secret-marker") {
		t.Fatal(opts, text, err)
	}
	opts, text, err = c.JCourseFilters(t.Context(), JCourseFiltersQuery{Scope: "teachers", Query: "职称"})
	if err != nil || len(opts.Groups) != 1 || opts.Groups[0].Options[0].Name != "教授" {
		t.Fatal(opts, text, err)
	}
	q := JCourseCoursesQuery{Query: "数学", Teacher: 23, Department: "数学科学学院", Credit: new(2.5), HasReview: new(false), Language: "中文", Categories: []string{"CORE", "A&B"}, TargetYears: []string{"2025", "2026"}, OrderBy: "rating_count", Ascend: true}
	result, text, err := c.SearchJCourseCourses(t.Context(), q)
	if err != nil || len(result.Items) != 1 || result.NextPage == nil || *result.NextPage != 2 || result.Items[0].TeacherID != 23 || !strings.Contains(text, "2.5 学分  中文  CORE  面向年级 2026") {
		t.Fatal(result, text, err)
	}
	if _, _, err := c.SearchJCourseCourses(t.Context(), JCourseCoursesQuery{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.SearchJCourseTeachers(t.Context(), JCourseTeachersQuery{Title: "教授", Department: q.Department}); err != nil {
		t.Fatal(err)
	}
}

func TestJCourseBadFilters(t *testing.T) {
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/course/filter" {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(200, `{"departments":[{"name":"test","count":-1}],"credits":[],"categories":[],"target_years":[],"languages":[],"semesters":[]}`), nil
	})
	for _, q := range []JCourseCoursesQuery{{OrderBy: "rating_avg"}, {Credit: new(-1.0)}, {TargetYears: []string{"2026", ""}}, {Categories: []string{" "}}} {
		if _, _, err := c.SearchJCourseCourses(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	if _, _, err := c.JCourseFilters(t.Context(), JCourseFiltersQuery{Scope: "other"}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	if _, _, err := c.JCourseFilters(t.Context(), JCourseFiltersQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}

func TestJCourseHotAndTrend(t *testing.T) {
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.RequestURI() {
		case "/api/course/hot?limit=5&period=week":
			return servicetest.JSON(200, `{"period":"week","period_key":"2026-53","items":[
			{"score":121,"course":{"id":8,"code":"CS","name":"程序设计","rating":{"avg":3.5,"count":2,"score":1.2},"main_teacher":{"id":1,"name":"老师"},"my_review":"secret-marker"}},
			{"score":42,"course":{"id":9,"name":"测试","rating":{"count":0,"avg":0}}}]}`), nil
		case "/api/course/hot?limit=1&period=month":
			return servicetest.JSON(200, `{"period":"month","period_key":"2027-01","items":[]}`), nil
		case "/api/course/8/review/trend":
			return servicetest.JSON(200, `[{"semester":"2025-2026-1","avg":4.5,"count":2,"my_vote":"secret-marker"},{"semester":"2025-2026-2","avg":4.25,"count":8}]`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	list, text, err := c.JCourseHot(t.Context(), JCourseHotQuery{})
	raw, _ := json.Marshal(list)
	if err != nil || len(list.Items) != 2 || list.Items[0].ActivityScore != 121 || list.Items[1].Course.Average != nil || !strings.Contains(text, "活跃分 121") || !strings.Contains(text, "平均星级 3.50 / 5（2 条）  综合分 1.20") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(list, text, err)
	}
	list, text, err = c.JCourseHot(t.Context(), JCourseHotQuery{Period: "month", Limit: new(1)})
	if err != nil || len(list.Items) != 0 || !strings.Contains(text, "月榜") {
		t.Fatal(list, text, err)
	}
	p, text, err := c.JCourseTrend(t.Context(), 8)
	raw, _ = json.Marshal(p)
	if err != nil || len(p.Items) != 2 || p.Items[0].Average != 4.5 || p.URL != jcourseOrigin+"/course/8" || !strings.Contains(text, "4.25 / 5（8 条）") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
}

func TestJCourseTrendArgumentsAndErrors(t *testing.T) {
	body, calls := "", 0
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) { calls++; return servicetest.JSON(200, body), nil })
	for _, q := range []JCourseHotQuery{{Period: "daily"}, {Limit: new(0)}, {Limit: new(51)}} {
		if _, _, err := c.JCourseHot(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(err, calls)
		}
	}
	if _, _, err := c.JCourseTrend(t.Context(), 0); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
		t.Fatal(err, calls)
	}
	for _, s := range []string{`{}`, `{"period":"month","period_key":"2025-01","items":[]}`, `{"period":"week","period_key":"2025-57","items":[]}`,
		`{"period":"week","period_key":"2025-01","items":[{"course":{"id":1,"name":"x"}}]}`,
		`{"period":"week","period_key":"2025-01","items":[{"course":{"id":1,"name":"x","rating":{"count":2}},"score":1}]}`,
		`{"period":"week","period_key":"2025-01","items":[{"course":{"id":1,"name":"x","rating":{"count":2,"avg":6}},"score":1}]}`} {
		body = s
		if p, text, err := c.JCourseHot(t.Context(), JCourseHotQuery{}); !core.IsFailureCode(err, core.ErrResponse) || p != nil || text != "" {
			t.Fatal(p, text, err)
		}
	}
	for _, s := range []string{`{}`, `[{"semester":"学期","avg":5.5,"count":1}]`, `[{"semester":"a","avg":4,"count":1},{"semester":"a","avg":3,"count":1}]`} {
		body = s
		if p, _, err := c.JCourseTrend(t.Context(), 1); !core.IsFailureCode(err, core.ErrResponse) || p != nil {
			t.Fatal(p, err)
		}
	}
	for _, s := range []string{`[]`, `null`} {
		body = s
		if p, text, err := c.JCourseTrend(t.Context(), 1); err != nil || len(p.Items) != 0 || !strings.Contains(text, "未返回分学期评价") {
			t.Fatal(p, text, err)
		}
	}
}
