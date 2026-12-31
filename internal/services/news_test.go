package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func htmlResp(status int, body string) *http.Response {
	resp := jsonResp(status, body)
	resp.Header.Set("Content-Type", "text/html; charset=utf-8")
	return resp
}

func TestRecentNoticesAcrossSites(t *testing.T) {
	const school = `<ul>
	<li><a href="/tg/20261221/35.html">寒假 甲</a><span class="time">2026.12.26</span></li>
	<li><a href="/tg/20261221/35.html">重复链接</a><span class="time">2026.12.26</span></li>
	<li><a href="/tg/20261225/36.html">较早寒假</a><span class="time">2026.12.25</span></li>
	<li><a href="/tg/20270102/37.html">未来寒假</a><span class="time">2027.01.02</span></li>
	<li><a href="/tg/20261230/38.html">缺少日期</a></li></ul>`
	const jwc = `<div class="Newslist"><ul>
	<li><div class="sj"><h2>01</h2><p>2027.01</p></div><div class="wz"><a href="/info/1257/33.htm">寒假 乙</a></div></li>
	</ul></div><span class="p_no_d">1</span>`
	grad := `<div class="announcement-list">
	<a href="/post/detail/Z3M0Nw==" class="announcement-item"><div class="day">01.01</div><div class="month">2027</div><div class="title">寒假 丙</div></a>
	<a href="/post/detail/Z3M0Nw==" class="announcement-item"><div class="day">01.01</div><div class="month">2027</div><div class="title">寒假 重复链接</div></a>
	<a class="announcement-item" href="https://other.invalid/secret"><div class="title">外链</div></a></div>
	<script>var total = '3'; var page = '1'; var limit = '10';</script>`
	const logistics = `{"code":200,"data":{"pageNum":1,"pages":1,"pageSize":10,"total":"2","list":[
	{"newsId":"8","newsType":"tzgg","newsTitle":"寒假 丁","releaseDate":"2026-12-29","viewType":"10","viewTypeName":"公开查看","fbzt":"已发布","newsContent":"secret"},
	{"newsId":"9","newsType":"tzgg","newsTitle":"secret","releaseDate":"2026-12-29","viewType":"10","viewTypeName":"内部","fbzt":"已发布"}]}}`
	var calls atomic.Int32
	unavailable := ""
	c := &Client{Now: func() time.Time { return time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC) }, HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" || req.URL.RawQuery != "" {
			t.Errorf("unexpected request to %s", req.URL)
		}
		if unavailable == "all" || unavailable != "" && strings.HasPrefix(req.URL.String(), unavailable) {
			return htmlResp(503, "secret"), nil
		}
		switch req.URL.String() {
		case mainSite + "/tg/index.html":
			return htmlResp(200, school), nil
		case jwcSite + "/xwtg/tztg.htm":
			return htmlResp(200, jwc), nil
		case graduateSite + "/announcement":
			return htmlResp(200, grad), nil
		case logisticsSite + "search/tzgg/1/10":
			if req.Method != "POST" || req.ParseForm() != nil || len(req.PostForm) != 0 {
				t.Error("sent search to logistics")
			}
			return jsonResp(200, logistics), nil
		default:
			t.Errorf("unexpected target %s", req.URL)
			return htmlResp(404, ""), nil
		}
	})}}
	for _, q := range []RecentNoticesQuery{{Days: new(0)}, {Days: new(91)}, {Query: "   "}} {
		if _, _, err := c.ListRecentNotices(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := c.ListRecentNotices(ctx, RecentNoticesQuery{}); !core.IsFailureCode(err, core.ErrInterrupted) || calls.Load() != 0 {
		t.Fatal(err, calls.Load())
	}
	out, text, err := c.ListRecentNotices(t.Context(), RecentNoticesQuery{Query: "寒假"})
	if err != nil || calls.Load() != 4 || out.Start != "2026-12-26" || out.End != "2027-01-01" || len(out.Checked) != 4 || len(out.Unavailable) != 0 || out.Undated != 1 || len(out.Items) != 4 || !strings.Contains(text, "首页") {
		t.Fatal(out, text, err, calls.Load())
	}
	for i, title := range []string{"寒假 乙", "寒假 丙", "寒假 丁", "寒假 甲"} {
		if out.Items[i].Title != title || !strings.Contains(text, title) {
			t.Fatal(out.Items)
		}
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw)+text, "secret") {
		t.Fatal(text)
	}
	// A valid front page with only external links is still a checked source.
	grad = strings.ReplaceAll(grad, "/post/detail/Z3M0Nw==", "https://other.invalid/away")
	out, text, err = c.ListRecentNotices(t.Context(), RecentNoticesQuery{Days: new(1)})
	if err != nil || len(out.Items) != 1 || len(out.Checked) != 4 || len(out.Unavailable) != 0 || strings.Contains(text, "结果不完整") {
		t.Fatal(out, text, err)
	}
	unavailable = graduateSite
	out, text, err = c.ListRecentNotices(t.Context(), RecentNoticesQuery{Days: new(1)})
	if err != nil || len(out.Items) != 1 || len(out.Unavailable) != 1 || out.Unavailable[0] != "研究生院" || !strings.Contains(text, "结果不完整") || strings.Contains(text, "secret") {
		t.Fatal(out, text, err)
	}
	unavailable = "all"
	if out, text, err := c.ListRecentNotices(t.Context(), RecentNoticesQuery{}); !core.IsFailureCode(err, core.ErrNetwork) || out != nil || text != "" {
		t.Fatal(out, text, err)
	}
}

