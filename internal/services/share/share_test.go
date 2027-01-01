package share

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestShareMaterialsUseCoursePageGroups(t *testing.T) {
	ctx := t.Context()
	c := &Client{Session: account.Session{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}, HTTP: core.NewManualHTTPClient(), Now: time.Now}}
	if err := c.Store.SaveToken(ctx, core.ServiceShare, "fixture"); err != nil {
		t.Fatal(err)
	}
	// A course page can group older records under a different teaching class.
	// The current page and its class determine navigation, including on search.
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/user/materials/purchase" {
			return servicetest.JSON(200, `{"code":200,"success":true,"data":{"records":[{"material_id":2},{"material":{"id":99}}]}}`), nil
		}
		if r.URL.RawQuery != "course_id=55" {
			t.Fatal("unexpected course")
		}
		return servicetest.JSON(200, `{"code":200,"success":true,"data":{
			"classes":[{"id":77,"teacher":{"name":"李老师"},"materials":[
				{"id":1,"course_id":55,"class_id":12,"name":"课堂讲义","blocked":0},
				{"id":2,"course_id":44,"class_id":13,"name":"历年试卷","has_purchased":false},
				{"id":3,"course_id":44,"class_id":77,"name":"习题解答","has_purchased":false},
				{"id":4,"name":"hidden-marker","blocked":1},
				{"id":7,"name":"hidden-marker","block":true},
				{"id":8,"name":"hidden-marker","blocked":null,"is_blocked":true}
			]}],
			"unarchived":[{"id":5,"name":"hidden-marker","blocked":1},{"id":6,"name":"复习笔记"}]
		}}`), nil
	})}
	all, text, err := c.ListShareMaterials(ctx, ShareMaterialsQuery{Course: 55})
	if err != nil || all.Total != 4 || len(all.Items) != 4 || strings.Contains(text, "hidden-marker") {
		t.Fatalf("course listing: %v, %v", all, err)
	}
	if all.Items[1].Purchased == nil || !*all.Items[1].Purchased || all.Items[2].Purchased != nil || strings.Count(text, "已兑换") != 1 {
		t.Fatal("show only confirmed purchases from the current page")
	}
	for i, item := range all.Items[:3] {
		if item.ID != i+1 || item.Class != 77 || item.Teacher != "李老师" || item.URL != fmt.Sprintf("%s/course/55/class/77/material/%d", ShareOrigin, i+1) {
			t.Fatalf("wrong class or URL: %+v", item)
		}
	}
	if all.Items[3].ID != 6 || all.Items[3].Class != 0 {
		t.Fatalf("unexpected unarchived item: %+v", all.Items[3])
	}
	filtered, _, err := c.ListShareMaterials(ctx, ShareMaterialsQuery{Course: 55, Class: new(77), Query: "试卷"})
	if err != nil || filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].ID != 2 {
		t.Fatalf("filter by displayed class: %v, %v", filtered, err)
	}
}

func TestShareRejectsInvalidData(t *testing.T) {
	ctx := t.Context()
	c := &Client{Session: account.Session{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}}}
	if err := c.Store.SaveToken(ctx, core.ServiceShare, "fixture"); err != nil {
		t.Fatal(err)
	}
	var body string
	calls := 0
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if body == "redirect" {
			resp := servicetest.JSON(302, "")
			resp.Header.Set("Location", "https://example.org/?secret-marker")
			return resp, nil
		}
		return servicetest.JSON(200, body), nil
	})}
	for _, q := range []ShareMaterialsQuery{{}, {Course: 1, Class: new(0)}, {Course: 1, Class: new(1), Unarchived: true}, {Course: 1, Page: new(0)}} {
		if _, _, err := c.ListShareMaterials(ctx, q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err)
		}
	}
	for _, body = range []string{"redirect", `{"code":200,"success":false,"data":[],"message":"secret-marker"}`, `{"code":200,"success":true,"data":[]}`, `{"code":200,"success":true,"data":{}}`, `{"code":200,"success":true,"data":{"unarchived":[{"id":1,"course_id":99,"name":"wrong"}]}}`, `{"code":200,"success":true,"data":{"classes":[{"id":1,"materials":[{"id":1,"name":"wrong","points":-1}]}]}}`} {
		before := calls
		got, text, err := c.ListShareMaterials(ctx, ShareMaterialsQuery{Course: 1})
		if err == nil || got != nil || text != "" || strings.Contains(err.Error(), "secret-marker") || calls != before+1 {
			t.Fatal(got, text, err)
		}
	}
	body = `{"code":401,"success":false,"data":null}`
	if _, _, err := c.SearchShareCourses(ctx, ShareCourseQuery{Query: "课"}); !core.IsFailureCode(err, core.ErrExpired) {
		t.Fatal(err)
	}
}

