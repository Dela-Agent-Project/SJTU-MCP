package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestCanteenIndexAndMealPeriods(t *testing.T) {
	const main = `{"code":0,"data":[{"id":200,"name":"第二餐厅","campus":"闵行","isOpen":1,"rate":98.8,"img1":"secret"},
	    {"id":1000,"name":"第二餐厅","campus":"徐汇","isOpen":1,"rate":0.0}]}`
	const current = `{"code":0,"data":{"scheduleDesc":"午餐","scheduleStatus":1,"scheduleBldId":2,"subs":[
		{"id":1,"name":"学生餐厅","bldIds":"1,2,3","isOpen":1,"closeDesc":"过期停业说明","curRates":[{"time":"2027-01-01 12:02:00","rate":16.66},{"time":"2027-01-01 12:01:00","rate":2}],"ydaRates":[{"rate":99.99,"time":"2026-12-31 12:00:00"}]},
		{"id":2,"name":"西餐厅","bldIds":"2,3","isOpen":0,"closeDesc":"装修中"},
		{"id":3,"name":"早餐厅","bldIds":"1","isOpen":1},
		{"id":4,"name":"二楼","bldIds":"2","isOpen":1,"curRates":null,"ydaRates":[{"rate":99.99,"time":"2026-12-31 12:00:00"}]},
		{"id":5,"name":"三楼","bldIds":"2","isOpen":1,"curRates":[{"time":"2027-01-01 12:02:00","rate":0}]}
	]}}`
	body := current
	now := time.Date(2027, 1, 1, 4, 4, 0, 0, time.UTC)
	c := &Client{Now: func() time.Time { return now }, HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" ||
			req.Header.Get("Accept-Language") != "zh-CN" || !strings.Contains(req.Header.Get("Accept"), "application/json") {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case campusLife + "/api/jczs/main":
			return jsonResp(200, main), nil
		case campusLife + "/api/jczs/sub?id=200":
			return jsonResp(200, body), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})}}
	all, text, err := c.ListCanteens(t.Context(), CanteensQuery{Query: "二餐"})
	if err != nil || len(all.Items) != 2 || strings.Contains(text, "98.8") || !strings.Contains(text, "徐汇") {
		t.Fatal(all, text, err)
	}
	if p, _, err := c.ListCanteens(t.Context(), CanteensQuery{Campus: "闵行校区", Query: "二食堂"}); err != nil || len(p.Items) != 1 || p.Items[0].ID != 200 {
		t.Fatal(p, err)
	}
	if _, _, err := c.DiningIndex(t.Context(), CanteenQuery{ID: 7}); !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatal(err)
	}
	q := CanteenQuery{ID: 200}
	p, text, err := c.DiningIndex(t.Context(), q)
	raw, _ := json.Marshal(p)
	if err != nil || p.Period != "午餐" || len(p.Items) != 5 || p.Items[0].Index == nil || *p.Items[0].Index != 16.66 || p.Items[0].AsOf != "2027-01-01T12:02:00+08:00" ||
		len(p.Items[1].Meals) != 2 || p.Items[1].Status != "装修中" || p.Items[2].Status != "未列入当前餐次" || p.Items[3].Index != nil || p.Items[4].Index == nil || *p.Items[4].Index != 0 {
		t.Fatal(p, text, err)
	}
	for _, s := range []string{"secret", "99.99", "98.8", "过期停业说明"} {
		if strings.Contains(string(raw)+text, s) {
			t.Fatal(s, text)
		}
	}
	body = strings.Replace(current, `"scheduleStatus":1`, `"scheduleStatus":0`, 1)
	if p, _, err := c.DiningIndex(t.Context(), q); err != nil || p.Items[0].Index != nil || p.Items[0].Status != "非开放时段" {
		t.Fatal(p, err)
	}
	body = current
	for _, delta := range []time.Duration{15 * time.Minute, -3 * time.Minute, -10 * time.Minute, 24 * time.Hour} {
		now = time.Date(2027, 1, 1, 4, 4, 0, 0, time.UTC).Add(delta)
		if p, text, err := c.DiningIndex(t.Context(), q); err != nil || p.Items[0].Index != nil || !strings.Contains(text, "过期") {
			t.Fatal(p, text, err)
		}
	}
	body = strings.Replace(current, "16.66", "-1", 1)
	if _, _, err := c.DiningIndex(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}

func TestCanteenInvalidQueryAndEnvelope(t *testing.T) {
	var body string
	c := &Client{HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("unexpected request")
		}
		return jsonResp(200, body), nil
	})}}
	if _, _, err := c.DiningIndex(t.Context(), CanteenQuery{}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	for _, q := range []CanteensQuery{{Query: "a\nb"}, {Campus: "校区"}} {
		if _, _, err := c.ListCanteens(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(err)
		}
	}
	for _, body = range []string{`{}`, `{"code":1,"data":[]}`, `{"code":0,"data":[{"id":1,"campus":"闵行","name":"一餐"}]}`, `{"code":0,"data":null}`} {
		if _, _, err := c.ListCanteens(t.Context(), CanteensQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, err)
		}
	}
}
