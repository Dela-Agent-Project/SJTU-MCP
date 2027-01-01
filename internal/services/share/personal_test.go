package share

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func shareFixture(t *testing.T, transport servicetest.Transport) *Client {
	t.Helper()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(t.Context(), core.ServiceShare, "share-token"); err != nil {
		t.Fatal(err)
	}
	client := core.NewManualHTTPClient()
	client.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "api-v2.share.dyweb.sjtu.cn" ||
			r.Header.Get("Auth") != "share-token" || r.Header.Get("Authorization") != "" ||
			r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "share-token") {
			t.Fatal("unexpected share request", r.URL, r.Header)
		}
		return transport(r)
	})
	return &Client{Session: account.Session{Store: store, HTTP: client}}
}

func TestGetSharePointsAndRedaction(t *testing.T) {
	body := `{"code":200,"success":true,"data":{"id":999,"name":"真实姓名","nickname":"secret-nick","account":"secret-acct","code":"524000000000","email":"secret@sjtu.edu.cn","avatar_path":"secret-avatar","points":{"points":42}}}`
	c := shareFixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.RequestURI() != "/api/v1/user/profile" {
			t.Fatal(r.URL.RequestURI())
		}
		return servicetest.JSON(200, body), nil
	})
	pts, text, err := c.GetSharePoints(t.Context(), struct{}{})
	if err != nil || pts.Points != 42 || !strings.Contains(text, "42 积分") {
		t.Fatal(pts, text, err)
	}
	raw, _ := json.Marshal(pts)
	for _, secret := range []string{"999", "真实姓名", "secret-nick", "secret-acct", "524000000000", "secret@sjtu.edu.cn", "secret-avatar", "share-token"} {
		if strings.Contains(string(raw)+text, secret) {
			t.Fatalf("unexpected profile disclosure %q", secret)
		}
	}
	// Scalar points field is also supported.
	body = `{"code":200,"success":true,"data":{"points":15}}`
	pts, text, err = c.GetSharePoints(t.Context(), struct{}{})
	if err != nil || pts.Points != 15 || !strings.Contains(text, "15 积分") {
		t.Fatal(pts, text, err)
	}
	// Negative or missing points rejected.
	for _, body = range []string{
		`{"code":200,"success":true,"data":{"points":null}}`,
		`{"code":200,"success":true,"data":{"points":{"points":null}}}`,
		`{"code":200,"success":true,"data":{}}`,
		`{"code":200,"success":true,"data":{"points":-1}}`,
		`{"code":200,"success":true,"data":{"points":{"points":-3}}}`,
	} {
		if p, s, err := c.GetSharePoints(t.Context(), struct{}{}); p != nil || s != "" || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, p, s, err)
		}
	}
}

