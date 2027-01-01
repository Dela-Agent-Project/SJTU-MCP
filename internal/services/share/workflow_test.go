package share_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/share"
)

func TestShareCourseAndMaterials(t *testing.T) {
	ctx := t.Context()
	c := &services.Client{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}}
	var records []string
	for i := 1; i <= 20; i++ {
		records = append(records, fmt.Sprintf(`{"id":%d,"name":"讲义","material_type":{"name":"课件"},"points":0,"size":1024,"path":"secret-marker","user_id":1234567}`, i))
	}
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "api-v2.share.dyweb.sjtu.cn" || r.Header.Get("Auth") != "share-token" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "token") {
			t.Fatal("unexpected share request")
		}
		switch r.URL.Path {
		case "/api/v1/material-type":
			return servicetest.JSON(200, `{"code":200,"success":true,"data":[{"id":1}]}`), nil
		case "/api/v1/prompt/course":
			if r.URL.Query().Get("keyword") != "C++ & 算法" || len(r.URL.Query()) != 1 {
				t.Fatal(r.URL)
			}
			return servicetest.JSON(200, `{"code":200,"success":true,"data":[{"id":55,"name":"算法","material_count":999,"code":"CS001","path":"secret-marker"}]}`), nil
		case "/api/v1/material":
			if r.URL.RawQuery != "course_id=55" {
				t.Fatal(r.URL)
			}
			return servicetest.JSON(200, `{"code":200,"success":true,"data":{"classes":[{"id":77,"teacher":{"name":"王老师","email":"secret-marker"},"materials":[`+strings.Join(records, ",")+`]}],"unarchived":[{"id":1,"name":"讲义"},{"id":21,"name":"期末试卷","points":2,"like_count":4,"hate_count":0,"comment_count":3,"has_purchased":true,"file_name":"private/secret-marker.PDF","path":"secret-marker","description":"secret-marker"}]}}`), nil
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
	courses, courseText, err := c.Share().SearchShareCourses(ctx, share.ShareCourseQuery{Query: "C++ & 算法"})
	if err != nil || len(courses.Items) != 1 || courses.Items[0].ID != 55 || !strings.Contains(courseText, "CS001") {
		t.Fatal(courses, err)
	}
	first, text, err := c.Share().ListShareMaterials(ctx, share.ShareMaterialsQuery{Course: 55})
	if err != nil || first.Total != 21 || len(first.Items) != 20 || first.NextPage == nil || *first.NextPage != 2 || first.Items[0].URL != share.ShareOrigin+"/course/55/class/77/material/1" || !strings.Contains(text, "标价 0 积分") {
		t.Fatal(first, text, err)
	}
	last, lastText, err := c.Share().ListShareMaterials(ctx, share.ShareMaterialsQuery{Course: 55, Page: new(2)})
	if err != nil || len(last.Items) != 1 || last.Items[0].ID != 21 || last.Items[0].URL != share.ShareOrigin+"/course/55/material/21" || last.NextPage != nil || !strings.Contains(lastText, "已兑换") {
		t.Fatal(last, lastText, err)
	}
	row := last.Items[0]
	if row.Extension != ".pdf" || row.LikeCount == nil || *row.LikeCount != 4 || row.DislikeCount == nil || *row.DislikeCount != 0 || row.CommentCount == nil || *row.CommentCount != 3 || !strings.Contains(lastText, "点赞 4 · 点踩 0 · 评论 3") {
		t.Fatal("missing feedback in material list", row, lastText)
	}
	raw, _ := json.Marshal([]any{courses, first, last})
	for _, secret := range []string{"secret-marker", "1234567", "share-token"} {
		if strings.Contains(string(raw)+courseText+text+lastText, secret) {
			t.Fatal("unexpected disclosure", secret)
		}
	}
	for _, tc := range []struct {
		q     share.ShareMaterialsQuery
		count int
	}{
		{share.ShareMaterialsQuery{Course: 55, Query: "王老师"}, 20},
		{share.ShareMaterialsQuery{Course: 55, Class: new(77), Query: "课件"}, 20},
		{share.ShareMaterialsQuery{Course: 55, Unarchived: true, Query: "试卷"}, 1},
		{share.ShareMaterialsQuery{Course: 55, Class: new(77), Query: "试卷"}, 0},
	} {
		got, _, err := c.Share().ListShareMaterials(ctx, tc.q)
		if err != nil || got.Total != tc.count {
			t.Fatal(tc, got, err)
		}
	}
}
