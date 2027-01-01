package logistics

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestLogisticsNotices(t *testing.T) {
	const public = `{"newsId":"278175146450227200","newsType":"tzgg","newsTitle":"  巴士调整  ","releaseDate":"2026-12-29","viewType":"10","viewTypeName":"公开查看","fbzt":"已发布","newsContent":"secret","newsUrl":"https://other.example/secret"}`
	const item2 = `{"newsId":"1764919713291","newsType":"zpxxfb","newsTitle":"巴士驾驶员","releaseDate":"2026-12-30","viewType":"10","viewTypeName":"公开查看","fbzt":"已发布"}`
	hidden := strings.NewReplacer("巴士调整", "secret", "公开查看", "限校内").Replace(public)
	draft := strings.NewReplacer("巴士调整", "secret", "已发布", "未发布").Replace(public)
	sample := fmt.Sprintf(`{"code":200,"data":{"total":"14","pageNum":2,"pageSize":10,"pages":2,"nextPage":0,"list":[%s,%s,%s,%s]}}`, public, item2, hidden, draft)
	mock := func(page int, body string) *Client {
		jar, _ := cookiejar.New(nil)
		site, _ := url.Parse(logisticsSite)
		jar.SetCookies(site, []*http.Cookie{{Name: "session", Value: "secret", Path: "/"}})
		return &Client{Public: shared.NewPublic(&http.Client{Jar: jar, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != fmt.Sprintf("%ssearch/tzgg/%d/10", logisticsSite, page) || r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil || len(r.Form) != 1 || r.Form.Get("newsTitle") != "巴士" {
				t.Fatalf("unexpected %s %v", r.URL, r.Form)
			}
			return servicetest.JSON(200, body), nil
		})}, nil)}
	}
	q := LogisticsQuery{Query: " 巴士 ", Page: new(2)}
	c := mock(2, sample)
	out, text, err := c.SearchLogisticsNotices(t.Context(), q)
	if err != nil || out.SourceTotal != 14 || out.NextPage != nil || len(out.Items) != 2 || out.Items[0].Title != "巴士调整" || out.Items[0].URL != logisticsSite+"view/tzgg/278175146450227200" || out.Items[1].ID != "zpxxfb/1764919713291" || !strings.Contains(text, "2 条未明确") || strings.Contains(text, "secret") {
		t.Fatalf("%+v %q %v", out, text, err)
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "secret") {
		t.Fatal("hidden metadata reached MCP")
	}
	q.Since, q.Before = "2026-12-29", "2026-12-30"
	if out, _, err := c.SearchLogisticsNotices(t.Context(), q); err != nil || len(out.Items) != 1 || out.Items[0].Date != q.Since {
		t.Fatalf("%+v %v", out, err)
	}
	for _, change := range [][2]string{{"tzgg", "../me"}, {"278175146450227200", "1?x=secret"}, {"2026-12-29", "2026-13-01"}, {`"14"`, `"15"`}, {`"pageNum":2`, `"pageNum":1`}, {`"nextPage":0`, `"nextPage":5`}, {item2, public}} {
		client := mock(2, strings.Replace(sample, change[0], change[1], 1))
		if bad, text, err := client.SearchLogisticsNotices(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || bad != nil || text != "" {
			t.Fatalf("%+v %v %s", change, bad, text)
		}
	}
	var entries []string
	for i := range 10 {
		entries = append(entries, strings.Replace(public, "278175146450227200", fmt.Sprint(i+1), 1))
	}
	page1 := `{"code":200,"data":{"total":"11","pageNum":1,"pageSize":10,"pages":2,"nextPage":2,"list":[` + strings.Join(entries, ",") + `]}}`
	q = LogisticsQuery{Query: "巴士", Before: "2025-01-01"}
	if p, text, err := mock(1, page1).SearchLogisticsNotices(t.Context(), q); err != nil || len(p.Items) != 0 || p.NextPage == nil || *p.NextPage != 2 || !strings.Contains(text, "--page 2") {
		t.Fatal(p, text, err)
	}
	empty := `{"code":200,"data":{"total":"0","pageNum":1,"pageSize":10,"pages":0,"nextPage":0,"list":[]}}`
	if p, _, err := mock(1, empty).SearchLogisticsNotices(t.Context(), q); err != nil || p.Items == nil || len(p.Items) != 0 || p.NextPage != nil {
		t.Fatal(p, err)
	}
	last := strings.NewReplacer(`"total":"0"`, `"total":"11"`, `"pages":0`, `"pages":2`, `"pageNum":1`, `"pageNum":3`).Replace(empty)
	if p, text, err := mock(3, last).SearchLogisticsNotices(t.Context(), LogisticsQuery{Query: "巴士", Page: new(3)}); err != nil || p.NextPage != nil || len(p.Items) != 0 || !strings.Contains(text, "页码超出范围") {
		t.Fatal(p, text, err)
	}
	browse := &Client{Public: shared.Public{Now: func() time.Time { return time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC) }, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != logisticsSite+"search/tzgg/1/10" || r.ParseForm() != nil || len(r.Form) != 0 {
			t.Fatalf("unexpected request %v %v", r.URL, r.Form)
		}
		return servicetest.JSON(200, `{"code":200,"data":{"total":"2","pageNum":1,"pageSize":10,"pages":1,"nextPage":0,"list":[`+public+","+item2+`]}}`), nil
	})}}
	if p, _, err := browse.SearchLogisticsNotices(t.Context(), LogisticsQuery{Since: "today"}); err != nil || len(p.Items) != 1 || p.Items[0].Date != "2026-12-30" {
		t.Fatal(p, err)
	}
}
