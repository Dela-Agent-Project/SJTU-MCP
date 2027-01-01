package canvas

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

const (
	launchRoute = "/api/v1/courses/93095/external_tools/sessionless_launch"
	toolRoute   = "/courses/93095/external_tools/8329"
	loginRoute  = "/jy-lti-adapter/lti/canvas/oidc/login-initiation/canvas-record"
	vodRoute    = "/jy-application-resourcemanage/"
)

func videoClient(t *testing.T, transport servicetest.Transport) *Client {
	t.Helper()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(t.Context(), core.ServiceCanvas, "canvas-secret"); err != nil {
		t.Fatal(err)
	}
	httpClient := core.NewManualHTTPClient()
	httpClient.Transport = transport
	return &Client{Session: account.Session{HTTP: httpClient, Store: store}}
}

func videoRedirect(target string) *http.Response {
	res := servicetest.HTML(302, "")
	res.Header.Set("Location", target)
	return res
}

func videoFixture(t *testing.T, vod servicetest.Transport) *Client {
	t.Helper()
	return videoClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.User != nil || strings.Contains(r.URL.String(), "secret") {
			t.Fatal(r.URL)
		}
		if r.URL.Path != launchRoute && r.Header.Get("Authorization") != "" {
			t.Fatal("Canvas bearer escaped launch request")
		}
		if !strings.HasPrefix(r.URL.Path, vodRoute) && r.Header.Get("jwt-token") != "" {
			t.Fatal("JWT escaped recording API")
		}
		switch {
		case r.URL.Host == "oc.sjtu.edu.cn" && r.URL.Path == launchRoute:
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer canvas-secret" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "id=8329&launch_type=course_navigation" {
				t.Fatal("bad launch request")
			}
			return servicetest.JSON(200, `{"url":"https://oc.sjtu.edu.cn/courses/93095/external_tools/8329?sessionless=1"}`), nil
		case r.URL.Host == "oc.sjtu.edu.cn" && r.URL.Path == toolRoute:
			if r.Method != "GET" {
				t.Fatal(r.Method)
			}
			if r.URL.Query().Has("sessionless") {
				if r.Header.Get("Cookie") != "" {
					t.Fatal("reused cookies between calls")
				}
				resp := videoRedirect(toolRoute)
				resp.Header.Add("Set-Cookie", "oc=oc-secret; Path=/; Secure")
				return resp, nil
			}
			if r.Header.Get("Cookie") != "oc=oc-secret" {
				t.Fatal("missing launch cookie")
			}
			return servicetest.HTML(200, `<form method="POST" action="https://v.sjtu.edu.cn/jy-lti-adapter/lti/canvas/oidc/login-initiation/canvas-record"><input name="iss" value="https://oc.sjtu.edu.cn"><input name="login_hint" value="hint1"></form>`), nil
		case r.URL.Host == "v.sjtu.edu.cn" && r.URL.Path == loginRoute:
			if r.Method != "POST" || r.Header.Get("Cookie") != "" || r.ParseForm() != nil || r.Form.Get("login_hint") != "hint1" {
				t.Fatal("bad LTI form")
			}
			resp := videoRedirect(canvasOrigin + "/api/lti/authorize_redirect")
			resp.Header.Add("Set-Cookie", "v=v-secret; Path=/; Secure")
			return resp, nil
		case r.URL.Host == "oc.sjtu.edu.cn" && r.URL.Path == "/api/lti/authorize_redirect":
			if r.Method != "GET" || r.Header.Get("Cookie") != "oc=oc-secret" {
				t.Fatal("bad authorization redirect")
			}
			return videoRedirect("/api/lti/authorize"), nil
		case r.URL.Host == "oc.sjtu.edu.cn" && r.URL.Path == "/api/lti/authorize":
			if r.Method != "GET" || r.Header.Get("Cookie") != "oc=oc-secret" {
				t.Fatal("bad authorization request")
			}
			return servicetest.HTML(200, `<form method="POST" action="https://v.sjtu.edu.cn/jy-lti-adapter/lti/canvas/launch/canvas-record"><input name="id_token" value="lti-secret"></form>`), nil
		case r.URL.Host == "v.sjtu.edu.cn" && r.URL.Path == "/jy-lti-adapter/lti/canvas/launch/canvas-record":
			if r.Method != "POST" || r.Header.Get("Cookie") != "v=v-secret" || r.ParseForm() != nil || r.PostForm.Get("id_token") != "lti-secret" {
				t.Fatal("bad recording launch form")
			}
			return videoRedirect(videoOrigin + videoUI + "#/lms/launch?jwt_token=vod-secret"), nil
		case r.URL.Host == "v.sjtu.edu.cn" && strings.HasPrefix(r.URL.Path, vodRoute):
			if r.Header.Get("jwt-token") != "vod-secret" || r.Header.Get("Cookie") != "" || r.Method != "GET" {
				t.Fatal("bad recording request")
			}
			switch strings.TrimPrefix(r.URL.Path, vodRoute) {
			case "lms/launch-context":
				return servicetest.JSON(200, `{"status":200,"ok":true,"data":{"canvasRecord":{"teachingClassId":11423},"course":{"externalCourseName":"数理方法"}}}`), nil
			case "v1/subject_vod_list_new":
				if r.URL.Query().Get("teclIds") != "11423" {
					t.Fatal(r.URL)
				}
				switch r.URL.Query().Get("page.pageIndex") {
				case "1":
					return servicetest.JSON(200, `{"status":200,"ok":true,"dataOk":true,"data":{"rowCount":2,"pageCount":2,"records":[
                    {"id":312939,"subjName":"数理方法","courBeginTime":"2026-12-30 08:50:20","courEndTime":"2026-12-30 09:45:00","teacNames":["谢老师"],"clroName":"东下院415","week":16,"url":"https://v.sjtu.edu.cn/secret"}
                ]}}`), nil
				case "2":
					return servicetest.JSON(200, `{"data":{"rowCount":2,"pageCount":2,"rows":[
                    {"id":306683,"subjName":"数理方法","courBeginTime":"2026-12-24T23:50:20Z","teacNames":"李老师","week":15}
                ]}}`), nil
				default:
					t.Fatal("unexpected page")
				}
			}
			return vod(r)
		}
		t.Fatal(r.URL)
		return nil, nil
	})
}

