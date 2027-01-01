package dining

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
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
	c := &Client{Public: shared.Public{Now: func() time.Time { return now }, Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" ||
			req.Header.Get("Accept-Language") != "zh-CN" || !strings.Contains(req.Header.Get("Accept"), "application/json") {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case "https://campuslife.sjtu.edu.cn/api/jczs/main":
			return servicetest.JSON(200, main), nil
		case "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=200":
			return servicetest.JSON(200, body), nil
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
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("unexpected request")
		}
		return servicetest.JSON(200, body), nil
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

func TestCompareDiningIndices(t *testing.T) {
	const main = `{"code":0,"data":[
		{"id":200,"name":"第二餐厅","campus":"闵行","isOpen":1},
		{"id":300,"name":"第三餐厅","campus":"闵行","isOpen":1},
		{"id":700,"name":"第七餐厅","campus":"闵行","isOpen":1},
		{"id":1000,"name":"第二餐厅","campus":"徐汇","isOpen":0}]}`
	const current = `{"code":0,"data":{"scheduleStatus":1,"scheduleBldId":2,"subs":[
		{"name":"一楼","bldIds":"1,2,3","isOpen":1,"curRates":[{"time":"2027-01-01 12:02:00","rate":0}]},
		{"name":"二楼","bldIds":"2","isOpen":1,"curRates":[{"time":"2027-01-01 12:01:59","rate":33.3}]}
	]}}`
	var calls, completed atomic.Int32
	allStarted := make(chan struct{})
	checked := 0
	c := &Client{Public: shared.Public{Now: func() time.Time {
		checked++
		if completed.Load() != 5 {
			t.Fatal("expected the shared cutoff after all requests")
		}
		return time.Date(2027, 1, 1, 4, 12, 0, 0, time.UTC)
	}, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		defer completed.Add(1)
		if calls.Add(1) == 5 {
			close(allStarted)
		}
		if r.URL.Path == "/api/jczs/sub" {
			select {
			case <-allStarted:
			case <-r.Context().Done():
				t.Error("expected all detail requests to run concurrently")
				return nil, r.Context().Err()
			}
		}
		if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request %s", r.URL)
		}
		switch r.URL.String() {
		case "https://campuslife.sjtu.edu.cn/api/jczs/main":
			return servicetest.JSON(200, main), nil
		case "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=200", "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=1000":
			return servicetest.JSON(200, current), nil
		case "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=700":
			return servicetest.JSON(200, strings.Replace(current, `"rate":0`, `"rate":12.5`, 1)), nil
		case "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=300":
			return servicetest.JSON(503, "secret"), nil
		default:
			t.Errorf("unexpected URL %s", r.URL)
			return servicetest.JSON(404, ""), nil
		}
	})}}
	q := DiningCompareQuery{IDs: []int{700, 300, 1000, 200}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	p, text, err := c.CompareDiningIndices(ctx, q)
	if err != nil || len(p.Items) != 3 || p.WithIndex != 2 || len(p.Unavailable) != 1 || p.Unavailable[0].ID != 300 || checked != 1 || calls.Load() != 5 {
		t.Fatal(p, text, err, checked, calls.Load())
	}
	if len(p.Lowest) != 1 || p.Lowest[0].CanteenID != 200 || p.Lowest[0].Index != 0 || p.Lowest[0].Area != "一楼" || !strings.Contains(text, "指数最低") {
		t.Fatal(p.Lowest, text)
	}
	for i, id := range []int{700, 1000, 200} {
		r := p.Items[i]
		if r.Canteen.ID != id || r.CheckedAt != "2027-01-01T12:12:00+08:00" || r.Items[1].Index != nil {
			t.Fatal(r)
		}
	}
	if a, b, z := p.Items[0].Items[0], p.Items[1].Items[0], p.Items[2].Items[0]; a.Index == nil || *a.Index != 12.5 || b.Index != nil || b.Status != "暂停营业" || z.Index == nil || *z.Index != 0 {
		t.Fatal(a, b, z)
	}
	if strings.Contains(text, "33.3") || strings.Contains(text, "secret") || !strings.Contains(text, "读取失败") || strings.Index(text, "[700]") > strings.Index(text, "[200]") {
		t.Fatal(text)
	}
}

func TestLowestDiningAreasKeepsTies(t *testing.T) {
	rows := []*DiningResult{
		{Canteen: Canteen{ID: 1}, Items: []DiningArea{{Index: new(21.0)}, {Name: "一楼", Index: new(8.0)}}},
		{Canteen: Canteen{ID: 2}, Items: []DiningArea{{}, {Name: "二楼", Index: new(8.0)}, {Index: new(12.0)}}},
	}
	got := lowestDiningAreas(rows)
	if len(got) != 2 || got[0].Area != "一楼" || got[1].Area != "二楼" {
		t.Fatal(got)
	}
}

