package activity_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestSecondClassroomWorkflow(t *testing.T) {
	const private = "private-marker"
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	calls := 0
	c := &services.Client{Store: store, HTTP: &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "activity.sjtu.edu.cn" || r.Header.Get("Authorization") != "Bearer activity-secret" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "secret") {
			t.Fatal("unexpected activity request")
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/v1/profile":
			return servicetest.JSON(200, `{"code":200,"data":{"id":23456,"name":"private-marker"}}`), nil
		case "/api/v1/system/activity_type":
			if q.Get("isAll") != "true" {
				t.Fatal(q)
			}
			return servicetest.JSON(200, `{"code":200,"data":[{"id":1,"label":"讲座","visible_orgs":["private-marker"]}]}`), nil
		case "/api/v1/activity/list/home":
			if q.Get("per_page") != "20" || q.Get("page") != "2" || q.Get("activity_type_id") != "3" || q.Get("time_sort") != "desc" || q.Get("can_apply_with_quota") != "true" || len(q) != 5 {
				t.Fatal(q)
			}
			return servicetest.JSON(200, `{"code":200,"total":48,"data":[{"id":7,"name":"计算","address":"东上院","activity_time":["2026-12-31 18:00:00","2026-12-31 19:00:00"],"registration_time":[null,null],"method":7,"img":"private-marker","signed_up_num":0},{"id":8,"name":"其他"}]}`), nil
		case "/api/v1/hot/list":
			if q.Get("activity_type_id") != "1" || q.Get("fill") != "1" || len(q) != 2 {
				t.Fatal(q)
			}
			return servicetest.JSON(200, `{"code":200,"data":[{"activity_id":9,"id":2,"name":"热门","method":3}]}`), nil
		case "/api/v1/activity/7":
			return servicetest.JSON(200, `{"code":200,"data":{"base_info":{"id":7,"name":"计算","contact_person_name":"private-marker","content_design":"private-marker","registration_time":["2026-12-20 12:00:00","2026-12-25 12:00:00"]},"sign_up_info":{"person_num":30,"method":7,"form_design":["private-marker"],"sign_up_url":"private-marker","registration_time":[]},"signed_up_num":0,"in_signed_up":false}}`), nil
		}
		t.Fatal("unexpected endpoint", r.URL.Path)
		return nil, nil
	})}}
	if err := c.LoginToken(ctx, core.ServiceActivity, "activity-secret"); err != nil {
		t.Fatal(err)
	}
	if s := c.CheckService(ctx, core.ServiceActivity); s.State != "connected" {
		t.Fatal(s)
	}
	types, txt, err := c.Activity().ListActivityTypes(ctx, struct{}{})
	if err != nil || len(types.Items) != 1 || !strings.Contains(txt, "讲座") {
		t.Fatal(types, txt, err)
	}
	page, msg, err := c.Activity().ListActivities(ctx, activity.ActivityListQuery{Type: new(3), Page: new(2), Available: true, Query: "东上"})
	if err != nil || len(page.Items) != 1 || *page.SourceTotal != 48 || *page.NextPage != 3 || page.Items[0].URL != activity.ActivityOrigin+"/activity/detail/NyAg" || page.Items[0].SignedUp != nil || !strings.Contains(msg, "方式未明") {
		t.Fatal(page, msg, err)
	}
	hot, _, err := c.Activity().ListActivities(ctx, activity.ActivityListQuery{Hot: true})
	if err != nil || len(hot.Items) != 1 || hot.Items[0].ID != 9 || hot.NextPage != nil {
		t.Fatal(hot, err)
	}
	detail, info, err := c.Activity().GetActivity(ctx, activity.ActivityQuery{ID: 7})
	if err != nil || detail.SignedUp == nil || *detail.SignedUp || *detail.Capacity != 30 || *detail.Registered != 0 || detail.RegistrationStarts == "" || !strings.Contains(info, "未报名") || calls != 6 {
		t.Fatal(detail, info, calls, err)
	}
	raw, _ := json.Marshal([]any{types, page, hot, detail})
	if strings.Contains(string(raw)+txt+msg+info, private) {
		t.Fatal("returned private fields")
	}
	if err := store.Logout(ctx, core.ServiceActivity, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Activity().ListActivities(ctx, activity.ActivityListQuery{}); !core.IsFailureCode(err, core.ErrSignedOut) {
		t.Fatal(err)
	}
}

func TestSecondClassroomFailures(t *testing.T) {
	ctx := t.Context()
	c := &services.Client{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}}
	calls := 0
	body := `{"code":401,"data":"","message":"secret-marker"}`
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if body == "redirect" {
			resp := servicetest.JSON(302, "")
			resp.Header.Set("Location", "https://example.org/should-not-follow")
			return resp, nil
		}
		return servicetest.JSON(200, body), nil
	})}
	if err := c.LoginToken(ctx, core.ServiceActivity, "fixture"); !core.IsFailureCode(err, core.ErrExpired) || strings.Contains(err.Error(), "secret-marker") {
		t.Fatal(err)
	}
	if s := c.CheckService(ctx, core.ServiceActivity); s.State != "signed_out" || calls != 1 {
		t.Fatal(s, calls)
	}
	if err := c.Store.SaveToken(ctx, core.ServiceActivity, "fixture"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []activity.ActivityListQuery{{Type: new(0)}, {Page: new(-1)}, {Hot: true, Page: new(1)}, {Hot: true, Available: true}} {
		if _, _, err := c.Activity().ListActivities(ctx, q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	if _, _, err := c.Activity().GetActivity(ctx, activity.ActivityQuery{}); !core.IsFailureCode(err, core.ErrUsage) || calls != 1 {
		t.Fatal(err, calls)
	}
	for _, body = range []string{"redirect", `{"code":200,"data":null,"total":0}`, `{"code":200,"data":[]}`, `{"code":200,"total":1,"data":[{"id":2,"name":"讲座","activity_time":["bad"]}]}`, `{"code":429,"data":""}`} {
		before := calls
		if result, txt, err := c.Activity().ListActivities(ctx, activity.ActivityListQuery{}); err == nil || result != nil || txt != "" || calls != before+1 {
			t.Fatal(result, txt, err, calls)
		}
	}
	body = `{"code":200,"data":{"base_info":{"id":3,"name":"活动"},"sign_up_info":{}}}`
	if _, _, err := c.Activity().GetActivity(ctx, activity.ActivityQuery{ID: 2}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}
