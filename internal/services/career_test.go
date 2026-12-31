package services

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
)

func careerSample(t *testing.T, endpoint string, want url.Values, payload string) *Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	site, _ := url.Parse(careerSite)
	jar.SetCookies(site, []*http.Cookie{{Name: "private", Value: "secret", Path: "/"}})
	return &Client{
		Now: func() time.Time { return time.Date(2026, 9, 20, 16, 15, 0, 0, time.UTC) },
		HTTP: &http.Client{Jar: jar, Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != careerSite+endpoint || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil || r.PostForm.Encode() != want.Encode() {
				t.Fatalf("unexpected request: %s %v", r.URL, r.PostForm)
			}
			return jsonResp(200, payload), nil
		})},
	}
}

const careerTalk = `{"xjhid":"186203121389801472","xjhzt":"<b>校招</b>","jbrq":"2026-09-21","jbsjdmc":"09:00-10:00","shzt":"03","jbxs":"01","cdmc":"学术厅","jbxqmc":"闵行","xsxjhwz":"https://example.org/?secret","yurl":"secret"}`

func careerPayload(total, page int, items ...string) string {
	return fmt.Sprintf(`{"code":200,"data":{"pageNum":%d,"pageSize":10,"total":"%d","list":[%s]}}`, page, total, strings.Join(items, ","))
}

func TestCareerEvents(t *testing.T) {
	cancel := strings.NewReplacer(`"03"`, `"05"`, "186203121389801472", "113").Replace(careerTalk)
	form := url.Values{"jbrqFlag": {"10"}, "jbrqs": {"2026-09-21"}, "dwmc": {"研发 & 测试"}}
	c := careerSample(t, "xjhxx/search/01/1/10", form, careerPayload(2, 1, careerTalk, cancel))
	out, text, err := c.ListCareerEvents(t.Context(), CareerEventsQuery{When: "today", Query: "研发 & 测试"})
	raw, _ := json.Marshal(out)
	if err != nil || len(out.Items) != 2 || out.When != "2026-09-21" || out.Items[0].Title != "校招" || out.Items[0].Location != "闵行 学术厅" ||
		out.Items[0].URL != careerSite+"xjhxx/view/186203121389801472" || out.Items[1].Status != "已取消" || out.Items[1].URL != "" ||
		strings.Contains(string(raw)+text, "secret") || !strings.Contains(text, "已取消") {
		t.Fatalf("%s %q %v", raw, text, err)
	}
	stale := strings.NewReplacer("2026-09-21", "2026-09-19", "186203121389801472", "114").Replace(careerTalk)
	c = careerSample(t, "xjhxx/search/01/1/10", url.Values{"jbrqFlag": {"00"}}, careerPayload(3, 1, cancel, stale, careerTalk))
	out, _, err = c.ListCareerEvents(t.Context(), CareerEventsQuery{})
	if err != nil || len(out.Items) != 1 || out.Items[0].Status != "即将举办" {
		t.Fatalf("%+v %v", out, err)
	}

	page := 2
	online := strings.Replace(careerTalk, `"jbxs":"01"`, `"jbxs":"02"`, 1)
	c = careerSample(t, "xjhxx/search/02/2/10", url.Values{"jbrqFlag": {"10"}}, careerPayload(11, 2, online))
	out, text, err = c.ListCareerEvents(t.Context(), CareerEventsQuery{Kind: "online", When: "all", Page: &page})
	if err != nil || out.NextPage != nil || len(out.Items) != 1 || out.Items[0].Location != "" || strings.Contains(text, "secret") {
		t.Fatalf("%s %v", text, err)
	}

	fair := `{"zphid":"902","zphzt":"双选会","zphlb":"20","jbkssj":"2026-09-20 09:00","jbjssj":"2026-09-21 17:00","jbdd":"体育馆"}`
	remote := strings.NewReplacer("902", "903", `"20"`, `"40"`, "体育馆", "https://example.org/secret").Replace(fair)
	c = careerSample(t, "zphxx/search/1/10", url.Values{"jbrqFlag": {"10"}, "zphzt": {"秋季"}}, careerPayload(2, 1, fair, remote))
	out, text, err = c.ListCareerEvents(t.Context(), CareerEventsQuery{Kind: "fair", When: "all", Query: "秋季"})
	if err != nil || len(out.Items) != 2 || out.Items[0].Status != "进行中" || out.Items[0].URL != careerSite+"zphxx/view/902" || out.Items[1].URL != "" || strings.Contains(text, "secret") || !strings.Contains(text, "2026-09-21 17:00") {
		t.Fatalf("%s %v", text, err)
	}
}

func TestCareerNoEndAndMeetingLinks(t *testing.T) {
	if got := careerField("Node.js开发岗校招宣讲会 ASP.NET岗 meeting.example.cn会议"); got != "Node.js开发岗校招宣讲会 ASP.NET岗 [链接已省略]会议" {
		t.Fatal(got)
	}
	item := strings.NewReplacer("09:00-10:00", "00:05", "学术厅", "会议 //example.org/secret", "校招", "校招 meeting.example.org/secret").Replace(careerTalk)
	c := careerSample(t, "xjhxx/search/01/1/10", url.Values{"jbrqFlag": {"10"}}, careerPayload(1, 1, item))
	out, text, err := c.ListCareerEvents(t.Context(), CareerEventsQuery{When: "all"})
	if err != nil || len(out.Items) != 1 || out.Items[0].End != "" || out.Items[0].Start != "2026-09-21 00:05" || !strings.Contains(text, "结束时间待核对") || strings.Contains(text, "已结束") || strings.Contains(text, "example.org") || strings.Contains(text, "secret") {
		t.Fatalf("%s %v", text, err)
	}
}

func TestCareerInvalidResponses(t *testing.T) {
	query := CareerEventsQuery{When: "today"}
	form := url.Values{"jbrqFlag": {"10"}, "jbrqs": {"2026-09-21"}}
	for _, body := range []string{
		careerPayload(1, 1, strings.Replace(careerTalk, "2026-09-21", "2026-09-22", 1)),
		careerPayload(1, 1, strings.Replace(careerTalk, "186203121389801472", "../x", 1)),
		careerPayload(1, 1, strings.Replace(careerTalk, "09:00", "11:00", 1)),
		careerPayload(2, 1, careerTalk, careerTalk),
		careerPayload(11, 2, careerTalk),
		careerPayload(1, 1),
		`{"code":200,"data":{"pageNum":1,"pageSize":10,"total":"0","list":null}}`,
		`{"code":500,"message":"secret"}`,
	} {
		c := careerSample(t, "xjhxx/search/01/1/10", form, body)
		if out, text, err := c.ListCareerEvents(t.Context(), query); err == nil || core.SafeFailure(err).Code != core.ErrResponse || out != nil || text != "" || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unexpected response: %+v %s %v", out, text, err)
		}
	}
	c := careerSample(t, "xjhxx/search/01/1/10", form, `{"code":403,"message":"secret"}`)
	if _, _, err := c.ListCareerEvents(t.Context(), query); err == nil || core.SafeFailure(err).Code != core.ErrDenied || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
	c = careerSample(t, "xjhxx/search/01/1/10", form, careerPayload(0, 1))
	if out, _, err := c.ListCareerEvents(t.Context(), query); err != nil || out.Items == nil || len(out.Items) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}