func TestNewsListAndRead(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(mainSite)
	jar.SetCookies(u, []*http.Cookie{{Name: "private", Value: "secret", Path: "/"}})
	client := &Client{HTTP: &http.Client{Jar: jar, Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatalf("non-public request: %v", req)
		}
		switch req.URL.String() {
		case mainSite + "/tg/index_2.html":
			return htmlResp(200, `<ul>
			<li><a href="/tg/20261001/35.html">AI 放假通知</a><span class="time">2026.10.02</span></li>
			<li><a href="/tg/20261001/35.html">重复</a></li>
			<li><a href="//other.invalid/tg/20261001/35.html">AI 外站</a></li>
			<li><a href="/tg/20261001/36.html">其他</a></li>
			</ul><script>$(".pagination").pagination("setPage",2,3)</script>`), nil
		case mainSite + "/tg/20261001/35.html":
			return htmlResp(200, `<h2 class="Article-title">AI 放假通知<small id="ivs_date">( 2026年10月02日 )</small></h2>
			<div class="Article_content "><p>正文 &amp; 日期</p><script>hidden</script><style>hidden</style><p hidden>hidden</p><img src="https://invalid"></div>`), nil
		case newsSite + "/tsfx/index.html":
			return htmlResp(200, `<a href="/jdzh/20261001/13.html"><p class="dot">交大科研</p><p class="des dot">简介</p><div class="time">2026年10月3日</div></a>
			<a href="/xsjz/20261001/37.html"><p class="dot">讲座</p></a>`), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL)
			return nil, nil
		}
	})}}
	page, text, err := client.ListNews(t.Context(), NewsQuery{Page: 2, Category: "notices", Query: "ａＩ"})
	if err != nil || len(page.Items) != 1 || page.Items[0].Date != "2026-10-02" || page.NextPage == nil || *page.NextPage != 3 || !strings.Contains(text, "tg/20261001/35") {
		t.Fatalf("page: %+v %q %v", page, text, err)
	}
	item, text, err := client.ReadNews(t.Context(), NewsReadQuery{ID: page.Items[0].ID})
	if err != nil || item.Title != "AI 放假通知" || item.Date != page.Items[0].Date || item.Body != "正文 & 日期" || !strings.Contains(text, item.URL) {
		t.Fatalf("detail: %+v %v", item, err)
	}
	page, _, err = client.ListNews(t.Context(), NewsQuery{Category: "research"})
	if err != nil || len(page.Items) != 1 || page.Items[0].Title != "交大科研" || page.Items[0].Date != "2026-10-03" || page.NextPage != nil {
		t.Fatalf("research: %+v %v", page, err)
	}
	page, _, err = client.ListNews(t.Context(), NewsQuery{Category: "research", Query: "无匹配"})
	if err != nil || page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("filter: %+v %v", page, err)
	}
}

func TestNewsInvalidDataAndRedirects(t *testing.T) {
	requests := 0
	client := &Client{HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		switch req.URL.Path {
		case "/zhxw/index.html":
			return htmlResp(200, "<p>unexpected</p>"), nil
		case "/jdyw/index.html":
			resp := htmlResp(302, "secret")
			resp.Header.Set("Location", "https://invalid.example/")
			return resp, nil
		case "/tg/20261001/35.html":
			return htmlResp(200, `<h2 class="Article-title">标题</h2>`), nil
		default:
			t.Fatalf("unexpected fetch %s", req.URL)
			return nil, nil
		}
	})}}
	for _, id := range []string{"https://invalid/", "../tg/20261001/35", "tg/20261001/35?token=secret", "xsjz/20261001/35", "tg/20261001/%2e%2e"} {
		if _, _, err := client.ReadNews(t.Context(), NewsReadQuery{ID: id}); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("accepted id %s", id)
		}
	}
	if _, _, err := client.ListNews(t.Context(), NewsQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	if _, _, err := client.ListNews(t.Context(), NewsQuery{Category: "headlines"}); !core.IsFailureCode(err, core.ErrNetwork) {
		t.Fatal(err)
	}
	if _, _, err := client.ReadNews(t.Context(), NewsReadQuery{ID: "tg/20261001/35"}); !core.IsFailureCode(err, core.ErrResponse) || requests != 3 {
		t.Fatalf("bad content: %v, %d", err, requests)
	}
}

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
		return &Client{HTTP: &http.Client{Jar: jar, Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != fmt.Sprintf("%ssearch/tzgg/%d/10", logisticsSite, page) || r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil || len(r.Form) != 1 || r.Form.Get("newsTitle") != "巴士" {
				t.Fatalf("unexpected %s %v", r.URL, r.Form)
			}
			return jsonResp(200, body), nil
		})}}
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
	browse := &Client{Now: func() time.Time { return time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC) }, HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != logisticsSite+"search/tzgg/1/10" || r.ParseForm() != nil || len(r.Form) != 0 {
			t.Fatalf("unexpected request %v %v", r.URL, r.Form)
		}
		return jsonResp(200, `{"code":200,"data":{"total":"2","pageNum":1,"pageSize":10,"pages":1,"nextPage":0,"list":[`+public+","+item2+`]}}`), nil
	})}}
	if p, _, err := browse.SearchLogisticsNotices(t.Context(), LogisticsQuery{Since: "today"}); err != nil || len(p.Items) != 1 || p.Items[0].Date != "2026-12-30" {
		t.Fatal(p, err)
	}
}