func TestListShareMyRecords(t *testing.T) {
	c := shareFixture(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.RequestURI() {
		case "/api/v1/user/materials/purchase?page=1&page_size=6":
			return servicetest.JSON(200, `{"code":200,"success":true,"data":{"count":7,"records":[
				{"material_id":101,"created_at":"2026-10-01T08:00:00Z","material":{
					"id":101,"course_id":55,"class_id":77,"name":"期末复习笔记","points":2,"size":4096,
					"file_name":"private/secret-marker.pdf","path":"secret-marker","user_id":88888,"author_nickname":"secret-author","description":"secret-desc",
					"material_type":{"name":"课件"},
					"course":{"id":55,"code":"CS101","name":"数据结构"},
					"class":{"id":77,"teacher":{"name":"王老师"}}
				}},
				{"material_id":102,"material":{"id":102,"name":"hidden-marker","blocked":1}}
			]}}`), nil
		case "/api/v1/user/materials/upload?page=1&page_size=6":
			return servicetest.JSON(200, `{"code":200,"success":true,"data":{"count":2,"records":[
				{"id":201,"course_id":66,"name":"实验指导整理","points":3,"size":2048,"created_at":"2026-09-20T04:00:00Z","file_name":"a/b/c.PDF","path":"secret-marker","user_id":88888,"description":"secret-desc","material_type":{"name":"实验报告"}},
				{"id":202,"course_id":66,"name":"待审资料","blocked":1,"points":0}
			]}}`), nil
		case "/api/v1/user/log/points?page=1&page_size=5&type=materials":
			return servicetest.JSON(200, `{"code":200,"success":true,"data":{"count":6,"records":[
				{"id":301,"type":"materials","delta":-2,"message":"兑换资料","created_at":"2026-10-01T08:00:00Z","material_id":101,
				 "sender_address":"secret-addr","receiver_address":"secret-addr2","user_id":88888,
				 "material":{"id":101,"course_id":55,"class_id":77,"name":"期末复习笔记","path":"secret-marker"}},
				{"id":302,"type":"materials","delta":5,"message":"资料被兑换","date":"2026-10-02"}
			]}}`), nil
		default:
			t.Fatal("unexpected route", r.URL.RequestURI())
			return nil, nil
		}
	})

	// 1. Purchases (fixed page_size=6 on upstream server)
	purchases, pText, err := c.ListShareMyRecords(t.Context(), ShareMyRecordsQuery{Kind: "purchases", Page: new(1)})
	if err != nil || purchases.Total != 7 || purchases.NextPage == nil || *purchases.NextPage != 2 || len(purchases.Materials) != 1 || purchases.PointLogs != nil {
		t.Fatal(purchases, pText, err)
	}
	m := purchases.Materials[0]
	if m.ID != 101 || m.CourseCode != "CS101" || m.CourseName != "数据结构" || m.Teacher != "王老师" || m.Extension != ".pdf" ||
		m.URL != ShareOrigin+"/course/55/class/77/material/101" || !strings.Contains(pText, "本人已兑换资料") || strings.Contains(pText, "hidden-marker") {
		t.Fatal(m, pText)
	}

	// 2. Uploads
	uploads, uText, err := c.ListShareMyRecords(t.Context(), ShareMyRecordsQuery{Kind: "uploads"})
	if err != nil || uploads.Total != 2 || uploads.NextPage != nil || len(uploads.Materials) != 2 ||
		uploads.Materials[0].CreatedAt != "2026-09-20T04:00:00Z" || uploads.Materials[1].URL != "" || uploads.Materials[0].Extension != ".pdf" || uploads.Materials[0].Restricted || !uploads.Materials[1].Restricted || !strings.Contains(uText, "站点限制") {
		t.Fatal(uploads, uText, err)
	}

	// 3. Point logs
	logs, lText, err := c.ListShareMyRecords(t.Context(), ShareMyRecordsQuery{Kind: "point_logs", PointType: "materials", Limit: new(5)})
	if err != nil || logs.Total != 6 || logs.NextPage == nil || *logs.NextPage != 2 || len(logs.PointLogs) != 2 || logs.Materials != nil {
		t.Fatal(logs, lText, err)
	}
	if logs.PointLogs[0].Delta != -2 || logs.PointLogs[0].MaterialName != "期末复习笔记" ||
		logs.PointLogs[0].MaterialURL != ShareOrigin+"/course/55/class/77/material/101" ||
		logs.PointLogs[1].Delta != 5 || !strings.Contains(lText, "+5  资料") {
		t.Fatal(logs, lText)
	}

	raw, _ := json.Marshal([]any{purchases, uploads, logs})
	for _, secret := range []string{"secret-marker", "secret-author", "secret-desc", "secret-addr", "88888", "hidden-marker", "share-token"} {
		if strings.Contains(string(raw)+pText+uText+lText, secret) {
			t.Fatalf("unexpected disclosure of %q", secret)
		}
	}
}

func TestSharePersonalValidationAndErrors(t *testing.T) {
	calls := 0
	body := `{"code":200,"success":true,"data":{}}`
	c := shareFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		return servicetest.JSON(200, body), nil
	})
	for _, q := range []ShareMyRecordsQuery{
		{},
		{Kind: "other"},
		{Kind: "purchases", PointType: "materials"},
		{Kind: "uploads", PointType: "bonus"},
		{Kind: "point_logs", PointType: "unknown"},
		{Kind: "purchases", Page: new(0)},
		{Kind: "purchases", Page: new(10001)},
		{Kind: "purchases", Limit: new(10)},
		{Kind: "uploads", Limit: new(6)},
		{Kind: "point_logs", Limit: new(0)},
		{Kind: "point_logs", Limit: new(51)},
	} {
		if res, text, err := c.ListShareMyRecords(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || res != nil || text != "" || calls != 0 {
			t.Fatal(q, res, text, err, calls)
		}
	}
	for _, body = range []string{
		`{"code":200,"success":true,"data":{}}`,
		`{"code":200,"success":true,"data":{"count":-1,"records":[]}}`,
		`{"code":200,"success":true,"data":{"count":1,"records":[{"id":0,"delta":1}]}}`,
		`{"code":200,"success":true,"data":{"count":1,"records":[{"id":1}]}}`,
	} {
		if res, text, err := c.ListShareMyRecords(t.Context(), ShareMyRecordsQuery{Kind: "point_logs"}); res != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, res, text, err)
		}
	}
	body = `{"code":200,"success":true,"data":{"count":1,"records":[{"material_id":101,"material":{"id":102,"name":"错误的资料"}}]}}`
	if res, text, err := c.ListShareMyRecords(t.Context(), ShareMyRecordsQuery{Kind: "purchases"}); res != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(res, text, err)
	}
	body = `{"code":401,"success":false,"data":null}`
	if _, _, err := c.GetSharePoints(t.Context(), struct{}{}); !core.IsFailureCode(err, core.ErrExpired) {
		t.Fatal(err)
	}
}
