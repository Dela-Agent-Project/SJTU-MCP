package canvas

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasLinkedFilesStayInCourse(t *testing.T) {
	const description = `<a href="/courses/8/files/15/download?verifier=secret-marker"><b>题目.pdf</b></a>
    <div style="color:red; DISPLAY: none !important;"><a href="/courses/8/files/16">旧标题</a></div>
    <a style="visibility: hidden" href="/courses/8/files/26">旧文件</a>
    <a href="https://oc.sjtu.edu.cn/courses/8/files/15">重复</a>
    <a href="https://oc.sjtu.edu.cn/courses/8/files/16/preview">/a?x=secret-marker</a>
    <a href="https://oc.sjtu.edu.cn/courses/8/files/17"><img src="secret-marker"></a>
    <a href="/courses/88/files/18">其他课程</a>
    <a href="https://oc.sjtu.edu.cn@evil.example/courses/8/files/19">外站</a>
    <a href="//evil.example/courses/8/files/20">协议相对</a>
    <a href="/courses/8/files/%32%31">编码</a>
    <a href="/courses/8/files/22/edit">编辑</a>
    <div hidden><a href="/courses/8/files/23">隐藏</a></div>
    <template><a href="/courses/8/files/24">模板</a></template>
    <a href="https://example.org" data-api-endpoint="/courses/8/files/25">不可信</a>
    <a href="/courses/8/files/99999999999999999999999">溢出</a>`
	b, _ := json.Marshal(description)
	calls := 0
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/api/v1/courses/8/assignments" {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(200, `[{"id":6,"course_id":8,"published":true,"locked_for_user":false,"name":"题目","description":`+string(b)+`}]`), nil
	})
	got, text, err := c.GetCanvasAssignmentRequirements(t.Context(), CanvasRequirementsQuery{Course: 8, Assignment: 6})
	if err != nil || calls != 1 || len(got.LinkedFiles) != 3 || got.MoreLinkedFiles {
		t.Fatal(got, calls, err)
	}
	files := got.LinkedFiles
	if files[0].ID != 15 || files[0].Label != "题目.pdf" || files[1].ID != 16 || files[1].Label == "旧标题" || files[2].ID != 17 || files[2].Label != "" {
		t.Fatal(files)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(text+string(raw), "secret-marker") || !strings.Contains(text, "#15 题目.pdf") {
		t.Fatal(string(raw), text)
	}
}

func TestCanvasLinkedFileLimit(t *testing.T) {
	var b strings.Builder
	for id := 1; id <= 30; id++ {
		fmt.Fprintf(&b, `<a href="/courses/8/files/%d">资料</a>`, id)
	}
	b.WriteString(`<a href="/courses/8/files/30">再次</a>`)
	if rows, more := canvasAssignmentFiles(b.String(), 8); len(rows) != 30 || more {
		t.Fatal(rows, more)
	}
	b.WriteString(`<a href="/courses/8/files/31">还有</a>`)
	if rows, more := canvasAssignmentFiles(b.String(), 8); len(rows) != 30 || !more {
		t.Fatal(rows, more)
	}
}