func TestCanvasVideos(t *testing.T) {
	ctx := t.Context()
	c := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		switch strings.TrimPrefix(r.URL.Path, vodRoute) {
		case "v1/course/ai/translate/312939":
			if r.URL.RawQuery != "useOriginal=false" {
				t.Fatal(r.URL)
			}
			return servicetest.JSON(200, `{"status":200,"ok":true,"dataOk":true,"data":{"afterAssemblyList":[
                {"bg":10000,"ed":40000,"res":"今天复习二阶常系数偏微分方程。"},
                {"bg":65000,"ed":120000,"res":"达朗贝尔公式用于求解弦振动初值问题。"},
                {"bg":180000,"ed":240000,"res":"格林函数法处理一般区域的泊松方程。"}
            ]}}`), nil
		case "v1/course/ai/summary/search/312939":
			return servicetest.JSON(200, `{"status":200,"ok":true,"data":{"documentSkims":[
                {"bg":10000,"ed":120000,"overview":"偏微分方程分类与行波法","content":"回顾椭圆、抛物、双曲三类方程。https://v.sjtu.edu.cn/secret?token=secret","imageUrl":"secret-screenshot"}
            ]}}`), nil
		case "v1/course/ai/textSummary/312939":
			return servicetest.JSON(200, `{"status":200,"ok":true,"data":{"mindmap":{"nodes":[
                {"label":"偏微分方程","timeRanges":[{"start":10}],"children":[{"label":"达朗贝尔公式","timeRanges":[{"start":65}]}]}
            ]}}}`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	page, text, err := c.ListCanvasVideos(ctx, CanvasVideosQuery{Course: 93095, Date: "2026-12-30"})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != 312939 || page.Items[0].Teacher != "谢老师" || !strings.Contains(text, "312939") || !strings.Contains(text, "东下院415") {
		t.Fatal(page, text, err)
	}
	more, _, err := c.ListCanvasVideos(ctx, CanvasVideosQuery{Course: 93095, Date: "2026-12-25"})
	if err != nil || more.Total != 1 || more.Items[0].Teacher != "李老师" {
		t.Fatal(more, err)
	}
	first, _, err := c.ListCanvasVideos(ctx, CanvasVideosQuery{Course: 93095, Limit: 1})
	if err != nil || first.Total != 2 || len(first.Items) != 1 || first.NextPage == nil || *first.NextPage != 2 {
		t.Fatal(first, err)
	}
	video := CanvasVideoQuery{Course: 93095, Recording: 312939}
	subs, subText, err := c.GetCanvasVideoSubtitles(ctx, CanvasVideoSubtitlesQuery{CanvasVideoQuery: video, Query: "达朗贝尔", StartSec: new(30), EndSec: new(150)})
	if err != nil || subs.Total != 1 || subs.Items[0].TimeLabel != "01:05-02:00" || !strings.Contains(subText, "机器转写") || !strings.Contains(subText, "达朗贝尔公式") {
		t.Fatal(subs, subText, err)
	}
	sum, sumText, err := c.GetCanvasVideoSummary(ctx, video)
	if err != nil || len(sum.Segments) != 1 || len(sum.Outline) != 2 || !strings.Contains(sumText, "偏微分方程分类与行波法") || !strings.Contains(sumText, "达朗贝尔公式") {
		t.Fatal(sum, sumText, err)
	}
	raw, _ := json.Marshal([]any{page, subs, sum})
	if strings.Contains(text+subText+sumText+string(raw), "secret") {
		t.Fatal("private data returned")
	}
	if out, _, err := c.GetCanvasVideoSummary(ctx, CanvasVideoQuery{Course: 93095, Recording: 999}); out != nil || !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatal(out, err)
	}
}

func TestCanvasVideoLoginBoundaries(t *testing.T) {
	for _, bad := range []string{
		"https://evil.example/steal", "https://oc.sjtu.edu.cn/courses/91000/external_tools/8329",
		"https://v.sjtu.edu.cn/jy-application-resourcemanage/progress",
		"http://v.sjtu.edu.cn" + loginRoute, "https://evil@v.sjtu.edu.cn" + loginRoute,
		"https://v.sjtu.edu.cn/jy-lti-adapter/lti/../../progress",
		"https://v.sjtu.edu.cn/jy-lti-adapter/lti/canvas/unknown",
	} {
		for _, step := range []string{"launch", "form", "redirect"} {
			t.Run(step+" "+bad, func(t *testing.T) {
				c := videoClient(t, func(r *http.Request) (*http.Response, error) {
					switch r.URL.Path {
					case launchRoute:
						target := canvasOrigin + toolRoute
						if step == "launch" {
							target = bad
						}
						return servicetest.JSON(200, fmt.Sprintf(`{"url":%q}`, target)), nil
					case toolRoute:
						if step == "form" {
							return servicetest.HTML(200, fmt.Sprintf(`<form method="post" action="%s"><input name="jwt_token" value="secret"></form>`, bad)), nil
						}
						return videoRedirect(bad), nil
					default:
						t.Fatal("crossed login boundary")
						return nil, nil
					}
				})
				if p, text, err := c.ListCanvasVideos(t.Context(), CanvasVideosQuery{Course: 93095}); !core.IsFailureCode(err, core.ErrResponse) || p != nil || text != "" {
					t.Fatal(p, text, err)
				}
			})
		}
	}
}

func TestCanvasVideoFailures(t *testing.T) {
	calls := 0
	c := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		return servicetest.JSON(200, `{"ok":false,"message":"secret","data":null}`), nil
	})
	for _, q := range []CanvasVideosQuery{{}, {Course: 93095, Date: "2026-02-29"}, {Course: 93095, Limit: 51}} {
		if _, _, err := c.ListCanvasVideos(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	video := CanvasVideoQuery{Course: 93095, Recording: 312939}
	for _, q := range []CanvasVideoSubtitlesQuery{{CanvasVideoQuery: video, StartSec: new(100), EndSec: new(50)}, {CanvasVideoQuery: video, StartSec: new(-1)}, {CanvasVideoQuery: video, Limit: 101}} {
		if _, _, err := c.GetCanvasVideoSubtitles(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err, calls)
		}
	}
	if p, text, err := c.GetCanvasVideoSummary(t.Context(), video); p != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) || strings.Contains(err.Error(), "secret") {
		t.Fatal(p, text, err)
	}
}

