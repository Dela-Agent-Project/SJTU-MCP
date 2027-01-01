package lectures

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/news"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestLectureDayFilterAndRead(t *testing.T) {
	const poster = `<a href="/xsjz/20261215/31.html"><div class="time">2027-01-01&nbsp;18:30—20:10</div>
	<p class="dot title">新年讲座</p><div class="tag dot">AI 论坛</div><div class="address">闵行 101</div>
	<div class="person">王老师</div></a>`
	c := &Client{Public: shared.Public{Now: func() time.Time { return time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC) }, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case news.Site + "/xsjz/index.html":
			return servicetest.HTML(200, `<a href="/xsjz/20261229/20.html"><div class="time">2026-12-30 09:00</div><p class="title">已结束</p></a>`+poster+poster+
				`<a href="/xsjz/20261220/41.html"><div class="time">2027-01-02 11：50-12：30</div><p class="title">次日</p></a>
				<a href="//other.invalid/xsjz/20261215/31.html">外链</a><script>f("setPage",1,2)</script>`), nil
		case news.Site + "/xsjz/20261215/31.html":
			return servicetest.HTML(200, `<h2 class="Article-title">新年讲座<br><small>— AI 论坛</small></h2><span id="ivs_date">2026年12月15日</span>
			<div class="Article-description LectureInfo">
			<p class="LectureTime">讲座时间：2027-01-01
			18:30—20:10</p><p class="LectureAdd">讲座地点：闵行 101</p>
			<p class="LecturePerson">主讲人：王老师</p><p class="LectureUnit">主办单位：学院</p>
			<p class="ContactPerson">secret</p></div>
			<div class="Article_content"><p>讲座介绍</p><script>secret</script></div>`), nil
		default:
			t.Fatalf("unexpected URL: %s", r.URL)
			return nil, nil
		}
	})}}
	page, text, err := c.ListLectures(t.Context(), LecturesQuery{Since: "today", Before: "2027-01-02"})
	if err != nil || page.Since != "2027-01-01" || page.NextPage == nil || *page.NextPage != 2 || len(page.Items) != 1 || page.Items[0].ID != "xsjz/20261215/31" || !strings.Contains(text, "闵行 101") {
		t.Fatalf("today %+v: %v", page, err)
	}
	for _, q := range []string{"新年", "王老师", "ａｉ", "闵行"} {
		r, _, err := c.ListLectures(t.Context(), LecturesQuery{Query: q})
		if err != nil || len(r.Items) != 1 || r.Items[0].Title != "新年讲座" {
			t.Fatalf("query %q: %+v %v", q, r, err)
		}
	}
	d, text, err := c.ReadLecture(t.Context(), LectureReadQuery{ID: page.Items[0].ID})
	if err != nil || d.Title != page.Items[0].Title || d.Series != page.Items[0].Series ||
		d.Speaker != "王老师" || d.Location != "闵行 101" || d.Organizer != "学院" || d.Time != "2027-01-01 18:30—20:10" || d.Body != "讲座介绍" || strings.Contains(text, "secret") {
		t.Fatalf("detail %+v: %v", d, err)
	}
}

func TestLectureValidation(t *testing.T) {
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/xsjz/index_2.html" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		return servicetest.HTML(200, `<a href="/xsjz/20261215/31.html"><p class="title">标题</p><span class="time">日期待定</span></a>`), nil
	})}}
	if _, _, err := c.ReadLecture(t.Context(), LectureReadQuery{ID: "xsjz/20260102/1?secret"}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	for _, q := range []LecturesQuery{{Since: "2026-12-01", Before: "2026-12-01"}, {Before: "today"}, {Since: "2026-02-29"}, {Since: "2026-02-01 12:00"}, {Page: -1}} {
		if _, _, err := c.ListLectures(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	if _, _, err := c.ListLectures(t.Context(), LecturesQuery{Page: 2}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}
