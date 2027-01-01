package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func mockCanvasVideoTransport(t *testing.T, onVod func(r *http.Request) (*http.Response, error)) http.RoundTripper {
	t.Helper()
	return rtFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "oc.sjtu.edu.cn" && r.URL.Path == "/api/v1/courses/93095/external_tools/sessionless_launch":
			if r.Header.Get("Authorization") != "Bearer canvas-secret-token" {
				t.Fatalf("missing bearer token on sessionless_launch")
			}
			return jsonResp(200, `{"id":8329,"name":"课堂视频新版","url":"https://oc.sjtu.edu.cn/courses/93095/external_tools/8329?sessionless=1"}`), nil
		case r.URL.Host == "oc.sjtu.edu.cn" && r.URL.Path == "/courses/93095/external_tools/8329":
			if r.Header.Get("Authorization") != "" {
				t.Fatalf("Authorization must not leak to LTI HTML hop")
			}
			html := `<html><body><form method="POST" action="https://v.sjtu.edu.cn/jy-lti-adapter/lti/canvas/oidc/login-initiation/canvas-record"><input name="iss" value="https://oc.sjtu.edu.cn"><input name="login_hint" value="hint1"></form></body></html>`
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: jsonResp(200, html).Body}, nil
		case r.URL.Host == "v.sjtu.edu.cn" && r.URL.Path == "/jy-lti-adapter/lti/canvas/oidc/login-initiation/canvas-record":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST to oidc initiation")
			}
			resp := jsonResp(302, "")
			resp.Header.Set("Location", "https://v.sjtu.edu.cn/jy-application-resourcemanage-ui/#/lms/launch?jwt_token=vod-secret-jwt-123")
			return resp, nil
		case r.URL.Host == "v.sjtu.edu.cn" && strings.HasPrefix(r.URL.Path, "/jy-application-resourcemanage/"):
			if r.Header.Get("jwt-token") != "vod-secret-jwt-123" || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected vod auth headers: %+v", r.Header)
			}
			return onVod(r)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
			return nil, nil
		}
	})
}