func TestCanvasVideoUnavailableNotes(t *testing.T) {
	const noData = `{"status":200,"ok":true,"dataOk":false,"code":null,"data":null}`
	c := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		return servicetest.JSON(200, noData), nil
	})
	video := CanvasVideoQuery{Course: 93095, Recording: 312939}
	subs, text, err := c.GetCanvasVideoSubtitles(t.Context(), CanvasVideoSubtitlesQuery{CanvasVideoQuery: video})
	if err != nil || len(subs.Items) != 0 || !strings.Contains(text, "暂无") {
		t.Fatal(subs, text, err)
	}
	summary, text, err := c.GetCanvasVideoSummary(t.Context(), video)
	if err != nil || len(summary.Segments) != 0 || len(summary.Outline) != 0 || !strings.Contains(text, "暂无") {
		t.Fatal(summary, text, err)
	}
	for _, tc := range []struct{ endpoint, payload string }{
		{"lms/launch-context", noData}, {"v1/subject_vod_list_new", noData},
		{"v1/course/ai/textSummary/312939", strings.Replace(noData, `"code":null`, `"code":403`, 1)},
		{"v1/course/ai/translate/312939", strings.Replace(noData, `"ok":true`, `"ok":false`, 1)},
	} {
		client := videoClient(t, func(r *http.Request) (*http.Response, error) { return servicetest.JSON(200, tc.payload), nil })
		if err := client.videoGet(t.Context(), "vod-secret", tc.endpoint, nil, &struct{}{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(tc.endpoint, err)
		}
	}
}