func TestShareMaterialFeedback(t *testing.T) {
	ctx := t.Context()
	c := &Client{Session: account.Session{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}, HTTP: core.NewManualHTTPClient(), Now: time.Now}}
	if err := c.Store.SaveToken(ctx, core.ServiceShare, "fixture"); err != nil {
		t.Fatal(err)
	}
	detail := `{"id":7,"name":"期末卷","like_count":0,"hate_count":3,"comment_count":14,"has_purchased":false,"path":"secret-marker"}`
	comments := `{"count":11,"records":[
		{"id":12,"material_id":7,"content":"第一行\n第二行","like_count":4,"hate_count":1,"created_at":"2026-12-01","user_id":1234567,"author_nickname":"secret-marker"},
		{"id":13,"material_id":7,"is_deleted":true,"content":"secret-marker","reply_count":3,"replies":[{"content":"secret-marker"}]},
		{"id":14,"material_id":7,"is_collapsed":true,"content":"secret-marker"}]}`
	replies := `{"count":3,"records":[{"id":15,"material_id":7,"root_id":13,"parent_id":13,"content":"有答案","reply_to_user_nickname":"secret-marker"}]}`
	calls := 0
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Host != "api-v2.share.dyweb.sjtu.cn" || r.Header.Get("Auth") != "fixture" {
			t.Fatal("unexpected feedback request")
		}
		var value string
		switch r.URL.RequestURI() {
		case "/api/v1/material/get/7":
			value = detail
		case "/api/v1/material/get/7/comments?page=1&page_size=10&sort=old":
			value = comments
		case "/api/v1/material/get/7/comments?page=2&page_size=10&sort=old":
			value = `{"count":11,"records":[{"id":21,"material_id":7,"content":"第十一条"}]}`
		case "/api/v1/material/get/7/comments/13/replies?page=1&page_size=10&sort=old":
			value = replies
		default:
			t.Fatal("unexpected route", r.URL.RequestURI())
		}
		return servicetest.JSON(200, `{"code":200,"success":true,"data":`+value+`}`), nil
	})}
	for _, q := range []ShareFeedbackQuery{{}, {ID: 7, CommentID: new(0)}, {ID: 7, Page: new(0)}, {ID: 7, Page: new(10001)}} {
		if _, _, err := c.GetShareMaterialFeedback(ctx, q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal("invalid feedback query", q, err)
		}
	}
	q := ShareFeedbackQuery{ID: 7}
	got, text, err := c.GetShareMaterialFeedback(ctx, q)
	if err != nil || got.LikeCount != 0 || got.DislikeCount != 3 || got.CommentCount != 14 || got.Total != 11 ||
		got.NextPage == nil || *got.NextPage != 2 || len(got.Items) != 3 || calls != 2 {
		t.Fatal("material totals and thread pagination", got, text, err)
	}
	if got.Items[0].Content != "第一行\n第二行" || got.Items[0].LikeCount != 4 || got.Items[0].DislikeCount != 1 ||
		!got.Items[1].Deleted || got.Items[1].ReplyCount != 3 || !got.Items[2].Collapsed || !strings.Contains(text, "点赞 0 · 点踩 3") {
		t.Fatal("comment text and counts", got, text)
	}
	last, _, err := c.GetShareMaterialFeedback(ctx, ShareFeedbackQuery{ID: 7, Page: new(2)})
	if err != nil || last.NextPage != nil || len(last.Items) != 1 || last.Items[0].ID != 21 {
		t.Fatal(last, err)
	}
	thread := ShareFeedbackQuery{ID: 7, CommentID: new(13)}
	sub, subText, err := c.GetShareMaterialFeedback(ctx, thread)
	if err != nil || sub.Total != 3 || sub.CommentCount != 14 || len(sub.Items) != 1 ||
		sub.Items[0].ParentID == nil || *sub.Items[0].ParentID != 13 || !strings.Contains(subText, "有答案") {
		t.Fatal(sub, subText, err)
	}
	raw, _ := json.Marshal([]any{got, sub})
	if strings.Contains(string(raw)+text+subText, "secret-marker") || strings.Contains(string(raw), "1234567") {
		t.Fatal("returned hidden comment, author, preview or file details")
	}
	replies = `{"count":1,"records":[{"id":15,"material_id":7,"root_id":21,"content":"wrong thread"}]}`
	if v, s, err := c.GetShareMaterialFeedback(ctx, thread); v != nil || s != "" || !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal("wrong thread", err)
	}
	for _, comments = range []string{`{}`, `{"count":1,"records":[{"id":15,"material_id":8}]}`} {
		if v, s, err := c.GetShareMaterialFeedback(ctx, q); v != nil || s != "" || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal("invalid feedback", err)
		}
	}
	detail = `{"id":7,"name":"空白","like_count":0,"hate_count":0,"comment_count":0}`
	comments = `{"count":0,"records":[]}`
	empty, _, err := c.GetShareMaterialFeedback(ctx, q)
	if err != nil || empty.Total != 0 || empty.Items == nil || len(empty.Items) != 0 || empty.NextPage != nil {
		t.Fatal(empty, err)
	}
	detail = `{"id":7,"name":"已屏蔽","blocked":1}`
	before := calls
	if _, _, err := c.GetShareMaterialFeedback(ctx, q); !core.IsFailureCode(err, core.ErrDenied) || calls != before+1 {
		t.Fatal("looked up restricted comments", err)
	}
}

