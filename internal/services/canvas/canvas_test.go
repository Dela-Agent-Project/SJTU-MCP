package canvas

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasPaginationIsolationAndProjection(t *testing.T) {
	ctx := context.Background()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(ctx, core.ServiceCanvas, "fixture-canvas"); err != nil {
		t.Fatal(err)
	}
	htmlBody := `<head><title>secret</title></head><p>正文 &amp; 内容</p><img src="https://example.org/img"><script>alert(1)</script>`
	client := &Client{Session: account.Session{
		Store: store,
		HTTP: &http.Client{
			Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer fixture-canvas" {
					return servicetest.JSON(401, `{}`), nil
				}
				switch r.URL.Path {
				case "/api/v1/users/self/profile":
					return servicetest.JSON(200, `{"id":2}`), nil
				case "/api/v1/courses":
					if r.URL.Query().Get("page") == "two" {
						return servicetest.JSON(200, `[{"id":3,"name":"操作系统"}]`), nil
					}
					resp := servicetest.JSON(200, `[{"id":8,"name":"软件工程","course_code":"SE001","term":{"name":"秋季"}}]`)
					resp.Header.Set("Link", `<https://oc.sjtu.edu.cn/api/v1/courses?page=two>; rel="next"`)
					return resp, nil
				case "/api/v1/courses/8/assignments":
					b, _ := json.Marshal([]map[string]any{
						{"id": 42, "name": "小组报告", "description": htmlBody, "submission": map[string]any{"workflow_state": "graded", "missing": true}},
						{"id": 43, "name": "展示", "submission_types": []string{"on_paper"}},
					})
					return servicetest.JSON(200, string(b)), nil
				case "/api/v1/courses/999/files":
					return servicetest.JSON(401, `{}`), nil
				default:
					return servicetest.JSON(404, `{}`), nil
				}
			}),
		},
	}}

	courses, _, err := client.ListCanvasCourses(ctx, CanvasListQuery{Query: "操作"})
	if err != nil || len(courses.Items) != 1 || courses.Items[0].ID != 3 {
		t.Fatalf("ListCanvasCourses: %+v err=%v", courses, err)
	}
	assigns, _, err := client.ListCanvasAssignments(ctx, CanvasListQuery{Course: 8})
	if err != nil || len(assigns.Items) != 2 {
		t.Fatalf("ListCanvasAssignments: %+v err=%v", assigns, err)
	}
	if assigns.Items[0].Status != "缺交" || assigns.Items[0].Description != "正文 & 内容" {
		t.Fatalf("unexpected assignment 0: %+v", assigns.Items[0])
	}
	if assigns.Items[1].Status != "线下或无需提交" {
		t.Fatalf("unexpected assignment 1: %+v", assigns.Items[1])
	}
	// Single-course 401 checks profile and yields denied instead of expired.
	if _, _, err := client.ListCanvasFiles(ctx, CanvasFolderQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 999}}); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatalf("expected denied for forbidden course, got %v", err)
	}
	// Foreign pagination Link must be rejected.
	client.HTTP = &http.Client{
		Transport: servicetest.Transport(func(_ *http.Request) (*http.Response, error) {
			resp := servicetest.JSON(200, `[]`)
			resp.Header.Set("Link", `<https://example.org/steal>; rel="next"`)
			return resp, nil
		}),
	}
	if _, _, err := client.ListCanvasCourses(ctx, CanvasListQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatalf("expected response error on foreign link, got %v", err)
	}
}
