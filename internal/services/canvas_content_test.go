package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestCanvasContentNavigation(t *testing.T) {
	c := canvasFixture(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("per_page") != "50" || req.URL.Query().Has("student_id") || req.URL.Query().Has("include[]") {
			t.Fatal(req.URL)
		}
		switch req.URL.Path {
		case "/api/v1/courses/8/modules":
			return jsonResp(200, `[{"id":42,"name":"复习资料","position":2,"state":"started","items_count":3,"items_url":"secret","items":[{"url":"secret"}]}]`), nil
		case "/api/v1/courses/8/modules/42/items":
			return jsonResp(200, `[{"id":1,"title":"导读","type":"SubHeader","position":1,"module_id":42},
			{"id":2,"title":"课程大纲","module_id":42,"type":"Page","page_url":"课程-大纲","indent":1,"position":2,"completion_requirement":{"completed":false}},
			{"id":3,"title":"课程文件","module_id":42,"type":"File","content_id":20,"position":3,"url":"secret","html_url":"secret","completion_requirement":{"completed":true}},
			{"id":4,"title":"外部工具","module_id":42,"type":"ExternalTool","external_url":"secret","position":4}]`), nil
		case "/api/v1/courses/8/pages":
			return jsonResp(200, `[{"page_id":10,"title":"课程大纲","url":"课程-大纲","body":"secret","html_url":"secret","updated_at":"2027-01-01T12:00:00Z"}]`), nil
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
		return jsonResp(200, body), nil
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
		return jsonResp(200, body), nil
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
