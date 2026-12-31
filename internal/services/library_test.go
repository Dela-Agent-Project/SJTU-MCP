package services

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestLibraryHoursMergedCells(t *testing.T) {
	const header = `<tr><th>校区</th><th>分馆</th><th>开放时间</th><th>备注</th></tr>`
	const rows = `<tr><td rowspan="3">闵行</td><td>主馆</td><td rowspan="2">8:00-22:30</td><td rowspan="2">考试季延时</td></tr>
	<tr><td>包玉刚图书馆</td></tr>
	<tr><td>联楼</td><td>24小时开放</td><td></td></tr>
	<tr><td>徐汇</td><td>社科阅览室</td><td>8:00-22:30</td><td></td></tr>`
	table := header + rows
	c := &Client{HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.String() != librarySite+"content.shtml?id=1858" {
			t.Fatal(req.URL)
		}
		return htmlResp(200, "<table>"+table+"</table>"), nil
	})}}
	h, text, err := c.LibraryHours(t.Context(), struct{}{})
	if err != nil || len(h.Items) != 4 || h.Items[1].Note != "考试季延时" || h.Items[1].Hours != "8:00-22:30" ||
		h.Items[2] != (LibraryBranchHours{Campus: "闵行", Branch: "联楼", Hours: "24小时开放"}) || h.Items[3].Campus != "徐汇" ||
		!strings.Contains(text, "考试季、节假日或指定日期") || !strings.Contains(h.Note, "以对应日期的通告为准") {
		t.Fatalf("%+v %v", h, err)
	}
	for _, bad := range []string{header, rows, strings.Replace(header+rows, "校区", "日期", 1),
		header + strings.Replace(rows, `rowspan="2"`, `colspan="2"`, 1), header + strings.Replace(rows, `rowspan="3"`, `rowspan="5"`, 1),
		header + strings.Replace(rows, "<td>联楼</td>", "", 1)} {
		table = bad
		if _, _, err := c.LibraryHours(t.Context(), struct{}{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(bad, err)
		}
	}
}

func TestLibraryNotices(t *testing.T) {
	body := `{"c":3,"dangqianye":2,"detailinfo":[{"id":90,"lId":3,"title":"开放通知","publishTime":"2026-12-30 11:19:51.0","content":"<p>节假日</p><script>secret</script>"},{"id":92,"lId":3,"title":"特殊安排","zhaiyao":"<p>延时</p>"}]}`
	c := &Client{HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.String() != librarySite+"getresultinfo.shtml" || req.ParseForm() != nil ||
			req.Form.Get("Lid") != "3" || req.Form.Get("lang") != "zh-cn" || req.Form.Get("keyword") != "开放&考试" || req.Form.Get("pageIndex") != "2" {
			t.Fatalf("request %s %v", req.URL, req.Form)
		}
		return jsonResp(200, body), nil
	})}}
	q := LibraryNoticesQuery{Query: " 开放&考试 ", Page: 2}
	page, text, err := c.LibraryNotices(t.Context(), q)
	if err != nil || len(page.Items) != 2 || page.NextPage == nil || *page.NextPage != 3 || page.Items[0].Date != "2026-12-30" ||
		page.Items[1].Body != "延时" || !strings.Contains(text, "detail.shtml?id=90&lang=zh-cn") || strings.Contains(text, "secret") {
		t.Fatalf("%+v %v %s", page, err, text)
	}
	body = `{"c":0,"dangqianye":2,"detailinfo":[]}`
	if p, _, err := c.LibraryNotices(t.Context(), q); err != nil || p.NextPage != nil || len(p.Items) != 0 {
		t.Fatal(p, err)
	}
	for _, bad := range []string{`{}`, `{"c":2,"dangqianye":2,"detailinfo":[]}`, `{"c":2,"dangqianye":1,"detailinfo":[]}`,
		`{"c":2,"dangqianye":2,"detailinfo":[{"lId":4,"id":123,"title":"其他栏目"}]}`} {
		body = bad
		if _, _, err := c.LibraryNotices(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(bad, err)
		}
	}
	for _, bad := range []LibraryNoticesQuery{{Page: -1}, {Query: "a\nb"}} {
		if _, _, err := c.LibraryNotices(t.Context(), bad); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(bad, err)
		}
	}
}

func TestLibraryCounts(t *testing.T) {
	const good = `CountPerson({"timestamp":1798730971327,"numbers":[{"areaName":"主馆","inCounter":0,"max":0},{"areaName":"社科馆","inCounter":123}]});`
	body := good
	now := time.UnixMilli(1798730971327).Add(10 * time.Minute)
	c := &Client{Now: func() time.Time { return now }, HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://zgrstj.lib.sjtu.edu.cn/cp" || req.Method != "GET" {
			t.Fatal(req.URL)
		}
		return jsonResp(200, body), nil
	})}}
	res, text, err := c.LibraryCounts(t.Context(), struct{}{})
	if err != nil || res.Stale || res.AsOf != "2026-12-31T23:29:31+08:00" || len(res.Items) != 2 || *res.Items[0].Count != 0 ||
		!strings.Contains(text, "123 人") || !strings.Contains(text, "不能推断") {
		t.Fatal(res, err, text)
	}
	now = now.Add(time.Second)
	if res, text, err = c.LibraryCounts(t.Context(), struct{}{}); err != nil || !res.Stale || !strings.Contains(text, "仅供历史参考") {
		t.Fatal(res, err, text)
	}
	for _, bad := range []string{good + "alert(1)", strings.Replace(good, "CountPerson", "unexpected", 1), strings.Replace(good, `"inCounter":0`, `"inCounter":null`, 1),
		strings.Replace(good, ":123", ":-1", 1), strings.Replace(good, "1798730971327", "1898730971327", 1), `CountPerson({});`} {
		body = bad
		if _, _, err := c.LibraryCounts(t.Context(), struct{}{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(bad, err)
		}
	}
}
