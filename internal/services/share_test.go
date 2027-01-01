package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestShareCourseAndMaterials(t *testing.T) {
	ctx := t.Context()
	c := &Client{Store: &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}}
	var records []string
	for i := 1; i <= 20; i++ {
		records = append(records, fmt.Sprintf(`{"id":%d,"name":"讲义","material_type":{"name":"课件"},"points":0,"size":1024,"path":"secret-marker","user_id":1234567}`, i))
	}
	c.HTTP = &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "api-v2.share.dyweb.sjtu.cn" || r.Header.Get("Auth") != "share-token" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "token") {
			t.Fatal("unexpected share request")
		}
		switch r.URL.Path {
		case "/api/v1/material-type":
			return jsonResp(200, `{"code":200,"success":true,"data":[{"id":1}]}`), nil
		case "/api/v1/prompt/course":
			if r.URL.Query().Get("keyword") != "C++ & 算法" || len(r.URL.Query()) != 1 {
				t.Fatal(r.URL)
			}
			return jsonResp(200, `{"code":200,"success":true,"data":[{"id":55,"name":"算法","material_count":999,"code":"CS001","path":"secret-marker"}]}`), nil
		case "/api/v1/material":
			if r.URL.RawQuery != "course_id=55" {
				t.Fatal(r.URL)
			}
			return jsonResp(200, `{"code":200,"success":true,"data":{"classes":[{"id":77,"teacher":{"name":"王老师","email":"secret-marker"},"materials":[`+strings.Join(records, ",")+`]}],"unarchived":[{"id":1,"name":"讲义"},{"id":21,"name":"期末试卷","points":2,"has_purchased":true,"file_name":"secret-marker","path":"secret-marker","description":"secret-marker"}]}}`), nil
		}
		t.Fatal("unexpected route", r.URL.Path)
		return nil, nil
	})}
	if err := c.Store.SaveToken(ctx, core.ServiceActivity, "different-token"); err != nil {
		t.Fatal(err)
	}
	if err := c.LoginToken(ctx, core.ServiceShare, "share-token"); err != nil {
		t.Fatal(err)
	}
	courses, courseText, err := c.SearchShareCourses(ctx, ShareCourseQuery{Query: "C++ & 算法"})
	if err != nil || len(courses.Items) != 1 || courses.Items[0].ID != 55 || !strings.Contains(courseText, "CS001") {
		t.Fatal(courses, err)
	}
	first, text, err := c.ListShareMaterials(ctx, ShareMaterialsQuery{Course: 55})
	if err != nil || first.Total != 21 || len(first.Items) != 20 || first.NextPage == nil || *first.NextPage != 2 || first.Items[0].URL != shareOrigin+"/course/55/class/77/material/1" || !strings.Contains(text, "标价 0 积分") {
		t.Fatal(first, text, err)
	}
	last, lastText, err := c.ListShareMaterials(ctx, ShareMaterialsQuery{Course: 55, Page: new(2)})
	if err != nil || len(last.Items) != 1 || last.Items[0].ID != 21 || last.Items[0].URL != shareOrigin+"/course/55/material/21" || last.NextPage != nil || !strings.Contains(lastText, "已兑换") {
		t.Fatal(last, lastText, err)
	}
	raw, _ := json.Marshal([]any{courses, first, last})
	for _, secret := range []string{"secret-marker", "1234567", "share-token"} {
		if strings.Contains(string(raw)+courseText+text+lastText, secret) {
			t.Fatal("unexpected disclosure", secret)
		}
	}
	for _, tc := range []struct {
		q     ShareMaterialsQuery
		count int
	}{
		{ShareMaterialsQuery{Course: 55, Query: "王老师"}, 20},
		{ShareMaterialsQuery{Course: 55, Class: new(77), Query: "课件"}, 20},
		{ShareMaterialsQuery{Course: 55, Unarchived: true, Query: "试卷"}, 1},
		{ShareMaterialsQuery{Course: 55, Class: new(77), Query: "试卷"}, 0},
	} {
		got, _, err := c.ListShareMaterials(ctx, tc.q)
		if err != nil || got.Total != tc.count {
			t.Fatal(tc, got, err)
		}
	}
}

func TestShareRejectsInvalidData(t *testing.T) {
	ctx := t.Context()
	c := &Client{Store: &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}}
	if err := c.Store.SaveToken(ctx, core.ServiceShare, "fixture"); err != nil {
		t.Fatal(err)
	}
	var body string
	calls := 0
	c.HTTP = &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if body == "redirect" {
			resp := jsonResp(302, "")
			resp.Header.Set("Location", "https://example.org/?secret-marker")
			return resp, nil
		}
		return jsonResp(200, body), nil
	})}
	for _, q := range []ShareMaterialsQuery{{}, {Course: 1, Class: new(0)}, {Course: 1, Class: new(1), Unarchived: true}, {Course: 1, Page: new(0)}} {
		if _, _, err := c.ListShareMaterials(ctx, q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err)
		}
	}
	for _, body = range []string{"redirect", `{"code":200,"success":false,"data":[],"message":"secret-marker"}`, `{"code":200,"success":true,"data":[]}`, `{"code":200,"success":true,"data":{}}`, `{"code":200,"success":true,"data":{"unarchived":[{"id":1,"course_id":99,"name":"wrong"}]}}`, `{"code":200,"success":true,"data":{"classes":[{"id":1,"materials":[{"id":1,"name":"wrong","points":-1}]}]}}`} {
		before := calls
		got, text, err := c.ListShareMaterials(ctx, ShareMaterialsQuery{Course: 1})
		if err == nil || got != nil || text != "" || strings.Contains(err.Error(), "secret-marker") || calls != before+1 {
			t.Fatal(got, text, err)
		}
	}
	body = `{"code":401,"success":false,"data":null}`
	if _, _, err := c.SearchShareCourses(ctx, ShareCourseQuery{Query: "课"}); !core.IsFailureCode(err, core.ErrExpired) {
		t.Fatal(err)
	}
}
