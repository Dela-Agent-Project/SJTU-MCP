package jwc

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestJWCListAndPagination(t *testing.T) {
	const rows = `<div class="Newslist"><ul>
	<li><div class="sj"><h2>03</h2><p>2026.05</p></div><div class="wz"><a href="/content.jsp?urltype=news.NewsContentUrl&amp;wbtreeid=1222&amp;wbnewsid=101"><h2>选课通知</h2></a><p>摘要</p></div></li>
	<li><div class="wz"><a href="/info/1257/33.htm"><h2>校历</h2></a></div></li>
	<li><div class="wz"><a href="https://other.invalid/info/1257/31.htm">校外</a></div></li>
	<li><div class="wz"><a href="/info/1257/33.htm">校历重复链接</a></div></li></ul></div>`
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.String() {
		case Site + "/xwtg/tztg.htm":
			return servicetest.HTML(200, strings.ReplaceAll(rows, `href="/`, `href="../`)+`<span class="p_no_d">1</span><span class="p_next p_fun"><a href="tztg/4.htm">下页</a></span>`), nil
		case Site + "/xwtg/tztg/3.htm":
			return servicetest.HTML(200, strings.ReplaceAll(rows, `href="/`, `href="../../`)+`<span class="p_no_d">3</span><span class="p_next"><a href="2.htm">下页</a></span>`), nil
		case Site + "/xwtg/tztg/1.htm":
			return servicetest.HTML(200, rows+`<span class="p_no_d">4</span>`), nil
		default:
			t.Fatalf("unexpected URL: %s", r.URL)
			return nil, nil
		}
	})}}
	out, _, err := c.ListJWCNotices(t.Context(), JWCQuery{})
	if err != nil || len(out.Items) != 2 || out.Items[0].Date != "2026-05-03" || out.Items[0].ID != "content/1222/101" || out.Items[0].Title != "选课通知" || out.Items[1].ID != "info/1257/33" {
		t.Fatalf("first page: %+v, %v", out, err)
	}
	out, text, err := c.ListJWCNotices(t.Context(), JWCQuery{Page: 3, Query: "选课"})
	if err != nil || len(out.Items) != 1 || out.NextPage == nil || *out.NextPage != 4 || !strings.Contains(text, "content/1222/101") || calls != 3 {
		t.Fatalf("archive: %+v, %v, %d", out, err, calls)
	}
	if _, _, err := c.ListJWCNotices(t.Context(), JWCQuery{Page: 5}); !core.IsFailureCode(err, core.ErrPagination) {
		t.Fatalf("wrong archive page: %v", err)
	}
	if _, _, err := c.ListJWCNotices(t.Context(), JWCQuery{Page: 6}); !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatalf("past end: %v", err)
	}
}

func TestJWCArticleAndCalendar(t *testing.T) {
	const attach = `/system/_content/download.jsp?urltype=news.DownloadAttachUrl&owner=1234&wbfileid=ABCDEFABCDEFABCDEF12345678912345`
	const head = `<div class="content-title"><h3>标题</h3><i>发布日期：2026-06-17 点击量：<script>secret</script></i></div>`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case Site + "/info/1252/10.htm":
			return servicetest.HTML(200, head+`<div class="v_news_content"><img src="/image.png"></div><div class="Newslist2">
			<a href="`+attach+`">校历.pdf</a><a href="`+attach+`">重复</a>
			<a href="//other.invalid`+attach+`">站外文件</a><a href="`+attach+`&token=secret">不可信</a></div>`), nil
		case Site + "/content.jsp?urltype=news.NewsContentUrl&wbtreeid=1222&wbnewsid=101":
			return servicetest.HTML(200, head+`<div class="v_news_content"><p>考试通知<script>secret</script></p></div>`), nil
		case Site + "/info/12/34.htm":
			return servicetest.HTML(200, head+`<div class="v_news_content"> </div>`), nil
		default:
			t.Fatalf("unexpected URL: %s", r.URL)
			return nil, nil
		}
	})}}
	out, text, err := c.ReadJWCNotice(t.Context(), JWCReadQuery{ID: "info/1252/10"})
	if err != nil || len(out.Attachments) != 1 || out.Attachments[0].URL != Site+attach || !strings.Contains(text, "校历.pdf") || strings.Contains(text, "secret") || !strings.Contains(out.Body, "附件") {
		t.Fatalf("calendar: %+v %v", out, err)
	}
	out, _, err = c.ReadJWCNotice(t.Context(), JWCReadQuery{ID: "content/1222/101"})
	if err != nil || out.Title != "标题" || out.Body != "考试通知" || out.Date != "2026-06-17" {
		t.Fatalf("notice: %+v %v", out, err)
	}
	if _, _, err := c.ReadJWCNotice(t.Context(), JWCReadQuery{ID: "info/12/34"}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	for _, id := range []string{"content/22/1?bad", "info/1/%2e", "../info/1/2", "https://invalid.example/info/1/2.htm"} {
		if _, _, err := c.ReadJWCNotice(t.Context(), JWCReadQuery{ID: id}); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("unexpected acceptance %q", id)
		}
	}
}