func TestCompareDiningErrors(t *testing.T) {
	const main = `{"code":0,"data":[{"id":100,"name":"一餐","campus":"闵行","isOpen":1},{"id":200,"name":"二餐","campus":"闵行","isOpen":1}]}`
	var calls atomic.Int32
	partial := false
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Path == "/api/jczs/main" {
			return servicetest.JSON(200, main), nil
		}
		if partial && r.URL.Query().Get("id") == "100" {
			return servicetest.JSON(200, `{"code":0,"data":{"scheduleStatus":0,"subs":[{"name":"一楼","isOpen":1}]}}`), nil
		}
		return servicetest.JSON(200, `{"code":0}`), nil
	})}}
	for _, ids := range [][]int{nil, {100}, {100, 100}, {100, -1}, {100, 1000000000}, {100, 200, 300, 400, 500}} {
		if _, _, err := c.CompareDiningIndices(t.Context(), DiningCompareQuery{IDs: ids}); !core.IsFailureCode(err, core.ErrUsage) || calls.Load() != 0 {
			t.Fatal(ids, err, calls.Load())
		}
	}
	if _, _, err := c.CompareDiningIndices(t.Context(), DiningCompareQuery{IDs: []int{100, 900}}); !core.IsFailureCode(err, core.ErrNotFound) || calls.Load() != 1 {
		t.Fatal(err, calls.Load())
	}
	q := DiningCompareQuery{IDs: []int{100, 200}}
	if p, _, err := c.CompareDiningIndices(t.Context(), q); p != nil || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(p, err)
	}
	partial = true
	if p, text, err := c.CompareDiningIndices(t.Context(), q); err != nil || len(p.Items) != 1 || len(p.Unavailable) != 1 || p.WithIndex != 0 || !strings.Contains(text, "不足以比较") {
		t.Fatal(p, text, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if p, _, err := c.CompareDiningIndices(ctx, q); p != nil || !core.IsFailureCode(err, core.ErrInterrupted) {
		t.Fatal(p, err)
	}
}

func TestDiningGuide(t *testing.T) {
	const sample = `{"code":200,"data":{"newsType":"cysy","newsTitle":"就餐指南","releaseDate":"2025-11-14","createUserName":"secret","newsContent":"<p>餐饮承诺</p><p>一、&nbsp;徐汇校区</p><p>（一）第二食堂</p><p>1F: 点心 6:30～9:00</p><p>校园卡充值服务时间:</p><p>secret</p><p>二、闵行校区</p><p>（一）第二餐饮大楼：</p><p>营业时间</p><p>中餐：11:00-13:00</p><p>晚餐：17:00-19:00</p><p>1F：西餐厅</p><p>2F：</p><p>陈香贵餐厅（晚餐17:00-21:00）</p><p hidden>secret</p><script>secret</script><p>（二）哈乐餐厅</p><p>工作日：</p><p>早餐：07:00-10:00</p><p>周末：</p><p>早餐：07:00-09:00</p><p>校园卡充值服务时间：</p><p>联系(投诉)电话: secret</p>"}}`
	client := func(body string) *Client {
		return &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != diningGuideSite || r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil || len(r.Form) != 0 {
				t.Fatalf("unexpected request %s", r.URL)
			}
			return servicetest.JSON(200, body), nil
		})}}
	}
	c := client(sample)
	all, text, err := c.SearchDiningGuide(t.Context(), DiningGuideQuery{})
	if err != nil || len(all.Items) != 3 || all.Published != "2025-11-14" || all.Items[0].Campus != "徐汇" || all.Items[2].Lines[2] != "周末：" || len(all.Items[2].Lines) != 4 || !strings.Contains(text, all.Published) || strings.Contains(text, "secret") || strings.Contains(text, "充值") {
		t.Fatalf("%+v %s %v", all, text, err)
	}
	for q, name := range map[DiningGuideQuery]string{
		{Campus: "闵行校区", Query: "二餐 陈香贵"}: "第二餐饮大楼",
		{Query: "二餐 二楼 陈香贵"}:              "第二餐饮大楼",
		{Query: "二餐 2楼 陈香贵"}:              "第二餐饮大楼",
		{Query: "二餐 1F 陈香贵"}:              "",
		{Query: "二餐 二楼 西餐厅"}:              "",
		{Query: "二餐 一楼 点心"}:               "第二食堂",
		{Campus: "闵行", Query: "二食堂 ２Ｆ"}:   "第二餐饮大楼",
		{Query: "午餐"}:                     "第二餐饮大楼",
		{Campus: "徐汇", Query: "二餐"}:       "第二食堂",
		{Query: "哈乐 周末"}:                  "哈乐餐厅",
		{Query: "陈香贵 点心"}:                 "",
		{Campus: "张江"}:                    "",
	} {
		p, text, err := c.SearchDiningGuide(t.Context(), q)
		if err != nil || p.Items == nil || name == "" && len(p.Items) != 0 || name != "" && (len(p.Items) != 1 || p.Items[0].Name != name) {
			t.Fatalf("%+v : %+v %v", q, p, err)
		}
		if name == "第二餐饮大楼" && (!strings.Contains(text, "19:00") || !strings.Contains(text, "21:00") || strings.Contains(text, "点心")) {
			t.Fatal(text)
		}
		if strings.Contains(q.Query, "二楼") && strings.Contains(text, "西餐厅") {
			t.Fatal("floor filter included another floor")
		}
	}
	for _, change := range [][2]string{{"cysy", "jtzn"}, {"就餐指南", "其他栏目"}, {"2025-11-14", "2025-11-31"}, {"二、闵行校区", "闵行校区"}, {"校园卡充值服务时间", "other"}, {"（一）第二食堂", "（一）"}, {"<p>1F: 点心 6:30～9:00</p>", ""}} {
		body := strings.Replace(sample, change[0], change[1], 1)
		if p, text, err := client(body).SearchDiningGuide(t.Context(), DiningGuideQuery{}); p != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
			t.Errorf("%+v: %+v %s %v", change, p, text, err)
		}
	}
}
