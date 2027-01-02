package webview

import (
	"context"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwb"
)

func TestJWBSessionAndOrigins(t *testing.T) {
	if jwbSessionName("") == jwbSessionName(t.TempDir()) || jwbSessionName("one") == jwbSessionName("two") {
		t.Fatal("shared JWB profile")
	}
	const entry = jwb.JWBOrigin + "/infoplus/form/Example/start"
	const review = jwb.JWBOrigin + "/infoplus/form/123/render"
	if !jwbStart(entry) || jwbStart(review) || jwbReview(entry) != "" || jwbReview(review+"?from=todo#page") != review {
		t.Fatal("unexpected task route")
	}
	for _, raw := range []string{
		"https://form.sjtu.edu.cn.example.org/infoplus/form/123/render",
		"https://form.sjtu.edu.cn@invalid.example/infoplus/form/123/render",
		"https://my.sjtu.edu.cn/infoplus/form/123/render",
		"http://form.sjtu.edu.cn/infoplus/form/123/render",
		review + "/next", review + "%20",
	} {
		if jwbStart(raw) || jwbReview(raw) != "" {
			t.Error("accepted non-task URL", raw)
		}
	}
}

type pendingTab struct {
	schoolPage
	t         *testing.T
	responses []string
}

func (p *pendingTab) EvalContext(context.Context, string) (any, error) {
	if len(p.responses) == 0 {
		p.t.Fatal("retried a possible pending tab click")
	}
	status := p.responses[0]
	p.responses = p.responses[1:]
	return `{"status":"` + status + `"}`, nil
}

func TestJWBPendingWaitsOnlyBeforeClick(t *testing.T) {
	for _, statuses := range [][]string{{"waiting", "clicked"}, {"unavailable"}} {
		page := &pendingTab{t: t, responses: statuses}
		b := &backgroundPage{jwbBrowser: &jwbBrowser{page: page}}
		if !b.openPending() || len(page.responses) != 0 {
			t.Fatal("did not proceed to read-only task lookup")
		}
	}
}
