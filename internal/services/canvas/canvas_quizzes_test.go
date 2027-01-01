package canvas

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasQuizzesOnlyListSettings(t *testing.T) {
	calls := 0
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		calls++
		q := req.URL.Query()
		if req.URL.Path != "/api/v1/courses/8/quizzes" || q.Get("per_page") != "50" || q.Has("include[]") || q.Has("search_term") {
			t.Fatal(req.URL)
		}
		switch q.Get("page") {
		case "":
			r := servicetest.JSON(200, `[{"id":1,"title":"其他课程项目"},{"id":22,"title":"Quiz https://oc.sjtu.edu.cn/files/23?verifier=secret-marker","quiz_type":"assignment",
			"question_count":7,"time_limit":20,"allowed_attempts":2,"published":true,"locked_for_user":true,
			"unlock_at":"2026-12-31T16:00:00Z","due_at":"2027-01-01T00:00:00Z","lock_at":"2027-01-01T01:00:00Z",
			"description":"secret-marker","access_code":"secret-marker","ip_filter":"secret-marker","questions":[{"body":"secret-marker"}],"html_url":"secret-marker"}]`)
			r.Header.Set("Link", `<https://oc.sjtu.edu.cn/api/v1/courses/8/quizzes?page=2&per_page=50>; rel="next"`)
			return r, nil
		case "2":
			return servicetest.JSON(200, `[{"id":23,"title":"Quiz 2","quiz_type":"practice_quiz","time_limit":null,"allowed_attempts":-1,"due_at":null,"locked_for_user":false}]`), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})
	q := CanvasCourseQuery{Course: 8, Query: "Ｑｕｉｚ", Limit: 1}
	p, text, err := c.ListCanvasQuizzes(t.Context(), q)
	dump, _ := json.Marshal(p)
	if err != nil || len(p.Items) != 1 || p.Items[0].ID != 22 || p.NextPage == nil || *p.NextPage != 2 || calls != 2 || strings.Contains(text+string(dump), "secret-marker") || p.Items[0].URL != canvasOrigin+"/courses/8/quizzes/22" {
		t.Fatal(p, text, calls, err)
	}
	for _, want := range []string{"计分测验", "开放 2027/01/01 00:00", "截止 2027/01/01 08:00", "关闭 2027/01/01 09:00", "限时 20 分钟", "7 题", "对本人锁定", "设定 2 次"} {
		if !strings.Contains(text, want) {
			t.Fatal(text, want)
		}
	}
	q.Page = *p.NextPage
	p, text, err = c.ListCanvasQuizzes(t.Context(), q)
	if err != nil || len(p.Items) != 1 || p.Items[0].ID != 23 || p.NextPage != nil || !strings.Contains(text, "不限尝试次数") || strings.Contains(text, "限时") || !strings.Contains(text, "未提供截止时间") || p.Items[0].TimeLimit != nil {
		t.Fatal(p, text, err)
	}
}

func TestCanvasQuizzesUnavailableOrMalformed(t *testing.T) {
	code, body, calls := 404, "", 0
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Path != "/api/v1/courses/8/quizzes" {
			t.Fatal(req.URL)
		}
		return servicetest.JSON(code, body), nil
	})
	for _, q := range []CanvasCourseQuery{{}, {Course: 8, Limit: 51}, {Course: 8, Page: -1}} {
		if _, _, err := c.ListCanvasQuizzes(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(err, calls)
		}
	}
	q := CanvasCourseQuery{Course: 8}
	if _, _, err := c.ListCanvasQuizzes(t.Context(), q); !core.IsFailureCode(err, core.ErrNotFound) || calls != 1 {
		t.Fatal(err, calls)
	}
	code = 200
	for _, s := range []string{`[{}]`, `[{"id":3,"title":"Q","due_at":"wrong"}]`, `[{"id":3,"title":"Q","allowed_attempts":-2}]`, `[{"id":3,"title":"Q","question_count":-1}]`} {
		body = s
		if p, text, err := c.ListCanvasQuizzes(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || len(p.Items) != 0 || text != "" {
			t.Fatal(p, text, err)
		}
	}
}
