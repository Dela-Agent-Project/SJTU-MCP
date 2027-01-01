package bus

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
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
	c := &Client{Public: shared.Public{Now: func() time.Time { return now }, Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" ||
			req.Header.Get("Accept") != "application/json" || req.Header.Get("Accept-Language") != "zh-CN" {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case "https://campuslife.sjtu.edu.cn/api/v1/shuttle/918484/0/stations":
			return servicetest.JSON(200, stops), nil
		case "https://campuslife.sjtu.edu.cn/api/v1/shuttle/918484/1/stations":
			return servicetest.JSON(200, reverse), nil
		case "https://campuslife.sjtu.edu.cn/api/v1/shuttle/918484/0/timetable/59":
			return servicetest.JSON(200, table), nil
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

func TestBusRoutes(t *testing.T) {
	stations := func(base int, names ...string) string {
		var rows []string
		for i, name := range names {
			rows = append(rows, fmt.Sprintf(`{"index":%d,"id":%d,"station":{"name":%q}}`, i+1, base+i, name))
		}
		return `{"success":true,"data":[` + strings.Join(rows, ",") + `]}`
	}
	const metro, terminal = "东川路地铁站停车场", "菁菁堂广场（终点站）"
	forward := stations(10, metro, "菁菁堂广场（顺向）", "包玉刚图书馆", "环境学院", "第四餐饮大楼", "电信学院", terminal, metro)
	reverse := stations(20, metro, "菁菁堂广场（逆向）", "电信学院", "第四餐饮大楼", "环境学院", "包玉刚图书馆", terminal, metro)
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal(r)
		}
		switch r.URL.String() {
		case "https://campuslife.sjtu.edu.cn/api/v1/shuttle/918484/0/stations":
			return servicetest.JSON(200, forward), nil
		case "https://campuslife.sjtu.edu.cn/api/v1/shuttle/918484/1/stations":
			return servicetest.JSON(200, reverse), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})}}
	for _, q := range []BusRouteQuery{{From: "四餐"}, {To: "四餐"}, {From: "包图", To: "包玉刚图书馆"}, {From: "包图", To: "x\ny"}} {
		if _, _, err := c.BusRoutes(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err, calls)
		}
	}
	for _, tc := range []struct {
		from, to, direction string
		count, board, ride  int
	}{
		{"包图", "四餐", "顺时针", 1, 12, 2},
		{"第四餐饮", "包玉刚", "逆时针", 1, 23, 2},
		{"菁菁堂", "电信学院", "逆时针", 2, 21, 1},
		{"包图", "菁菁堂", "逆时针", 2, 25, 1},
		{"菁菁堂广场(顺向)", "电信学院", "顺时针", 1, 11, 4},
		{"电信学院", "菁菁堂广场（终点站）", "顺时针", 2, 15, 1},
	} {
		p, text, err := c.BusRoutes(t.Context(), BusRouteQuery{From: tc.from, To: tc.to})
		if err != nil || len(p.Items) != tc.count || p.Items[0].Direction != tc.direction || p.Items[0].StopCount != tc.ride || p.Items[0].Stops[0].ID != tc.board || !strings.Contains(text, "上车站 id=") || strings.Contains(text, metro) {
			t.Fatal(tc, p, text, err)
		}
		for _, route := range p.Items {
			if len(route.Stops) != route.StopCount+1 {
				t.Fatal(route)
			}
			for j, s := range route.Stops {
				if s.Index != route.Stops[0].Index+j || s.Direction != route.Direction || j > 0 && j < route.StopCount && strings.Contains(s.Name, "菁菁堂") {
					t.Fatal(route)
				}
			}
		}
	}
	for _, tc := range []struct {
		from, to string
		code     core.FailureCode
	}{
		{"学院", "包图", core.ErrUsage},
		{"菁菁堂", "菁菁堂广场（终点站）", core.ErrUsage},
		{"包图", "图书馆", core.ErrUsage},
		{metro, "包图", core.ErrNotFound},
		{"包图", metro, core.ErrNotFound},
		{terminal, "包图", core.ErrNotFound},
		{"四餐", "菁菁堂广场(顺向)", core.ErrNotFound},
	} {
		if p, _, err := c.BusRoutes(t.Context(), BusRouteQuery{From: tc.from, To: tc.to}); p != nil || !core.IsFailureCode(err, tc.code) {
			t.Fatal(tc, p, err)
		}
	}
	for _, forward = range []string{
		stations(10, "包玉刚图书馆", "第四餐饮大楼", terminal),
		stations(10, "菁菁堂广场（顺向）", metro, terminal),
		stations(10, "菁菁堂广场（顺向）", "包玉刚图书馆", terminal, terminal),
	} {
		if p, _, err := c.BusRoutes(t.Context(), BusRouteQuery{From: "包图", To: "四餐"}); p != nil || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(p, err)
		}
	}
}

func TestBusBadStopsAndInputs(t *testing.T) {
	var body string
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("unexpected request")
		}
		return servicetest.JSON(200, body), nil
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
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.String() != shuttleGuideSite || req.Header.Get("X-Requested-With") != "XMLHttpRequest" || req.ParseForm() != nil || len(req.Form) != 0 {
			t.Fatal(req)
		}
		data, _ := json.Marshal(raw)
		return servicetest.JSON(200, `{"code":200,"data":{"newsTitle":"班车查询","newsContent":`+string(data)+`}}`), nil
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
