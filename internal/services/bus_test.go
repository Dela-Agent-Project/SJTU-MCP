package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestBusDirectionsAndExecutionDates(t *testing.T) {
	const stops = `{"success":true,"data":[
	{"id":56,"index":1,"station":{"id":1,"name":"东川路地铁站停车场"}},
	{"id":59,"index":2,"station":{"id":4,"name":"包玉刚图书馆"}},
	{"id":76,"index":3,"station":{"id":1,"name":"东川路地铁站停车场"}}]}`
	const reverse = `{"success":true,"data":[{"id":94,"index":1,"station":{"id":4,"name":"包玉刚图书馆"}}]}`
	table := `{"success":true,"data":[
	{"execution_date":"2026-12-31","time":"09:30","type":"normal/in"},
	{"execution_date":"2026-12-31","time":"07:57","type":"normal"},
	{"execution_date":"2026-12-31","time":"08:12","type":"out/normal"}]}`
	now := time.Date(2026, 12, 30, 23, 57, 1, 0, time.UTC)
	c := &Client{Now: func() time.Time { return now }, HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case busSite + "0/stations":
			return jsonResp(200, stops), nil
		case busSite + "1/stations":
			return jsonResp(200, reverse), nil
		case busSite + "0/timetable/59":
			return jsonResp(200, table), nil
		default:
			t.Fatalf("unexpected request %s", req.URL)
			return nil, nil
		}
	})}}
	all, _, err := c.BusStops(t.Context(), BusStopsQuery{Query: "图书馆"})
	if err != nil || len(all.Items) != 2 || all.Items[0].ID != 59 || all.Items[1].ID != 94 || all.Items[1].Direction != "逆时针" {
		t.Fatal(all, err)
	}
	if p, _, err := c.BusStops(t.Context(), BusStopsQuery{Direction: "顺时针", Query: "东川路"}); err != nil || len(p.Items) != 2 || p.Items[0].ID == p.Items[1].ID {
		t.Fatal(p, err)
	}
	if _, _, err := c.BusTimetable(t.Context(), BusTimetableQuery{Direction: "逆时针", ID: 59}); !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatal(err)
	}
	q := BusTimetableQuery{Direction: "顺时针", ID: 59}
	p, text, err := c.BusTimetable(t.Context(), q)
	if err != nil || p.Stop.Name != "包玉刚图书馆" || !p.HasToday || p.Next == nil || p.Next.Time != "08:12" || p.Next.Label != "从东川路地铁站发车" ||
		p.Items[0].Time != "07:57" || !strings.Contains(text, "开往东川路地铁站") {
		t.Fatalf("%+v %v %s", p, err, text)
	}
	now = now.Add(3 * time.Hour)
	if p, _, err := c.BusTimetable(t.Context(), q); err != nil || !p.HasToday || p.Next != nil {
		t.Fatal(p, err)
	}
	now = now.Add(14 * time.Hour)
	if p, text, err := c.BusTimetable(t.Context(), q); err != nil || p.HasToday || p.Next != nil || !strings.Contains(text, "来源未列出今天") || !strings.Contains(text, "2026-12-31") {
		t.Fatal(p, err)
	}
	table = `{"success":true,"data":[]}`
	if p, _, err := c.BusTimetable(t.Context(), q); err != nil || p.HasToday || p.Next != nil || p.Items == nil {
		t.Fatal(p, err)
	}
	for _, bad := range []string{`{"success":false,"data":[]}`, `{"success":true,"data":null}`, `{"success":true,"data":[{"execution_date":"2026-02-29","time":"08:15","type":"normal"}]}`,
		`{"success":true,"data":[{"execution_date":"2026-01-01","time":"25:00","type":"normal"}]}`} {
		table = bad
		if _, _, err := c.BusTimetable(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(bad, err)
		}
	}
}

func TestBusBadStopsAndInputs(t *testing.T) {
	var body string
	c := &Client{HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("unexpected request")
		}
		return jsonResp(200, body), nil
	})}}
	for _, q := range []BusTimetableQuery{{Direction: "顺时针"}, {Direction: "../", ID: 59}, {ID: 59}} {
		if _, _, err := c.BusTimetable(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	if _, _, err := c.BusStops(t.Context(), BusStopsQuery{Query: "a\nb"}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	for _, body = range []string{`{}`, `{"success":false,"data":[]}`, `{"success":true,"data":[{"index":2,"id":3,"station":{"name":"站点"}}]}`,
		`{"success":true,"data":[{"index":1,"id":3,"station":{"name":"一"}},{"index":2,"id":3,"station":{"name":"二"}}]}`} {
		if _, _, err := c.BusStops(t.Context(), BusStopsQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, err)
		}
	}
}

func TestCampusShuttleGuide(t *testing.T) {
	const image = `/web/static/images/user//1024802/20251219/142214293490896896.jpg`
	raw := `<p>闵行至徐汇</p><p><img src="` + image + `"></p><p>学生需预约</p><img src="//evil.invalid/x.jpg"><img src="/web/static/images/user/1/20261101/2.jpg?secret"><script>secret</script>`
	c := &Client{HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.String() != shuttleGuideSite || req.Header.Get("X-Requested-With") != "XMLHttpRequest" || req.ParseForm() != nil || len(req.Form) != 0 {
			t.Fatal(req)
		}
		data, _ := json.Marshal(raw)
		return jsonResp(200, `{"code":200,"data":{"newsTitle":"班车查询","newsContent":`+string(data)+`}}`), nil
	})}}
	g, text, err := c.ShuttleGuide(t.Context(), struct{}{})
	if err != nil || len(g.Attachments) != 1 || g.Attachments[0].URL != "https://houqin.sjtu.edu.cn"+image ||
		strings.Contains(text, "secret") || strings.Contains(text, "evil") || !strings.Contains(g.Body, "[原图 1]") ||
		strings.Index(g.Body, "[原图 1]") > strings.Index(g.Body, "学生需预约") {
		t.Fatal(g, err, text)
	}
	raw = `<p>班车时刻</p><img src="/other/changed.png">`
	if g, text, err := c.ShuttleGuide(t.Context(), struct{}{}); err != nil || len(g.Attachments) != 0 ||
		!strings.Contains(text, "未提取到时刻表原图") || strings.Contains(text, "changed.png") {
		t.Fatal(g, err, text)
	}
	raw = ""
	if _, _, err := c.ShuttleGuide(t.Context(), struct{}{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}