func TestCanvasVideoFallbacks(t *testing.T) {
	c := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		switch strings.TrimPrefix(r.URL.Path, vodRoute) {
		case "v1/course/ai/translate/306683":
			return servicetest.JSON(200, `{"data":{"beforeAssemblyList":[
				{"bg":0,"ed":6000,"res":"开场"}, {"bg":6000,"ed":7000,"res":"回顾"}, {"bg":3600200,"ed":3610000,"res":"总结"}
			]}}`), nil
		case "v1/course/ai/summary/search/306683":
			return servicetest.JSON(200, `{"data":{"documentSkims":[{"bg":0,"ed":5000,"overview":"绪论"}]}}`), nil
		case "v1/course/ai/textSummary/306683":
			return servicetest.JSON(500, `{"message":"secret"}`), nil
		}
		t.Fatal(r.URL)
		return nil, nil
	})
	video := CanvasVideoQuery{Course: 93095, Recording: 306683}
	subs, text, err := c.GetCanvasVideoSubtitles(t.Context(), CanvasVideoSubtitlesQuery{CanvasVideoQuery: video, Page: 2, Limit: 2})
	if err != nil || subs.Total != 3 || len(subs.Items) != 1 || subs.NextPage != nil || !strings.Contains(text, "01:00:00-01:00:10") {
		t.Fatal(subs, text, err)
	}
	summary, text, err := c.GetCanvasVideoSummary(t.Context(), video)
	if err != nil || len(summary.Segments) != 1 || len(summary.Outline) != 0 || !strings.Contains(text, "大纲查询失败") || strings.Contains(text, "secret") {
		t.Fatal(summary, text, err)
	}
}
