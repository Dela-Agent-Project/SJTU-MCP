package gates

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestGatesRestrictionsAndClosedPrecedence(t *testing.T) {
	const sample = `{"code":0,"data":[
	{"campus":"闵行","gate":"南二门","address":"东川路700号","isOpen":0,"closeDesc":"关闭","canNmv":1,"canMv":1,"nmvTrafficPeriod":"旧时段","mvTrafficPeriod":"旧时段","note":"旧说明"},
	{"campus":"闵行","gate":"南三门","address":"校医院门","isOpen":1,"closeDesc":"旧假期说明","canNmv":1,"canMv":2,"nmvTrafficPeriod":"工作日07:00-09:00^工作日16:30-18:30","mvTrafficPeriod":"工作日07:00-09:00^工作日16:30-18:30","note":"早上只进不出，下午只出不进"},
	{"campus":"北校区","gate":"南门","isOpen":1,"canNmv":1,"canMv":0,"nmvTrafficPeriod":"全天","mvTrafficPeriod":"旧时段"},
	{"campus":"徐汇","gate":"3号门","isOpen":1,"canNmv":1,"canMv":1,"nmvTrafficPeriod":"全天","mvTrafficPeriod":"06:30-23:00"}
	]}`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.String() != "https://campuslife.sjtu.edu.cn/api/schoolGateTraffic" || req.Header.Get("Accept-Language") != "zh-CN" ||
			req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		return servicetest.JSON(200, sample), nil
	})}}
	p, text, err := c.ListGates(t.Context(), GatesQuery{})
	raw, _ := json.Marshal(p)
	if err != nil || len(p.Items) != 4 || !p.Items[0].Closed || p.Items[0].WalkHours != "" || p.Items[0].CarPolicy != "" ||
		strings.Contains(text+string(raw), "旧") || !strings.Contains(text, "只进不出") || !strings.Contains(text, "核对时段") ||
		p.Items[2].CarHours != "" || p.Items[2].CarPolicy != "禁止通行" || p.Items[3].CarHours != "06:30-23:00" || p.Items[3].WalkHours != "全天" {
		t.Fatal(p, text, err)
	}
	p, text, err = c.ListGates(t.Context(), GatesQuery{Campus: "闵行校区", Query: "校医院"})
	if err != nil || len(p.Items) != 1 || p.Items[0].Name != "南三门" || !strings.Contains(text, "限行") || !strings.Contains(text, "工作日07:00-09:00、工作日16:30-18:30") {
		t.Fatal(p, text, err)
	}
	if p, _, err := c.ListGates(t.Context(), GatesQuery{Campus: "北校区"}); err != nil || len(p.Items) != 1 || p.Items[0].Campus != "北校区" {
		t.Fatal(p, err)
	}
	if p, _, err := c.ListGates(t.Context(), GatesQuery{Query: "３号门"}); err != nil || len(p.Items) != 1 || p.Items[0].Campus != "徐汇" {
		t.Fatal(p, err)
	}
	if p, _, err := c.ListGates(t.Context(), GatesQuery{Campus: "闵行", Query: "3号门"}); err != nil || p.Items == nil || len(p.Items) != 0 {
		t.Fatal(p, err)
	}
}

func TestGatesInvalidInputsAndData(t *testing.T) {
	var body string
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("unexpected request")
		}
		return servicetest.JSON(200, body), nil
	})}}
	for _, q := range []GatesQuery{{Campus: " "}, {Query: "x\ny"}} {
		if _, _, err := c.ListGates(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	for _, body = range []string{`{}`, `{"code":0,"data":null}`, `{"code":1,"data":[]}`, `{"code":0,"data":[{"campus":"闵行","gate":"校门"}]}`,
		`{"code":0,"data":[{"campus":"闵行","gate":"校门","isOpen":1,"canNmv":1,"canMv":7}]}`} {
		if _, _, err := c.ListGates(t.Context(), GatesQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, err)
		}
	}
}
