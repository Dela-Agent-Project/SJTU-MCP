package news

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestNewsListAndRead(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(mainSite)
	jar.SetCookies(u, []*http.Cookie{{Name: "private", Value: "secret", Path: "/"}})
	client := &Client{Public: shared.NewPublic(&http.Client{Jar: jar, Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatalf("non-public request: %v", req)
		}
		switch req.URL.String() {
		case mainSite + "/tg/index_2.html":
			return servicetest.HTML(200, `<ul>
			<li><a href="/tg/20261001/35.html">AI 放假通知</a><span class="time">2026.10.02</span></li>
			<li><a href="/tg/20261001/35.html">重复</a></li>
			<li><a href="//other.invalid/tg/20261001/35.html">AI 外站</a></li>
			<li><a href="/tg/20261001/36.html">其他</a></li>
			</ul><script>$(".pagination").pagination("setPage",2,3)</script>`), nil
		case mainSite + "/tg/20261001/35.html":
			return servicetest.HTML(200, `<h2 class="Article-title">AI 放假通知<small id="ivs_date">( 2026年10月02日 )</small></h2>
			<div class="Article_content "><p>正文 &amp; 日期</p><script>hidden</script><style>hidden</style><p hidden>hidden</p><img src="https://invalid"></div>`), nil
		case Site + "/tsfx/index.html":
			return servicetest.HTML(200, `<a href="/jdzh/20261001/13.html"><p class="dot">交大科研</p><p class="des dot">简介</p><div class="time">2026年10月3日</div></a>
			<a href="/xsjz/20261001/37.html"><p class="dot">讲座</p></a>`), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL)
			return nil, nil
		}
	})}, nil)}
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
	client := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		requests++
		switch req.URL.Path {
		case "/zhxw/index.html":
			return servicetest.HTML(200, "<p>unexpected</p>"), nil
		case "/jdyw/index.html":
			resp := servicetest.HTML(302, "secret")
			resp.Header.Set("Location", "https://invalid.example/")
			return resp, nil
		case "/tg/20261001/35.html":
			return servicetest.HTML(200, `<h2 class="Article-title">标题</h2>`), nil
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
