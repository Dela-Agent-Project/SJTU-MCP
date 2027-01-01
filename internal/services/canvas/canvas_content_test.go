package canvas

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasCourseFolderScopeAndPaging(t *testing.T) {
	const folders = `[{"id":1,"name":"course files","full_name":"course files","context_id":8,"context_type":"Course","parent_folder_id":null},
	{"id":2,"name":"PDF","full_name":"course files/PDF","context_id":8,"context_type":"Course","parent_folder_id":1,"folders_count":1,"files_count":2,"files_url":"secret-marker"},
	{"id":3,"name":"复习","full_name":"course files/PDF/复习","context_id":8,"context_type":"Course","parent_folder_id":2,"locked_for_user":true},
	{"id":5,"name":"复习","full_name":"course files/复习","context_id":8,"context_type":"Course","parent_folder_id":1},
	{"id":4,"name":"secret-marker","full_name":"course files/secret-marker","context_id":8,"context_type":"Course","parent_folder_id":1,"hidden_for_user":true}]`
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.RequestURI() {
		case "/api/v1/courses/8/folders?per_page=50":
			return servicetest.JSON(200, folders), nil
		case "/api/v1/courses/8/files?per_page=50":
			r := servicetest.JSON(200, `[{"id":41,"folder_id":3,"display_name":"secret-marker.pdf"},{"id":42,"folder_id":2,"hidden_for_user":true,"display_name":"secret-marker.pdf"},
				{"id":43,"folder_id":2,"display_name":"A.PDF https://oc.sjtu.edu.cn/files/43?verifier=secret-marker","url":"secret-marker"}]`)
			r.Header.Set("Link", `<https://oc.sjtu.edu.cn/api/v1/courses/8/files?page=2&per_page=50>; rel="next"`)
			return r, nil
		case "/api/v1/courses/8/files?page=2&per_page=50":
			return servicetest.JSON(200, `[{"id":44,"folder_id":2,"display_name":"课件.txt"},{"id":45,"folder_id":2,"display_name":"复习.pdf","locked_for_user":true}]`), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})
	q := CanvasFolderQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8}}
	p, text, err := c.ListCanvasFolders(t.Context(), q)
	raw, _ := json.Marshal(p)
	if err != nil || len(p.Items) != 4 || p.Items[0].ParentID != nil || p.Items[2].ParentID == nil || *p.Items[2].ParentID != 2 || !strings.Contains(text, "文件 2") || !strings.Contains(text, "[锁定]") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
	q.Folder, q.Query = new(2), "复习"
	p, text, err = c.ListCanvasFolders(t.Context(), q)
	if err != nil || len(p.Items) != 1 || p.Items[0].ID != 3 || !strings.Contains(text, "[parentId=2]") || strings.Contains(text, "[parentId=1]") {
		t.Fatal(p, text, err)
	}
	q.Folder, q.Query = new(1), "ｐｄｆ"
	p, text, err = c.ListCanvasFolders(t.Context(), q)
	if err != nil || len(p.Items) != 1 || p.Items[0].ID != 2 || !strings.Contains(text, "course files/PDF") {
		t.Fatal(p, text, err)
	}
	q.Folder, q.Limit = new(2), 1
	f, text, err := c.ListCanvasFiles(t.Context(), q)
	raw, _ = json.Marshal(f)
	if err != nil || len(f.Items) != 1 || f.Items[0].ID != 43 || f.Items[0].FolderID != 2 || f.NextPage == nil || *f.NextPage != 2 || strings.Contains(string(raw)+text, "secret-marker") || !strings.Contains(text, "https://oc.sjtu.edu.cn/courses/8/files/43") {
		t.Fatal(f, text, err)
	}
	q.Page = 2
	f, text, err = c.ListCanvasFiles(t.Context(), q)
	if err != nil || len(f.Items) != 1 || f.Items[0].ID != 45 || !f.Items[0].Locked || f.NextPage != nil || !strings.Contains(text, "[锁定]") {
		t.Fatal(f, text, err)
	}
	q.Page, q.Folder = 1, new(99)
	f, _, err = c.ListCanvasFiles(t.Context(), q)
	if err != nil || len(f.Items) != 0 || f.NextPage != nil {
		t.Fatal(f, err)
	}
}

