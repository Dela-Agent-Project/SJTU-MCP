package wj

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestWJStatsChoiceAggregatesOnly(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(ctx, core.ServiceWJ, "test-session"); err != nil {
		t.Fatal(err)
	}
	c := &Client{Session: account.Session{Store: store}}
	const path = "/api/v1/manage/questionnaire/created"
	missingCount := false
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("auth") != "test-session" || r.URL.Host != "wj.sjtu.edu.cn" {
			t.Fatal("unexpected request")
		}
		switch r.URL.RequestURI() {
		case path + "?archive=0":
			return servicetest.JSON(200, `{"success":true,"data":[{"id":3,"name":"test","status":1,"submit_count":1}]}`), nil
		case path + "/3/questions":
			return servicetest.JSON(200, `{"success":true,"data":[{"id":1,"type":1,"title":"跳过"},{"id":2,"type":3,"title":"时段"},{"id":3,"type":2,"title":"活动"}]}`), nil
		case path + "/3/data/table/2":
			if missingCount {
				return servicetest.JSON(200, `{"success":true,"data":{"data":[{"x":"上午"}]}}`), nil
			}
			return servicetest.JSON(200, `{"success":true,"data":{"data":[{"x":"上午","y":0},{"x":"下午","y":1}]}}`), nil
		case path + "/3/data/table/3":
			return servicetest.JSON(200, `{"success":true,"data":{"data":[{"x":"甲","y":1},{"x":"乙","y":1}]}}`), nil
		default:
			t.Fatal("unexpected path", r.URL.Path)
			return nil, nil
		}
	})}
	if _, _, err := c.Stats(ctx, Query{ID: 4}); err == nil {
		t.Fatal("accepted unlisted ID")
	}
	stats, msg, err := c.Stats(ctx, Query{ID: 3})
	if err != nil || stats.Skipped != 1 || len(stats.Questions) != 2 || stats.Questions[0].Kind != "单选" || stats.Questions[1].Kind != "多选" || !strings.Contains(msg, "上午  0") || !strings.Contains(msg, "乙  1") {
		t.Fatal(stats, msg, err)
	}
	missingCount = true
	if _, _, err := c.Stats(ctx, Query{ID: 3}); err == nil {
		t.Fatal("treated missing counts as zero")
	}
}
