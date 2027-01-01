package guides

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const wikiIndexSample = `<aside class="VPSidebar"><a href="/index">首页</a>
<a href="/undergraduate-study/index"><h2>本科生学习</h2></a>
<a href="/undergraduate-study/study-plan/index"><p>培养计划</p></a>
<a href="/undergraduate-study/study-plan/pe">体育</a>
<a href="/undergraduate-study/choice">选课</a><a href="/undergraduate-study/choice">重复</a>
<a href="/graduate-study/index">研究生学习</a><a href="/graduate-study/choice">选课</a>
<a href="/graduate-study/../bad">非法</a><a href="//untrusted.invalid/">外部</a></aside>`
const manualIndexSample = `# Title
- [访谈集](https://survivesjtu.gitbook.io/survivesjtumanual/story/llms.txt)
  - [保研者说](https://survivesjtu.gitbook.io/survivesjtumanual/story/group.md): secret-marker
    - [我的经历](https://survivesjtu.gitbook.io/survivesjtumanual/story/group/interview.md)
  - [转专业TODO](https://survivesjtu.gitbook.io/survivesjtumanual/story/major.md)
    - [工科](https://survivesjtu.gitbook.io/survivesjtumanual/story/major/college.md)
  - [外部](https://untrusted.invalid/path.md)
  - [非法](https://survivesjtu.gitbook.io/survivesjtumanual/story/../escape.md)`

func TestCourseNoteCatalog(t *testing.T) {
	pinned := regexp.MustCompile(`^/[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+/(tree|blob)/[0-9a-f]{40}/[^/]+`)
	seen := map[string]bool{}
	counts := map[string]int{}
	for page := 1; page <= 5; page++ {
		result, _, err := SearchCourseNotes(CourseNotesQuery{Page: &page})
		if err != nil || result.Total != 65 || len(result.Items) != min(15, 65-(page-1)*15) || page < 5 && (result.NextPage == nil || *result.NextPage != page+1) || page == 5 && result.NextPage != nil {
			t.Fatalf("page %d: %+v %v", page, result, err)
		}
		for _, it := range result.Items {
			u, err := url.Parse(it.URL)
			if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !pinned.MatchString(u.Path) || !strings.HasPrefix(u.Path, "/"+it.Source+"/") || strings.Contains(u.Path, "/../") || seen[it.URL] || it.Title == "" || it.Section == "" {
				t.Fatal(it)
			}
			seen[it.URL] = true
			counts[it.Section]++
		}
	}
	if len(counts) != 6 || len(seen) != 65 {
		t.Fatal(counts)
	}
	for term, want := range map[string]string{"数分Ⅱ": "MA1204", "高数Ⅰ": "MATH1201", "高数 II": "MATH1202", "大学物理Ⅲ": "PHY1253", "高数": "MATH1202", "计网": "CS339", "ＣＳ０５０１ 数据结构": "CS0501", "线代": "线性代数", "C++": "程序设计", "计组": "CS2307"} {
		out, text, err := SearchCourseNotes(CourseNotesQuery{Query: term})
		if err != nil || len(out.Items) == 0 || !strings.Contains(text, want) {
			t.Fatalf("%s: %s %v", term, text, err)
		}
	}
	first, _, err := SearchCourseNotes(CourseNotesQuery{Query: "数分Ⅰ"})
	if err != nil || first.Total != 1 || !strings.Contains(first.Items[0].Title, "（I）") {
		t.Fatal(first, err)
	}
	out, _, err := SearchCourseNotes(CourseNotesQuery{Category: "math", Query: "操作系统"})
	if err != nil || out.Total != 0 || out.Items == nil {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestStudentGuideIndexes(t *testing.T) {
	wiki, manual := wikiIndexSample, manualIndexSample
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case "https://sjtu.wiki/navigation":
			return servicetest.HTML(200, wiki), nil
		case "https://survivesjtu.gitbook.io/survivesjtumanual/llms.txt":
			return servicetest.HTML(200, manual), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})}}
	for _, q := range []StudentGuidesQuery{{Page: new(0)}, {Page: new(10001)}, {Query: "  "}, {Source: "https://untrusted.invalid"}} {
		if _, _, err := c.SearchStudentGuides(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, calls, err)
		}
	}
	p, text, err := c.SearchStudentGuides(t.Context(), StudentGuidesQuery{})
	if err != nil || calls != 2 || p.Total != 9 || len(p.Items) != 9 || p.Items[2].Section != "本科生学习 培养计划" || strings.Contains(text, "secret-marker") || strings.Contains(text, "非法") || strings.Contains(text, "外部") {
		t.Fatal(p, text, err)
	}
	p, text, err = c.SearchStudentGuides(t.Context(), StudentGuidesQuery{Source: "wiki", Query: "选课 本科生"})
	if err != nil || calls != 3 || p.Total != 1 || p.Items[0].Title != "选课" || p.Items[0].Section != "本科生学习" {
		t.Fatal(p, text, err)
	}
	p, text, err = c.SearchStudentGuides(t.Context(), StudentGuidesQuery{Source: "manual", Query: "保研"})
	if err != nil || calls != 4 || p.Total != 2 || p.Items[1].Section != "访谈集 保研者说" || p.Items[1].URL != studentManual+"/story/group/interview" {
		t.Fatal(p, text, err)
	}
	manual = ""
	p, _, err = c.SearchStudentGuides(t.Context(), StudentGuidesQuery{})
	if err != nil || p.Total != 6 || !strings.Contains(p.Note, "无法读取交大生存手册") || !strings.Contains(p.Note, "source=wiki") {
		t.Fatal(p, err)
	}
	if _, _, err := c.SearchStudentGuides(t.Context(), StudentGuidesQuery{Source: "manual"}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	wiki, manual = "invalid", manualIndexSample
	p, _, err = c.SearchStudentGuides(t.Context(), StudentGuidesQuery{})
	if err != nil || p.Total != 3 || !strings.Contains(p.Note, "无法读取 SJTU Wiki") || !strings.Contains(p.Note, "source=manual") || p.Items[2].Title != "工科" {
		t.Fatal(p, err)
	}
	manual = ""
	if _, _, err := c.SearchStudentGuides(t.Context(), StudentGuidesQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	for i := 0; i < 16; i++ {
		manual += fmt.Sprintf("- [page%d](%s/section/page%d.md)\n", i, studentManual, i)
	}
	p, _, err = c.SearchStudentGuides(t.Context(), StudentGuidesQuery{Source: "manual"})
	if err != nil || len(p.Items) != 15 || p.NextPage == nil || *p.NextPage != 2 {
		t.Fatal(p, err)
	}
	p, _, err = c.SearchStudentGuides(t.Context(), StudentGuidesQuery{Source: "manual", Page: p.NextPage})
	if err != nil || len(p.Items) != 1 || p.Items[0].Title != "page15" || p.NextPage != nil {
		t.Fatal(p, err)
	}
}
