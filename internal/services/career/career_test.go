package career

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

func careerSample(t *testing.T, endpoint string, want url.Values, payload string) *Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	site, _ := url.Parse(careerSite)
	jar.SetCookies(site, []*http.Cookie{{Name: "private", Value: "secret", Path: "/"}})
	return &Client{Public: shared.NewPublic(&http.Client{Jar: jar, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != careerSite+endpoint || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil || r.PostForm.Encode() != want.Encode() {
			t.Fatalf("unexpected request: %s %v", r.URL, r.PostForm)
		}
		return servicetest.JSON(200, payload), nil
	})}, func() time.Time { return time.Date(2026, 9, 20, 16, 15, 0, 0, time.UTC) })}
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
	if got := careerField("Node.js/ASP.NET开发岗 ASP.NET/C#"); got != "Node.js/ASP.NET开发岗 ASP.NET/C#" {
		t.Fatal(got)
	}
	for _, link := range []string{"meet.example.live/room?code=TEST", "apply.example.jobs/submit?t=TEST", "ASP.NET/C#?t=TEST", "https://node.js/ASP.NET", "Node.js/ASP.NET/path"} {
		if got := careerField(link); got != "[链接已省略]" {
			t.Errorf("unexpected link in %q", got)
		}
	}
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

const careerJob = `{"zpxxid":"276395848139673600","xxlb":"sxzpxx","zpzt":"软件实习","dwmc":"测试公司","hyyjmc":"技术服务","szxmc":"上海市徐汇区","zwmcs":"开发","fbrq":"2026-09-10","zpjzrq":"2026-09-21","zpxxwz":"https://example.org/secret","jltdyx":"secret","zpxxEditor":"secret"}`

func TestCareerPostingsAndRoles(t *testing.T) {
	form := url.Values{"dwmc": {"研发 & 测试"}, "zwmc": {"开发"}, "zyyqmc": {"计算机"}}
	q := JobPostingsQuery{Kind: "internship", Role: "开发", Query: "研发 & 测试", Major: "计算机"}
	c := careerSample(t, "zpxx/search/sxzpxx/1/10", form, careerPayload(1, 1, careerJob))
	list, text, err := c.SearchJobPostings(t.Context(), q)
	raw, _ := json.Marshal(list)
	if err != nil || len(list.Items) != 1 || list.Items[0].DeadlineStatus != "今天截止，具体时间请核对原文" || list.Items[0].URL != careerSite+"zpxx/view/sxzpxx/276395848139673600" || strings.Contains(string(raw)+text, "secret") {
		t.Fatalf("%s %s %v", raw, text, err)
	}
	id := list.Items[0].ID
	detail := func(roles string) string {
		return `{"code":200,"data":` + strings.TrimSuffix(careerJob, "}") + `,"sfdlck":"否","zwxxList":[` + roles + `]}}`
	}
	role := `{"zwmc":"Node.js/ASP.NET开发","gzdz":"上海市闵行区","xlyqmc":"本科","zyyqmc":"计算机","zwms":"secret","zpyx":"secret","zpdh":"secret"}`
	payload := detail(strings.Repeat(role+",", 10) + role)
	c = careerSample(t, "zpxx/data/zpxx/"+id, url.Values{}, payload)
	job, text, err := c.GetJobPosting(t.Context(), JobPostingQuery{ID: id})
	raw, _ = json.Marshal(job)
	if err != nil || job.TotalRoles != 11 || len(job.Roles) != 10 || job.NextPage == nil || *job.NextPage != 2 || job.Posting.EmployerRegion != "上海市徐汇区" || job.Roles[0].Location != "上海市闵行区" || job.Roles[0].Education != "本科" || job.Roles[0].Name != "Node.js/ASP.NET开发" || strings.Contains(string(raw)+text, "secret") {
		t.Fatalf("%s %s %v", raw, text, err)
	}
	page := 2
	job, _, err = c.GetJobPosting(t.Context(), JobPostingQuery{ID: id, Page: &page})
	if err != nil || len(job.Roles) != 1 || job.NextPage != nil {
		t.Fatalf("%+v %v", job, err)
	}
	c = careerSample(t, "zpxx/data/zpxx/"+id, url.Values{}, detail(""))
	if job, text, err := c.GetJobPosting(t.Context(), JobPostingQuery{ID: id}); err != nil || job.TotalRoles != 0 || !strings.Contains(text, "未单列岗位") {
		t.Fatalf("%s %v", text, err)
	}
	for _, broken := range []string{
		strings.Replace(payload, id, "88", 1),
		strings.Replace(payload, `"否"`, `"是"`, 1),
		detail(`{"zpxxid":"123","zwmc":"secret"}`),
		`{"code":403,"message":"secret"}`,
	} {
		c = careerSample(t, "zpxx/data/zpxx/"+id, url.Values{}, broken)
		if out, text, err := c.GetJobPosting(t.Context(), JobPostingQuery{ID: id}); err == nil || out != nil || text != "" || strings.Contains(err.Error(), "secret") {
			t.Fatalf("%s %v", text, err)
		}
	}
}

func TestCareerJobDatesAndCategory(t *testing.T) {
	item := strings.Replace(careerJob, "sxzpxx", "zpxx", 1)
	for deadline, status := range map[string]string{"2026-09-18": "已过所列截止日", "2027-03-31": "未到所列截止日", "": "截止日期未列出", "2026-09-01": "截止日期早于发布日期，请核对原文"} {
		body := careerPayload(1, 1, strings.Replace(item, "2026-09-21", deadline, 1))
		c := careerSample(t, "zpxx/search/zpxx/1/10", url.Values{}, body)
		out, _, err := c.SearchJobPostings(t.Context(), JobPostingsQuery{})
		if err != nil || len(out.Items) != 1 || out.Items[0].DeadlineStatus != status {
			t.Fatalf("%+v %v", out, err)
		}
	}
	for _, broken := range []string{careerJob, strings.Replace(item, "2026-09-21", "2026-09-31", 1), strings.Replace(item, "276395848139673600", "../x", 1)} {
		c := careerSample(t, "zpxx/search/zpxx/1/10", url.Values{}, careerPayload(1, 1, broken))
		if out, _, err := c.SearchJobPostings(t.Context(), JobPostingsQuery{}); err == nil || out != nil {
			t.Fatal("bad response accepted")
		}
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
