package notices

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/graduate"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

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
	c := &Client{Public: shared.Public{Now: func() time.Time { return time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC) }, Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" || req.URL.RawQuery != "" {
			t.Errorf("unexpected request to %s", req.URL)
		}
		if unavailable == "all" || unavailable != "" && strings.HasPrefix(req.URL.String(), unavailable) {
			return servicetest.HTML(503, "secret"), nil
		}
		switch req.URL.String() {
		case "https://www.sjtu.edu.cn" + "/tg/index.html":
			return servicetest.HTML(200, school), nil
		case "https://jwc.sjtu.edu.cn/xwtg/tztg.htm":
			return servicetest.HTML(200, jwc), nil
		case graduate.Site + "/announcement":
			return servicetest.HTML(200, grad), nil
		case "https://houqin.sjtu.edu.cn/web/news/" + "search/tzgg/1/10":
			if req.Method != "POST" || req.ParseForm() != nil || len(req.PostForm) != 0 {
				t.Error("sent search to logistics")
			}
			return servicetest.JSON(200, logistics), nil
		default:
			t.Errorf("unexpected target %s", req.URL)
			return servicetest.HTML(404, ""), nil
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
	unavailable = graduate.Site
	out, text, err = c.ListRecentNotices(t.Context(), RecentNoticesQuery{Days: new(1)})
	if err != nil || len(out.Items) != 1 || len(out.Unavailable) != 1 || out.Unavailable[0] != "研究生院" || !strings.Contains(text, "结果不完整") || strings.Contains(text, "secret") {
		t.Fatal(out, text, err)
	}
	unavailable = "all"
	if out, text, err := c.ListRecentNotices(t.Context(), RecentNoticesQuery{}); !core.IsFailureCode(err, core.ErrNetwork) || out != nil || text != "" {
		t.Fatal(out, text, err)
	}
}
