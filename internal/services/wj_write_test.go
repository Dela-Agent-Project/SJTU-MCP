package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestWJCreateReviewPublish(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	if err := store.SaveToken(ctx, core.ServiceWJ, "test-session"); err != nil {
		t.Fatal(err)
	}
	writes := 0
	rows := []wjQuestion{}
	settings := map[string]any{"show_submit_btn": true, "quota": nil}
	permission := map[string]any{"permission": 0, "auto_record_info": true}
	name := "新建问卷"
	status, count := 0, 0
	switchOnRead := ""
	c := NewClient(store)
	c.HTTP = &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "wj.sjtu.edu.cn" || r.Header.Get("auth") != "test-session" || r.URL.Scheme != "https" {
			t.Fatal("bad origin or authentication")
		}
		if r.Method != "GET" {
			writes++
		}
		var data any
		const path = "/api/v1/manage/questionnaire/created"
		if r.Method == "GET" && switchOnRead == r.URL.RequestURI() {
			switchOnRead = ""
			if err := store.SaveToken(ctx, core.ServiceWJ, "test-session"); err != nil {
				t.Fatal(err)
			}
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET " + path + "?archive=0":
			data = []any{}
			if writes > 0 {
				data = []any{map[string]any{"id": 3, "name": name, "status": status, "submit_count": count}}
			}
		case "POST " + path + "?archive=0":
			if writes != 1 {
				t.Fatal("created twice")
			}
			data = map[string]int{"id": 3}
		case "GET " + path + "/3/get":
			data = map[string]any{"id": 3, "name": name, "status": status, "alias": "testOnly", "setting": settings, "permission": permission, "attachment_ids": []int{}}
		case "GET " + path + "/3/questions":
			data = rows
		case "PUT " + path + "/3/questions":
			if writes != 2 || json.NewDecoder(r.Body).Decode(&rows) != nil || len(rows) != 3 || rows[2].Logic[0][0].ID != rows[0].ID {
				t.Fatal("bad question set")
			}
			data = rows
		case "PUT " + path + "/3/update":
			var update struct {
				Name                string
				Setting, Permission map[string]any
			}
			if writes != 3 || json.NewDecoder(r.Body).Decode(&update) != nil {
				t.Fatal("bad metadata")
			}
			settings = update.Setting
			permission = update.Permission
			name = update.Name
			data = map[string]int{"id": 3}
		case "POST " + path + "/3/release":
			if writes != 4 || status != 0 || count != 0 {
				t.Fatal("unauthorized release")
			}
			status = 1
			data = "testOnly"
		default:
			t.Fatal("unexpected endpoint", r.URL.Path)
		}
		raw, _ := json.Marshal(map[string]any{"success": true, "data": data})
		return jsonResp(200, string(raw)), nil
	})}
	q := WJCreate{Draft: WJDraft{Title: "问卷测试", Quota: 1, Questions: []WJQuestion{
		{Kind: "single", Title: "单选", Options: []string{"甲", "乙"}, Required: true},
		{Kind: "multiple", Title: "多选", Options: []string{"甲", "乙"}},
		{Kind: "text", Title: "说明", ShowIf: &WJCondition{Question: 1, Option: 2}},
	}}}
	if _, _, err := c.CreateWJ(ctx, q); err == nil || writes != 0 {
		t.Fatal("unconfirmed draft")
	}
	q.ConfirmCreate = true
	switchOnRead = "/api/v1/manage/questionnaire/created?archive=0"
	if _, _, err := c.CreateWJ(ctx, q); err == nil || writes != 0 {
		t.Fatalf("session changed during preflight, got %d write(s)", writes)
	}
	result, _, err := c.CreateWJ(ctx, q)
	if err != nil || writes != 3 || result.Draft.Quota != 1 || result.Draft.RecordIdentity || !strings.Contains(result.Review, "选中「乙」") {
		t.Fatal(result, err)
	}
	if _, _, err = c.CreateWJ(ctx, q); err == nil || writes != 3 {
		t.Fatal("duplicate creation")
	}
	p := WJPublish{ID: 3, Version: result.Version}
	if _, _, err = c.PublishWJ(ctx, p); err == nil {
		t.Fatal("missing confirmation accepted")
	}
	p.ConfirmPublish = true
	name = "已修改"
	if _, _, err = c.PublishWJ(ctx, p); err == nil {
		t.Fatal("stale version accepted")
	}
	name = q.Draft.Title
	count = 1
	if _, _, err = c.PublishWJ(ctx, p); err == nil {
		t.Fatal("existing responses")
	}
	count = 0
	settings["quota"] = 2
	if _, _, err = c.PublishWJ(ctx, p); err == nil || writes != 3 {
		t.Fatal("changed quota accepted")
	}
	settings["quota"] = 1
	for _, flag := range []string{"can_view_result", "enable_api", "subscribe_notify", "disclaimer"} {
		settings[flag] = true
		if _, _, err = c.ReviewWJ(ctx, WJQuery{ID: 3}); err == nil {
			t.Fatal("unreviewed setting", flag)
		}
		delete(settings, flag)
	}
	rows[1].Option["max"] = 1
	if _, _, err = c.ReviewWJ(ctx, WJQuery{ID: 3}); err == nil {
		t.Fatal("custom choice limit accepted")
	}
	rows[1].Option["max"] = 2
	if _, _, err = c.ReviewWJ(ctx, WJQuery{ID: 3}); err != nil || writes != 3 {
		t.Fatal(err)
	}
	if err = store.SaveToken(ctx, core.ServiceWJ, "test-session"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = c.PublishWJ(ctx, p); err == nil || writes != 3 {
		t.Fatal("old session approval accepted")
	}
	renewed, _, err := c.ReviewWJ(ctx, WJQuery{ID: 3})
	if err != nil {
		t.Fatal(err)
	}
	p.Version = renewed.Version
	switchOnRead = "/api/v1/manage/questionnaire/created/3/questions"
	if _, _, err = c.PublishWJ(ctx, p); err == nil || writes != 3 {
		t.Fatalf("session changed during review, got %d publish request(s)", writes-3)
	}
	renewed, _, err = c.ReviewWJ(ctx, WJQuery{ID: 3})
	if err != nil {
		t.Fatal(err)
	}
	p.Version = renewed.Version
	pub, _, err := c.PublishWJ(ctx, p)
	if err != nil || writes != 4 || pub.URL != WJOrigin+"/q/testOnly" {
		t.Fatal(pub, err)
	}
	if _, _, err = c.PublishWJ(ctx, p); err == nil || writes != 4 {
		t.Fatal("published twice")
	}
}