func TestCanvasFolderContextAndInvalidID(t *testing.T) {
	data := ""
	calls := 0
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) { calls++; return servicetest.JSON(200, data), nil })
	for _, q := range []CanvasFolderQuery{{}, {CanvasCourseQuery: CanvasCourseQuery{Course: 8}, Folder: new(0)}, {CanvasCourseQuery: CanvasCourseQuery{Course: 8}, Folder: new(-1)}} {
		if _, _, err := c.ListCanvasFolders(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err)
		}
		if _, _, err := c.ListCanvasFiles(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err)
		}
	}
	q := CanvasFolderQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8}, Folder: new(2)}
	for _, data = range []string{
		`[{"id":1,"name":"personal","full_name":"personal","context_id":8,"context_type":"User"}]`,
		`[{"id":1,"name":"unrelated","full_name":"unrelated","context_id":9,"context_type":"Course"}]`,
		`[{"id":1,"name":"bad","full_name":"bad","context_id":8,"context_type":"Course","parent_folder_id":1}]`,
		`[{"id":1,"name":"bad","full_name":"bad","context_id":8,"context_type":"Course","files_count":-1}]`,
	} {
		if p, text, err := c.ListCanvasFolders(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || len(p.Items) != 0 || text != "" {
			t.Fatal(p, text, err)
		}
	}
	data = `[{"id":1,"display_name":"missing-folder-id"}]`
	if f, text, err := c.ListCanvasFiles(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || len(f.Items) > 0 || text != "" {
		t.Fatal(f, text, err)
	}
}

func TestCanvasDiscussionIndex(t *testing.T) {
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.RequestURI() {
		case "/api/v1/courses/8/discussion_topics?exclude_context_module_locked_topics=true&order_by=recent_activity&per_page=50":
			r := servicetest.JSON(200, `[{"id":1,"title":"Lab 已读","read_state":"read","unread_count":0},
			{"id":2,"title":"Lab 入门","read_state":"unread","unread_count":0,"discussion_subentry_count":0,"last_reply_at":"2026-03-01T16:00:00Z","pinned":true,"require_initial_post":true,"message":"secret-marker","author":{"name":"secret-marker"}},
			{"id":3,"title":"Lab secret-marker","read_state":"unread","is_announcement":true},
			{"id":4,"title":"Lab secret-marker","read_state":"unread","published":false}]`)
			r.Header.Set("Link", `<https://oc.sjtu.edu.cn/api/v1/courses/8/discussion_topics?exclude_context_module_locked_topics=true&order_by=recent_activity&page=2&per_page=50>; rel="next"`)
			return r, nil
		case "/api/v1/courses/8/discussion_topics?exclude_context_module_locked_topics=true&order_by=recent_activity&page=2&per_page=50":
			return servicetest.JSON(200, `[{"id":5,"title":"Lab 作业 https://oc.sjtu.edu.cn/files/1?verifier=secret-marker","read_state":"read","unread_count":3,"discussion_subentry_count":7,"last_reply_at":"2026-03-01T16:00:00Z","locked":true,"html_url":"secret-marker"},
			{"id":6,"title":"课程答疑","read_state":"unread"},{"id":7,"title":"Lab 分组"}]`), nil
		case "/api/v1/courses/8/discussion_topics?only_announcements=true&per_page=50":
			return servicetest.JSON(200, `[{"id":8,"title":"公告 https://oc.sjtu.edu.cn/files/2?verifier=secret-marker","message":"<p>报名 https://oc.sjtu.edu.cn/files/1?verifier=secret-marker</p>"}]`), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})
	q := CanvasDiscussionsQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8, Query: "Ｌａｂ", Limit: 1}, UnreadOnly: true}
	p, text, err := c.ListCanvasDiscussions(t.Context(), q)
	raw, _ := json.Marshal(p)
	if err != nil || len(p.Items) != 1 || p.Items[0].ID != 2 || p.NextPage == nil || *p.NextPage != 2 || !strings.Contains(text, "主题未读") || !strings.Contains(text, "未读回复 0") || !strings.Contains(text, "置顶") || !strings.Contains(text, "先发言") || !strings.Contains(text, "最近活动") || strings.Contains(text, "最近回复") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
	q.Page = 2
	p, text, err = c.ListCanvasDiscussions(t.Context(), q)
	raw, _ = json.Marshal(p)
	if err != nil || len(p.Items) != 1 || p.Items[0].ID != 5 || p.NextPage != nil || p.Items[0].LastActivityAt != "2026-03-02T00:00:00+08:00" || !strings.Contains(text, "回复 7") || !strings.Contains(text, "未读回复 3") || !strings.Contains(text, "已关闭评论") || !strings.Contains(text, "https://oc.sjtu.edu.cn/courses/8/discussion_topics/5") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
	p, text, err = c.ListCanvasDiscussions(t.Context(), CanvasDiscussionsQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8}})
	if err != nil || len(p.Items) != 5 || strings.Contains(text, "secret-marker") {
		t.Fatal(p, text, err)
	}
	a, text, err := c.ListCanvasAnnouncements(t.Context(), CanvasListQuery{Course: 8})
	raw, _ = json.Marshal(a)
	if err != nil || len(a.Items) != 1 || !strings.Contains(text, "报名") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(a, text, err)
	}
}