func TestSharePurchaseTransport(t *testing.T) {
	base := &http.Transport{TLSClientConfig: &tls.Config{NextProtos: []string{"h2", "http/1.1"}}}
	one := sharePurchaseTransport(base).(*http.Transport)
	if !one.DisableKeepAlives || !one.Protocols.HTTP1() || one.Protocols.HTTP2() ||
		strings.Join(one.TLSClientConfig.NextProtos, ",") != "http/1.1" || base.TLSClientConfig.NextProtos[0] != "h2" {
		t.Fatal("purchase HTTP and TLS protocols differ or shared transport was modified")
	}
}

func TestSharePurchaseAndDownload(t *testing.T) {
	ctx := t.Context()
	c := &Client{Session: account.Session{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}, HTTP: core.NewManualHTTPClient(), Now: time.Now}}
	if err := c.Store.SaveToken(ctx, core.ServiceShare, "fixture"); err != nil {
		t.Fatal(err)
	}
	points, purchases, downloadLinks, transfers := 1, 0, 0, 0
	owned, failPurchase := false, false
	link := servicetest.StorageURL
	content := servicetest.PDFSample
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Referer() != "" {
			t.Fatal("unexpected header or method")
		}
		if r.URL.String() == servicetest.StorageURL {
			if r.Header.Get("Auth") != "" || r.Header.Get("Authorization") != "" {
				t.Fatal("credential sent to object storage")
			}
			transfers++
			res := servicetest.JSON(200, content)
			res.ContentLength = int64(len(content))
			return res, nil
		}
		if r.URL.Host != "api-v2.share.dyweb.sjtu.cn" || r.Header.Get("Auth") != "fixture" {
			t.Fatal("unexpected request")
		}
		switch r.URL.Path {
		case "/api/v1/material/get/7":
			return servicetest.JSON(200, fmt.Sprintf(`{"success":true,"code":200,"data":{"id":7,"name":"期末试卷","file_name":"../secret-marker.pdf","size":%d,"blocked":0,"points":%d,"is_mine":false,"has_purchased":%t}}`, len(servicetest.PDFSample), points, owned)), nil
		case "/api/v1/material/purchase/7":
			purchases++
			if failPurchase {
				return nil, errors.New("secret-marker")
			}
			owned = true
			return servicetest.JSON(200, `{"success":true,"code":200,"data":null}`), nil
		case "/api/v1/material/download/7":
			downloadLinks++
			return servicetest.JSON(200, fmt.Sprintf(`{"code":200,"success":true,"data":%q}`, link)), nil
		}
		t.Fatal("unknown request")
		return nil, nil
	})}
	purchase := SharePurchaseQuery{ID: 7, ExpectedPoints: new(1)}
	download := ShareDownloadQuery{ID: 7}
	if _, _, err := c.DownloadShareMaterial(ctx, download); !core.IsFailureCode(err, core.ErrDenied) || purchases != 0 || downloadLinks != 0 {
		t.Fatal("unowned item reached purchase or download", err)
	}
	points = 2
	if _, _, err := c.PurchaseShareMaterial(ctx, purchase); !core.IsFailureCode(err, core.ErrChanged) || purchases != 0 {
		t.Fatal("wrong expected price", err)
	}
	points = 1
	failPurchase = true
	if _, _, err := c.PurchaseShareMaterial(ctx, purchase); err == nil || !strings.Contains(err.Error(), "可能已扣分") || strings.Contains(err.Error(), "secret-marker") || purchases != 1 {
		t.Fatal("ambiguous outcome must not replay", err)
	}
	failPurchase = false
	bought, _, err := c.PurchaseShareMaterial(ctx, SharePurchaseQuery{ID: 7})
	if err != nil || bought.AlreadyOwned || bought.Points != 1 || purchases != 2 || downloadLinks != 0 {
		t.Fatal(bought, err)
	}
	again, _, err := c.PurchaseShareMaterial(ctx, purchase)
	if err != nil || !again.AlreadyOwned || purchases != 2 {
		t.Fatal(again, err)
	}
	link = "https://s3.jcloud.sjtu.edu.cn.example.org/file?secret-marker"
	if _, _, err := c.DownloadShareMaterial(ctx, download); err == nil || transfers != 0 || strings.Contains(err.Error(), "secret-marker") {
		t.Fatal("foreign URL accepted", err)
	}
	link = servicetest.StorageURL
	content = strings.Repeat("!", len(servicetest.PDFSample))
	if _, _, err := c.DownloadShareMaterial(ctx, download); err == nil || strings.Contains(err.Error(), "secret-marker") {
		t.Fatal("mislabeled data accepted")
	}
	content = servicetest.PDFSample
	saved, text, err := c.DownloadShareMaterial(ctx, download)
	if err != nil || !strings.Contains(text, saved.Path) || strings.Contains(text, "secret-marker") || purchases != 2 ||
		filepath.Base(filepath.Dir(saved.Path)) != "downloads" {
		t.Fatal(saved, err)
	}
	data, err := os.ReadFile(saved.Path)
	if err != nil || string(data) != servicetest.PDFSample || filepath.Ext(saved.Path) != ".pdf" {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(filepath.Dir(saved.Path)); err != nil || len(files) != 1 {
		t.Fatal("unexpected files after download", err)
	}

	dir := t.TempDir()
	download.Output = filepath.Join(dir, "Review material", "期末卷.PDF")
	saved, text, err = c.DownloadShareMaterial(ctx, download)
	if err != nil || saved.Path != download.Output || !strings.Contains(text, download.Output) {
		t.Fatal("explicit destination", saved, text, err)
	}
	if err := os.WriteFile(saved.Path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	before := downloadLinks
	if _, _, err := c.DownloadShareMaterial(ctx, download); !core.IsFailureCode(err, core.ErrDownload) || downloadLinks != before {
		t.Fatal("existing target should not be replaced", err)
	}
	if got, err := os.ReadFile(saved.Path); err != nil || string(got) != "keep" {
		t.Fatal("existing file changed", err)
	}
	download.Output = filepath.Join(dir, "wrong.exe")
	if _, _, err := c.DownloadShareMaterial(ctx, download); !core.IsFailureCode(err, core.ErrUsage) || downloadLinks != before {
		t.Fatal("wrong output extension", err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	download.Output = "~/期末复习.2027/"
	saved, _, err = c.DownloadShareMaterial(ctx, download)
	if err != nil || filepath.Dir(saved.Path) != filepath.Join(dir, "期末复习.2027") || filepath.Ext(saved.Path) != ".pdf" || purchases != 2 {
		t.Fatal("explicit directory", saved, err)
	}
}
