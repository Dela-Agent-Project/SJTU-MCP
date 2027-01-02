package library

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestLibraryBorrowing(t *testing.T) {
	body := `<div><p>第一条 资格</p><p>第二条 权限</p><table>
    <tr><td>类别</td><td>外借 册数</td><td>外借周期</td><td>续借次数</td><td>续借周期</td><td>预约册数</td><td>权限</td><td></td></tr>
    <tr><td>学生</td><td>不限</td><td>20 天</td><td>3</td><td>10 天</td><td>4</td><td>借阅</td></tr>
    <tr><td>访客</td><td colspan="5">需开通</td><td>仅供阅览</td></tr><tr><td></td></tr>
    </table><p>第三条 借阅规定</p><p>1. 借书：</p><p>请检查图书。</p>
    <p>3.&nbsp;续借：</p><p>到期前办理。</p><p>短期外借有例外。<script>secret-marker</script></p></div>`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != librarySite+"content.shtml?id=1830" || r.Header.Get("Cookie") != "" {
			t.Fatal(r.URL)
		}
		return servicetest.HTML(200, body), nil
	})}}
	out, text, err := c.LibraryBorrowing(t.Context(), BorrowingQuery{})
	if err != nil || len(out.Items) != 4 || !strings.Contains(text, "外借周期 20 天") || !strings.Contains(text, "访客  需开通，权限 仅供阅览") || strings.Contains(text, "secret-marker") {
		t.Fatal(out, text, err)
	}
	out, _, err = c.LibraryBorrowing(t.Context(), BorrowingQuery{Query: "外借册数"})
	if err != nil || len(out.Items) != 1 || out.Items[0].Title != "借阅、预约权限" {
		t.Fatal(out, err)
	}
	out, text, err = c.LibraryBorrowing(t.Context(), BorrowingQuery{Query: "短期"})
	if err != nil || len(out.Items) != 1 || out.Items[0].Title != "续借" || !strings.Contains(text, "到期前") {
		t.Fatal(out, text, err)
	}
	for _, bad := range []string{strings.Replace(body, "外借周期", "其他周期", 1), strings.Replace(body, `colspan="5"`, "", 1), "<html>登录</html>"} {
		body = bad
		if _, _, err := c.LibraryBorrowing(t.Context(), BorrowingQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(err)
		}
	}
}