func TestCanvasDiscussionInvalidResponse(t *testing.T) {
	for _, body := range []string{`[{"id":0,"title":"A"}]`, `[{"id":1,"title":"A","unread_count":-1}]`, `[{"id":1,"title":"A","read_state":"other"}]`} {
		c := canvasFixture(t, func(req *http.Request) (*http.Response, error) { return servicetest.JSON(200, body), nil })
		if _, _, err := c.ListCanvasDiscussions(t.Context(), CanvasDiscussionsQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8}}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(err)
		}
	}
}

func TestCanvasContentNavigation(t *testing.T) {
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("per_page") != "50" || req.URL.Query().Has("student_id") || req.URL.Query().Has("include[]") {
			t.Fatal(req.URL)
		}
		switch req.URL.Path {
		case "/api/v1/courses/8/modules":
			return servicetest.JSON(200, `[{"id":42,"name":"复习资料","position":2,"state":"started","items_count":3,"items_url":"secret","items":[{"url":"secret"}]}]`), nil
		case "/api/v1/courses/8/modules/42/items":
			return servicetest.JSON(200, `[{"id":1,"title":"导读","type":"SubHeader","position":1,"module_id":42},
			{"id":2,"title":"课程大纲","module_id":42,"type":"Page","page_url":"课程-大纲","indent":1,"position":2,"completion_requirement":{"completed":false}},
			{"id":3,"title":"课程文件","module_id":42,"type":"File","content_id":20,"position":3,"url":"secret","html_url":"secret","completion_requirement":{"completed":true}},
			{"id":4,"title":"外部工具","module_id":42,"type":"ExternalTool","external_url":"secret","position":4}]`), nil
		case "/api/v1/courses/8/pages":
			return servicetest.JSON(200, `[{"page_id":10,"title":"课程大纲","url":"课程-大纲","body":"secret","html_url":"secret","updated_at":"2027-01-01T12:00:00Z"}]`), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})
	q := CanvasCourseQuery{Course: 8}
	chapters, text, err := c.ListCanvasModules(t.Context(), q)
	if err != nil || len(chapters.Items) != 1 || chapters.Items[0].Position != 2 || chapters.Items[0].State != "started" || !strings.Contains(text, "3 项") || strings.Contains(text, "secret") {
		t.Fatal(chapters, text, err)
	}
	items, text, err := c.ListCanvasModuleItems(t.Context(), CanvasModuleItemsQuery{CanvasCourseQuery: q, Module: chapters.Items[0].ID})
	dump, _ := json.Marshal(items)
	if err != nil || len(items.Items) != 4 || items.Items[0].URL != "" || items.Items[0].Completed != nil || items.Items[1].Slug != "课程-大纲" || items.Items[2].ContentID != 20 ||
		!strings.Contains(text, "未完成") || !strings.Contains(text, "已完成") || strings.Contains(text+string(dump), "secret") {
		t.Fatal(items, text, err)
	}
	q.Query = "大纲"
	directory, text, err := c.ListCanvasPages(t.Context(), q)
	dump, _ = json.Marshal(directory)
	if err != nil || len(directory.Items) != 1 || directory.Items[0].Slug != items.Items[1].Slug || !strings.Contains(text, "20:00") || strings.Contains(text+string(dump), "secret") {
		t.Fatal(directory, text, err)
	}
}

