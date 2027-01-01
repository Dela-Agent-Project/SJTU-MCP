package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestListMyJCourseReviewsAndRedaction(t *testing.T) {
	calls := 0
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.Path {
		case "/api/auth/me":
			if len(r.URL.Query()) != 0 {
				t.Fatal(r.URL)
			}
			return jsonResp(200, `{"id":4242,"username":"secret-user","email":"secret-user@sjtu.edu.cn","role":"user"}`), nil
		case "/api/user/4242/review":
			q := r.URL.Query()
			if q.Get("page") != "1" || q.Get("page_size") != "5" || q.Get("q") != "实验" ||
				q.Get("semester") != "2025-2026-1" || q.Get("rating") != "5" || q.Get("order_by") != "like_count" || q.Get("ascend") != "1" {
				t.Fatal("unexpected query", q)
			}
			return jsonResp(200, `{"page":1,"page_size":5,"total":6,"items":[{
				"id":88,"course_id":19,"semester":"2025-2026-1","rating":5,"score":"A+","content":"实验设计很清晰",
				"created_at":"2025-12-01T08:00:00Z","updated_at":"2025-12-02T08:00:00Z",
				"user_id":4242,"moderator_remark":"secret-marker",
				"vote":{"like_count":7,"my_vote":1},
				"course":{"id":19,"name":"数字逻辑","main_teacher":{"id":3,"name":"张老师"}}
			}]}`), nil
		default:
			t.Fatal("unexpected route", r.URL.Path)
			return nil, nil
		}
	})
	q := JCourseMyReviewsQuery{
		JCourseReviewSearch: JCourseReviewSearch{
			Query: "实验", Semester: "2025-2026-1", Rating: new(5),
			OrderBy: "like_count", Ascend: true, Page: 1, Limit: 5,
		},
	}
	res, text, err := c.ListMyJCourseReviews(t.Context(), q)
	if err != nil || calls != 2 || res.Total != 6 || res.NextPage == nil || *res.NextPage != 2 || len(res.Items) != 1 {
		t.Fatal(res, text, err, calls)
	}
	item := res.Items[0]
	if item.ID != 88 || item.CourseID != 19 || item.CourseName != "数字逻辑" || item.Teacher != "张老师" || item.Score != "A+" ||
		!strings.Contains(text, "本人发布的点评") || !strings.Contains(text, "数字逻辑") || !strings.Contains(text, "7 人赞同") {
		t.Fatal(item, text)
	}
	raw, _ := json.Marshal(res)
	for _, secret := range []string{"4242", "secret-user", "sjtu.edu.cn", "secret-marker", "my_vote", "fixture-jcourse"} {
		if strings.Contains(string(raw)+text, secret) {
			t.Fatalf("unexpected disclosure of %q", secret)
		}
	}
}

func TestGetMyJCoursePointsAndRedaction(t *testing.T) {
	pointBody := `{"total":12,"records":{"page":1,"page_size":2,"total":3,"items":[
		{"id":999,"user_id":4242,"reason":"review","amount":5,"description":"发布课程点评","created_at":"2026-01-10T04:00:00Z","extra":"secret-marker"},
		{"id":1000,"user_id":4242,"reason":"transfer","amount":-3,"description":"积分转出","created_at":"2026-01-11T04:00:00Z"}
	]}}`
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/auth/me":
			return jsonResp(200, `{"id":4242,"username":"secret-user","email":"secret@sjtu.edu.cn"}`), nil
		case "/api/user/4242/point":
			if r.URL.RawQuery != "page=1&page_size=2" {
				t.Fatal(r.URL.RawQuery)
			}
			return jsonResp(200, pointBody), nil
		default:
			t.Fatal(r.URL.Path)
			return nil, nil
		}
	})
	res, text, err := c.GetMyJCoursePoints(t.Context(), JCoursePointsQuery{Page: new(1), Limit: new(2)})
	if err != nil || res.Balance != 12 || res.RecordTotal != 3 || res.NextPage == nil || *res.NextPage != 2 || len(res.Items) != 2 {
		t.Fatal(res, text, err)
	}
	if res.Items[0].Reason != "review" || res.Items[0].Amount != 5 || res.Items[1].Amount != -3 ||
		!strings.Contains(text, "当前积分 12") || !strings.Contains(text, "+5  review") || !strings.Contains(text, "-3  transfer") {
		t.Fatal(res, text)
	}
	raw, _ := json.Marshal(res)
	for _, secret := range []string{"4242", "secret-user", "secret@sjtu.edu.cn", "secret-marker", "999", "fixture-jcourse"} {
		if strings.Contains(string(raw)+text, secret) {
			t.Fatalf("unexpected disclosure of %q", secret)
		}
	}

	pointBody = `{"total":0,"records":{"page":1,"page_size":2,"total":0,"items":[]}}`
	empty, emptyText, err := c.GetMyJCoursePoints(t.Context(), JCoursePointsQuery{Page: new(1), Limit: new(2)})
	if err != nil || empty.Balance != 0 || empty.RecordTotal != 0 || empty.NextPage != nil || empty.Items == nil || !strings.Contains(emptyText, "暂无积分变动记录") {
		t.Fatal(empty, emptyText, err)
	}
}

