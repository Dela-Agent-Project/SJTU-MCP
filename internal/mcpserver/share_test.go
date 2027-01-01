package mcpserver

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

// testClient does not advertise elicitation. Only the remote site and OS
// keyring are simulated, so an extra form would break either write here.
func TestShareWithoutClientPrompts(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: &teachingKeyring{}}
	if err := store.SaveToken(ctx, core.ServiceShare, "fixture"); err != nil {
		t.Fatal(err)
	}
	const pdf = "%PDF-1.7\nfixture\n%%EOF"
	const storage = "https://s3.jcloud.sjtu.edu.cn/example?temporary-link"
	purchases := 0
	svc := services.NewClient(store)
	svc.HTTP = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		var data string
		switch req.URL.Path {
		case "/api/v1/material/get/15":
			data = fmt.Sprintf(`{"id":15,"name":"期末卷","like_count":5,"hate_count":2,"comment_count":1,"file_name":"sample.pdf","size":%d,"points":2,"is_mine":false,"has_purchased":%t}`, len(pdf), purchases > 0)
		case "/api/v1/material/get/15/comments":
			data = `{"count":1,"records":[{"id":40,"material_id":15,"content":"附参考解答"}]}`
		case "/api/v1/material/purchase/15":
			purchases++
			data = "null"
		case "/api/v1/material/download/15":
			data = fmt.Sprintf("%q", storage)
		case "/example":
			if req.Header.Get("Auth") != "" || req.URL.String() != storage {
				t.Error("unexpected storage request")
			}
			return &http.Response{StatusCode: 200, ContentLength: int64(len(pdf)), Body: io.NopCloser(strings.NewReader(pdf))}, nil
		default:
			t.Errorf("unexpected request to %s", req.URL.Path)
			return nil, fmt.Errorf("unexpected route")
		}
		body := `{"code":200,"success":true,"data":` + data + `}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	client := testClient(t, svc)
	call := func(name string, args map[string]any, want string) {
		t.Helper()
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, want) {
			t.Fatalf("%s: %+v err=%v", name, res, err)
		}
	}
	call("get_sjtu_share_material_feedback", map[string]any{"id": 15}, "附参考解答")
	if purchases != 0 {
		t.Fatal("reading comments must not buy the material")
	}
	call("purchase_sjtu_share_material", map[string]any{"id": 15}, "2 积分")
	path := filepath.Join(t.TempDir(), "复习 资料", "期末卷.pdf")
	call("download_sjtu_share_material", map[string]any{"id": 15, "output": path}, path)
	if data, err := os.ReadFile(path); err != nil || string(data) != pdf || purchases != 1 {
		t.Fatal("requested path or purchase count incorrect", err, purchases)
	}
}

func TestShareToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"get_sjtu_share_points", map[string]any{}, "login share"},
		{"list_sjtu_share_my_records", map[string]any{"kind": "point_logs", "pointType": "transfer"}, "login share"},
		{"list_sjtu_share_my_records", map[string]any{"kind": "uploads", "limit": 6}, "参数无效"},
		{"list_sjtu_share_my_records", map[string]any{"kind": "purchases", "page": 0}, "参数无效"},
		{"search_sjtu_share_courses", map[string]any{"query": "高等数学"}, "login share"},
		{"list_sjtu_share_materials", map[string]any{"course": 101}, "login share"},
		{"list_sjtu_share_materials", map[string]any{"course": 1, "class": 2, "unarchived": true}, "参数无效"},
		{"get_sjtu_share_material_feedback", map[string]any{"id": 7}, "login share"},
		{"get_sjtu_share_material_feedback", map[string]any{"id": 7, "commentId": 2, "page": 1}, "login share"},
		{"get_sjtu_share_material_feedback", map[string]any{"id": 7, "page": 0}, "参数无效"},
		{"purchase_sjtu_share_material", map[string]any{"id": 1}, "login share"},
		{"purchase_sjtu_share_material", map[string]any{"id": 1, "expectedPoints": 0}, "login share"},
		{"purchase_sjtu_share_material", map[string]any{"id": 1, "expectedPoints": -1}, "参数无效"},
		{"download_sjtu_share_material", map[string]any{"id": 1}, "login share"},
		{"download_sjtu_share_material", map[string]any{"id": 1, "output": "课程/课件.pdf"}, "login share"},
		{"download_sjtu_share_material", map[string]any{"id": 0}, "参数无效"},
	})
}