func TestCanvasReadPageAndLocks(t *testing.T) {
	body := `{"page_id":10,"title":"提纲","url":"课程-大纲","body":"<p>必读 &amp; 选读</p><script>secret</script><img src='secret'><a href='secret'>文章</a>","html_url":"secret","last_edited_by":{"name":"secret"}}`
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/api/v1/courses/8/pages/课程-大纲" || req.URL.RawQuery != "" {
			t.Fatal(req.URL)
		}
		return servicetest.JSON(200, body), nil
	})
	q := CanvasReadPageQuery{Course: 8, Slug: "课程-大纲", ConfirmView: true}
	p, text, err := c.ReadCanvasPage(t.Context(), q)
	dump, _ := json.Marshal(p)
	if err != nil || !strings.Contains(p.Body, "必读 & 选读") || !strings.Contains(p.Body, "文章") || !strings.HasPrefix(p.URL, canvasOrigin+"/courses/8/pages/%") ||
		strings.Contains(text+string(dump), "secret") {
		t.Fatal(p, text, err)
	}
	body = `{"page_id":10,"title":"提纲","url":"课程-大纲","locked_for_user":true,"body":"secret"}`
	if p, text, err := c.ReadCanvasPage(t.Context(), q); !core.IsFailureCode(err, core.ErrDenied) || p.Body != "" || text != "" {
		t.Fatal(p, text, err)
	}
	body = `{"page_id":8,"title":"其他","url":"wrong","body":"secret"}`
	if _, _, err := c.ReadCanvasPage(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	for _, markup := range []string{
		`<p>文本 https://oc.sjtu.edu.cn/files/1/download?verifier=secret</p><a href="secret">/files/1?access_token=secret</a> https://cdn.example/file?X-Amz-Signature=secret`,
		strings.Repeat("<div>", 600) + `<img src="https://example.org/?verifier=secret"><script>secret</script>`,
	} {
		encoded, _ := json.Marshal(markup)
		body = `{"page_id":10,"title":"提纲","url":"课程-大纲","body":` + string(encoded) + `}`
		result, rendered, err := c.ReadCanvasPage(t.Context(), q)
		raw, _ := json.Marshal(result)
		if err != nil || strings.Contains(string(raw)+rendered, "secret") || strings.Contains(rendered, "<img") {
			t.Fatal(result, rendered, err)
		}
	}
	body = `{"page_id":10,"title":"长文","url":"课程-大纲","body":"` + strings.Repeat("交", 12001) + `secret"}`
	if p, _, err := c.ReadCanvasPage(t.Context(), q); err != nil || len([]rune(p.Body)) != 12001 || !strings.HasSuffix(p.Body, "…") {
		t.Fatal(err)
	}
}

func TestCanvasContentRejectsWrongPaths(t *testing.T) {
	body := ""
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("invalid query made a request")
		}
		return servicetest.JSON(200, body), nil
	})
	if _, _, err := c.ReadCanvasPage(t.Context(), CanvasReadPageQuery{Course: 8, Slug: "review"}); !core.IsFailureCode(err, core.ErrUsage) || !strings.Contains(err.Error(), "章节进度") {
		t.Fatal(err)
	}
	for _, slug := range []string{"", ".", "..", "../../grades", `a\b`, "a?student_id=1", "%2e%2e", "bad#id", "foo/bar", "https://example.org/page", "x\ny"} {
		if _, _, err := c.ReadCanvasPage(t.Context(), CanvasReadPageQuery{Course: 8, Slug: slug, ConfirmView: true}); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(slug, err)
		}
	}
	if _, _, err := c.ListCanvasModules(t.Context(), CanvasCourseQuery{}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	if _, _, err := c.ListCanvasPages(t.Context(), CanvasCourseQuery{}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	if _, _, err := c.ListCanvasModuleItems(t.Context(), CanvasModuleItemsQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8}}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	q := CanvasCourseQuery{Course: 8}
	body = `[]`
	if p, text, err := c.ListCanvasModules(t.Context(), q); err != nil || len(p.Items) != 0 || !strings.Contains(text, "课程文件") {
		t.Fatal(p, text, err)
	}
	body = `[{"id":1,"module_id":99,"title":"章节","type":"Page"}]`
	if _, _, err := c.ListCanvasModuleItems(t.Context(), CanvasModuleItemsQuery{CanvasCourseQuery: q, Module: 42}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	body = `[{"page_id":1,"url":"../files","title":"异常路径"}]`
	if _, _, err := c.ListCanvasPages(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}