func TestCanvasVideosListSubtitlesAndSummary(t *testing.T) {
	ctx := t.Context()
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()})
	if err := c.Store.SaveToken(ctx, core.ServiceCanvas, "canvas-secret-token"); err != nil {
		t.Fatal(err)
	}
	c.HTTP = &http.Client{Transport: mockCanvasVideoTransport(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/jy-application-resourcemanage/lms/launch-context":
			return jsonResp(200, `{"status":200,"ok":true,"dataOk":true,"data":{"canvasRecord":{"teachingClassId":11423},"course":{"externalCourseName":"数理方法"}}}`), nil
		case "/jy-application-resourcemanage/v1/subject_vod_list_new":
			return jsonResp(200, `{"status":200,"ok":true,"dataOk":true,"data":{"rowCount":2,"pageCount":1,"records":[
				{"id":312939,"subjName":"数理方法","courBeginTime":"2026-12-30 08:50:20","courEndTime":"2026-12-30 09:45:00","teacNames":["谢老师"],"clroName":"东下院415","week":16},
				{"id":306683,"subjName":"数理方法","courBeginTime":"2026-12-25 10:50:20","courEndTime":"2026-12-25 11:50:00","teacNames":"谢老师","clroName":"东下院415","week":15}
			]}}`), nil
		case "/jy-application-resourcemanage/v1/course/ai/translate/312939":
			return jsonResp(200, `{"status":200,"ok":true,"dataOk":true,"data":{"afterAssemblyList":[
				{"bg":10000,"ed":40000,"res":"今天复习二阶常系数偏微分方程。"},
				{"bg":65000,"ed":120000,"res":"达朗贝尔公式用于求解弦振动初值问题。"},
				{"bg":180000,"ed":240000,"res":"格林函数法处理一般区域的泊松方程。"}
			]}}`), nil
		case "/jy-application-resourcemanage/v1/course/ai/summary/search/312939":
			return jsonResp(200, `{"status":200,"ok":true,"data":{"documentSkims":[
				{"bg":10000,"ed":120000,"overview":"偏微分方程分类与行波法","content":"回顾椭圆、抛物、双曲三类方程及达朗贝尔公式。"}
			]}}`), nil
		case "/jy-application-resourcemanage/v1/course/ai/textSummary/312939":
			return jsonResp(200, `{"status":200,"ok":true,"data":{"mindmap":{"nodes":[
				{"label":"偏微分方程","timeRanges":[{"start":10,"end":120}],"children":[
					{"label":"达朗贝尔公式","timeRanges":[{"start":65,"end":120}]}
				]}
			]}}}`), nil
		default:
			t.Fatalf("unexpected vod path: %s", r.URL.Path)
			return nil, nil
		}
	})}

	// 1. List videos with date filter
	list, listText, err := c.ListCanvasVideos(ctx, CanvasVideosQuery{Course: 93095, Date: "2026-12-30"})
	if err != nil || list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != 312939 || list.Items[0].Teacher != "谢老师" {
		t.Fatalf("list videos: %+v err=%v", list, err)
	}
	if !strings.Contains(listText, "312939") || !strings.Contains(listText, "东下院415") {
		t.Fatalf("unexpected list text: %s", listText)
	}

	// 2. Subtitles with keyword & time range
	subs, subText, err := c.GetCanvasVideoSubtitles(ctx, CanvasVideoSubtitlesQuery{Course: 93095, Recording: 312939, Query: "达朗贝尔", StartSec: new(30), EndSec: new(150)})
	if err != nil || subs.Total != 1 || len(subs.Items) != 1 || subs.Items[0].StartSec != 65 || subs.Items[0].TimeLabel != "01:05-02:00" {
		t.Fatalf("subtitles: %+v err=%v", subs, err)
	}
	if !strings.Contains(subText, "机器转写") || !strings.Contains(subText, "达朗贝尔公式") {
		t.Fatalf("unexpected subtitle text: %s", subText)
	}

	// 3. Summary (skims + mindmap)
	sum, sumText, err := c.GetCanvasVideoSummary(ctx, CanvasVideoSummaryQuery{Course: 93095, Recording: 312939})
	if err != nil || len(sum.Segments) != 1 || len(sum.Outline) != 2 {
		t.Fatalf("summary: %+v err=%v", sum, err)
	}
	if !strings.Contains(sumText, "偏微分方程分类与行波法") || !strings.Contains(sumText, "达朗贝尔公式") {
		t.Fatalf("unexpected summary text: %s", sumText)
	}

	// 4. Verify zero secret leakage
	raw, _ := json.Marshal([]any{list, subs, sum})
	combined := string(raw) + listText + subText + sumText
	for _, secret := range []string{"canvas-secret-token", "vod-secret-jwt-123"} {
		if strings.Contains(combined, secret) {
			t.Fatalf("secret leaked: %s", secret)
		}
	}
}

func TestCanvasVideoRejectsUntrustedLTIHostAndBadArgs(t *testing.T) {
	ctx := t.Context()
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()})
	if err := c.Store.SaveToken(ctx, core.ServiceCanvas, "canvas-secret-token"); err != nil {
		t.Fatal(err)
	}
	c.HTTP = &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResp(200, `{"id":8329,"url":"https://evil.example/steal"}`), nil
	})}
	if _, _, err := c.ListCanvasVideos(ctx, CanvasVideosQuery{Course: 93095}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatalf("expected ErrResponse for untrusted host, got %v", err)
	}
	if _, _, err := c.ListCanvasVideos(ctx, CanvasVideosQuery{Course: 0}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected ErrUsage for course=0, got %v", err)
	}
	if _, _, err := c.ListCanvasVideos(ctx, CanvasVideosQuery{Course: 93095, Date: "bad-date"}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected ErrUsage for invalid date, got %v", err)
	}
	if _, _, err := c.GetCanvasVideoSubtitles(ctx, CanvasVideoSubtitlesQuery{Course: 93095, Recording: 1, StartSec: new(100), EndSec: new(50)}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected ErrUsage for startSec > endSec, got %v", err)
	}
}