func TestWJReviewDescriptionAndAttachments(t *testing.T) {
	snap := wjSnapshot{Form: wjRecord{ID: 7, Name: "活动", Alias: "sample"}, Detail: map[string]json.RawMessage{
		"description": json.RawMessage(`"<p>邀请您填写问卷</p>"`),
		"setting":     json.RawMessage(`{"show_submit_btn":true}`),
		"permission":  json.RawMessage(`{"permission":0,"auto_record_info":false}`),
	}, Questions: []json.RawMessage{json.RawMessage(`{"id":3,"title":"活动建议","row":1,"col":1,"type":1,"option":{"type":0,"max_length":0}}`)}}
	review, err := snap.review(t.Context(), "sample")
	if err != nil || !strings.Contains(review.Review, "邀请您填写问卷") {
		t.Fatal(err)
	}
	snap.Detail["attachment_ids"] = json.RawMessage(`[1]`)
	if _, err := snap.review(t.Context(), "sample"); err == nil {
		t.Fatal("unreviewed attachment")
	}
	delete(snap.Detail, "attachment_ids")
	snap.Detail["description"] = json.RawMessage(`"<p>其他说明</p>"`)
	if _, err := snap.review(t.Context(), "sample"); err == nil {
		t.Fatal("unreviewed description")
	}
}

func TestWJWriteStopsOnRedirectOrFailure(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	if err := store.SaveToken(ctx, core.ServiceWJ, "dummy"); err != nil {
		t.Fatal(err)
	}
	login, err := core.WithCredential(ctx, store, core.ServiceWJ, core.ValidateToken, func(_, id string) (string, error) {
		return id, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{307, 429, 500, 200} {
		calls := 0
		c := &Client{Store: store, HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 || r.URL.Host != "wj.sjtu.edu.cn" {
				t.Fatal("repeated or redirected write")
			}
			res := jsonResp(status, `{"success":false,"message":"private-marker"}`)
			res.Header.Set("Location", "https://example.org/")
			return res, nil
		})}}
		_, err := c.wjCreateBlank(ctx, login)
		if err == nil || calls != 1 || strings.Contains(err.Error(), "private-marker") {
			t.Fatal(status, err)
		}
	}
}