func TestJCoursePersonalValidationAndErrors(t *testing.T) {
	calls := 0
	meBody := `{"id":4242,"username":"ok"}`
	respBody := `{}`
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path == "/api/auth/me" {
			return jsonResp(200, meBody), nil
		}
		return jsonResp(200, respBody), nil
	})
	for _, q := range []JCourseMyReviewsQuery{
		{JCourseReviewSearch: JCourseReviewSearch{OrderBy: "invalid"}},
		{JCourseReviewSearch: JCourseReviewSearch{Rating: new(0)}},
		{JCourseReviewSearch: JCourseReviewSearch{Rating: new(6)}},
		{JCourseReviewSearch: JCourseReviewSearch{Page: -1}},
		{JCourseReviewSearch: JCourseReviewSearch{Limit: 51}},
		{JCourseReviewSearch: JCourseReviewSearch{Query: "   "}},
		{JCourseReviewSearch: JCourseReviewSearch{Semester: "  "}},
	} {
		if _, _, err := c.ListMyJCourseReviews(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err, calls)
		}
	}
	for _, q := range []JCoursePointsQuery{{Page: new(0)}, {Page: new(10001)}, {Limit: new(0)}, {Limit: new(51)}} {
		if p, text, err := c.GetMyJCoursePoints(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || p != nil || text != "" || calls != 0 {
			t.Fatal(q, p, text, err, calls)
		}
	}
	// Broken /api/auth/me response must reject before querying user endpoints.
	meBody = `{"id":0,"username":""}`
	if _, _, err := c.GetMyJCoursePoints(t.Context(), JCoursePointsQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	meBody = `{"id":4242,"username":"ok"}`
	// Broken point payloads
	for _, respBody = range []string{
		`{}`,
		`{"total":5}`,
		`{"total":5,"records":{"page":2,"page_size":10,"total":0,"items":[]}}`,
		`{"total":5,"records":{"page":1,"page_size":10,"total":1,"items":[{"reason":"","amount":1}]}}`,
		`{"total":5,"records":{"page":1,"page_size":10,"total":1,"items":[{"reason":"review"}]}}`,
	} {
		if p, text, err := c.GetMyJCoursePoints(t.Context(), JCoursePointsQuery{}); p != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(respBody, p, text, err)
		}
	}
	// Broken review payloads (mismatched rating / page_size)
	for _, respBody = range []string{
		`{"page":1,"page_size":10,"total":1,"items":[{"id":1,"course_id":2,"rating":3}]}`,
		`{"page":1,"page_size":5,"total":0,"items":[]}`,
	} {
		if _, _, err := c.ListMyJCourseReviews(t.Context(), JCourseMyReviewsQuery{JCourseReviewSearch: JCourseReviewSearch{Rating: new(5)}}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(respBody, err)
		}
	}
}
