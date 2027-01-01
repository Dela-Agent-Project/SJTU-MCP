package hpc

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const hpcSample = `Search.setIndex({"docurls":["app/ai/pyg.html","app/ai/pytorch.html","job/slurm.html","job/dgx.html","faq/index.html","app/engineeringscience/gpumd.html"],"titles":["PyTorch Geometric","PyTorch","Slurm 作业调度系统","GPU 节点使用文档","常见问题","GPUMD"],"alltitles":{"Slurm环境变量":[[2,"id3"]],"常见问题":[[4,null]],"最长运行时间":[[4,"id9"]],"软件安装":[[0,"id3"],[1,"id8"]]},"terms":{"secret-marker":[0]}});`

func TestHPCSearchIndex(t *testing.T) {
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != hpcDocs+"searchindex.js" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal(r.URL)
		}
		return servicetest.HTML(200, hpcSample), nil
	})}}
	for _, tc := range []struct {
		topic, query, path string
		total              int
	}{
		{"", "ＰｙＴｏｒｃｈ", "app/ai/pytorch.html", 2},
		{"", "gpu", "job/dgx.html", 2},
		{"job", "Ｓｌｕｒｍ 环境变量", "job/slurm.html#id3", 1},
		{"", "slurm", "job/slurm.html", 1},
		{"faq", "最长运行时间", "faq/index.html#id9", 1},
		{"app", "软件安装", "app/ai/pyg.html#id3", 2},
		{"job", "", "job/slurm.html", 2},
		{"", "secret-marker", "", 0},
		{"job", "最长运行时间", "", 0},
	} {
		before := calls
		out, text, err := c.SearchHPCDocs(t.Context(), HPCQuery{Topic: tc.topic, Query: tc.query})
		if err != nil || calls != before+1 || out.Total != tc.total || len(out.Items) != tc.total || out.NextPage != nil || strings.Contains(text, "secret-marker") || strings.Contains(text, "常见问题 · 常见问题") {
			t.Fatal(tc, out, text, err)
		}
		if tc.total > 0 && out.Items[0].URL != hpcDocs+tc.path {
			t.Fatal(tc, out.Items)
		}
	}
}

func TestHPCStableHeadingPages(t *testing.T) {
	var headings []string
	for i := 16; i > 0; i-- {
		headings = append(headings, fmt.Sprintf(`"作业测试%02d":[[0,"id%d"]]`, i, i))
	}
	data := `Search.setIndex({"docurls":["faq/index.html"],"titles":["常见问题"],"alltitles":{` + strings.Join(headings, ",") + `}})`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(*http.Request) (*http.Response, error) { return servicetest.HTML(200, data), nil })}}
	r, _, err := c.SearchHPCDocs(t.Context(), HPCQuery{Query: "作业"})
	if err != nil || r.Total != 16 || len(r.Items) != 15 || r.NextPage == nil || *r.NextPage != 2 || r.Items[14].Title != "作业测试15" {
		t.Fatal(r, err)
	}
	r, _, err = c.SearchHPCDocs(t.Context(), HPCQuery{Query: "作业", Page: new(2)})
	if err != nil || r.Total != 16 || len(r.Items) != 1 || r.NextPage != nil || r.Items[0].Title != "作业测试16" {
		t.Fatal(r, err)
	}
}

func TestHPCRejectsBrokenIndexAndInvalidQueries(t *testing.T) {
	calls := 0
	var data string
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(*http.Request) (*http.Response, error) { calls++; return servicetest.HTML(200, data), nil })}}
	for _, q := range []HPCQuery{{Topic: "../"}, {Page: new(0)}, {Query: "  "}} {
		if _, _, err := c.SearchHPCDocs(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err)
		}
	}
	for _, data = range []string{
		`Search.setIndex({})`, hpcSample + "doSomething()", `<html>error</html>`,
		strings.Replace(hpcSample, "faq/index.html", "../x.html", 1),
		strings.Replace(hpcSample, "faq/index.html", "https://other.invalid/a.html", 1),
		strings.Replace(hpcSample, "faq/index.html", "faq/x.html?secret=1", 1),
		strings.Replace(hpcSample, `"id9"`, `"../oops"`, 1),
		strings.Replace(hpcSample, `4,"id9"`, `-1,"id9"`, 1),
		strings.Replace(hpcSample, `4,"id9"`, `null,"id9"`, 1),
		strings.Replace(hpcSample, `4,"id9"`, `6,"id9"`, 1),
		strings.Replace(hpcSample, `,"GPUMD"`, "", 1),
	} {
		if p, text, err := c.SearchHPCDocs(t.Context(), HPCQuery{Query: "最长运行时间"}); !core.IsFailureCode(err, core.ErrResponse) || p != nil || text != "" {
			t.Fatal(p, text, err)
		}
	}
}
