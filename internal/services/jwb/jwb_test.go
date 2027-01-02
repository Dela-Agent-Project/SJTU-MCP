package jwb

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const review = jwbPath + "123/render"

func TestFormTarget(t *testing.T) {
	for input, want := range map[string]string{
		"Travel_A-1":             jwbPath + "Travel_A-1/start",
		jwbPath + "Travel/start": jwbPath + "Travel/start",
		review + "/":             review,
	} {
		if got, err := JWBTarget(input); err != nil || got != want {
			t.Errorf("%q: %q %v", input, got, err)
		}
	}
	for _, q := range []Access{
		{Action: "open", Target: review + "?ticket=secret"},
		{Action: "open", Target: jwbPath + "../start"},
		{Action: "open", Target: jwbPath + "Travel/render"},
		{Action: "open", Target: "https://form.sjtu.edu.cn.example.org/infoplus/form/123/render"},
		{Action: "open", Target: "Travel", ServiceName: "事项"},
		{Action: "open", ServiceName: "事项", Category: "分类\u202e"},
		{Action: "begin", Target: review, SessionID: "id"},
		{Action: "submit", SessionID: "id"},
	} {
		if !core.IsFailureCode(q.Validate(), core.ErrUsage) {
			t.Errorf("accepted %+v", q)
		}
	}
	j := JWB{Background: func(_ context.Context, q JWBRequest) (*JWBResult, error) {
		return &JWBResult{SessionID: q.SessionID, Status: "opened", Title: "模拟", ReviewURL: review}, nil
	}}
	if _, _, err := j.Access(t.Context(), Access{Action: "open", Target: jwbPath + "456/render"}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal("switched tasks", err)
	}
}

func TestNoticeBoundToOneSession(t *testing.T) {
	ctx := t.Context()
	starts := 0
	j := JWB{Background: func(_ context.Context, q JWBRequest) (*JWBResult, error) {
		switch q.Access.Action {
		case "open":
			return &JWBResult{Status: "notice", Title: "测试", Notice: "申请须知", SessionID: q.SessionID}, nil
		case "begin":
			starts++
			return nil, errors.New("private-marker")
		case "release":
			return &JWBResult{Status: "released"}, nil
		}
		t.Fatal(q)
		return nil, nil
	}}
	open := Access{Action: "open", ServiceName: "测试", Category: "分类"}
	r, _, err := j.Access(ctx, open)
	if err != nil || r.Notice == "" || r.SessionID == "" || starts != 0 {
		t.Fatal(r, err)
	}
	if _, _, err := j.Access(ctx, open); !core.IsFailureCode(err, core.ErrBusy) {
		t.Fatal(err)
	}
	begin := Access{Action: "begin", SessionID: r.SessionID + "x"}
	if _, _, err := j.Access(ctx, begin); !core.IsFailureCode(err, core.ErrChanged) {
		t.Fatal(err)
	}
	begin.SessionID = r.SessionID
	for _, code := range []core.FailureCode{core.ErrWebView, core.ErrChanged} {
		if _, text, err := j.Access(ctx, begin); !core.IsFailureCode(err, code) || strings.Contains(text+err.Error(), "private-marker") || starts != 1 {
			t.Fatal(err, starts)
		}
	}
	if _, _, err := j.Access(ctx, Access{Action: "release", SessionID: r.SessionID}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := j.Access(ctx, begin); !core.IsFailureCode(err, core.ErrChanged) {
		t.Fatal(err)
	}
}

func openTestForm(t *testing.T, respond func(JWBRequest, *JWBResult) error) *JWB {
	t.Helper()
	j := &JWB{Background: func(_ context.Context, q JWBRequest) (*JWBResult, error) {
		r := &JWBResult{ReviewURL: review, SessionID: q.SessionID}
		switch q.Op {
		case "access":
			r.Status, r.Title = "opened", "测试"
		case "inspect":
			r.Status, r.Snapshot = "ready", q.Snapshot
			r.Fields = []JWBField{{ID: "f1", Label: "用途"}, {ID: "f2", Label: "地点", Filled: true}}
			r.Observed = []ObservedField{{ID: "r1", Label: "地址", Filled: true}}
		default:
			if q.ReviewURL != review || q.SessionID == "" {
				t.Fatal("missing page binding", q.Op)
			}
			return r, respond(q, r)
		}
		return r, nil
	}}
	if _, _, err := j.Access(t.Context(), Access{Action: "open", Target: review}); err != nil {
		t.Fatal(err)
	}
	return j
}

func TestPreviewAndFillScope(t *testing.T) {
	ctx := t.Context()
	var fills int
	j := openTestForm(t, func(q JWBRequest, r *JWBResult) error {
		switch q.Op {
		case "preview":
			r.Status = "preview"
			r.Preview = []JWBPreviewField{{ID: "f2", Value: "private-marker"}}
		case "fill":
			fills++
			r.Status, r.Filled, r.Failed = "partial", []string{"f1"}, []string{"f2"}
		default:
			t.Fatal(q.Op)
		}
		return nil
	})
	page, _, err := j.Inspect(ctx, struct{}{})
	if err != nil || len(page.Observed) != 1 {
		t.Fatal(page, err)
	}
	page.Fields[1].Filled = false // Caller-side metadata cannot grant overwrite permission.
	for _, values := range [][]JWBValue{
		{{"r1", "只读"}}, {{"f2", "覆盖"}}, {{"f1", "值"}, {"f1", "重复"}}, {{"f1", " "}}, {{"f1", strings.Repeat("字", 22000)}},
	} {
		if _, _, err := j.Fill(ctx, JWBFill{Snapshot: page.Snapshot, Values: values}); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(err)
		}
	}
	values := []JWBValue{{"f1", "模拟"}, {"f2", "甲厅"}}
	p, text, err := j.Preview(ctx, JWBPreview{Snapshot: page.Snapshot, Values: values, Overwrite: true})
	if err != nil || len(p.Preview) != 2 || !p.Preview[1].Overwrite || p.Preview[1].Value != "甲厅" || strings.Contains(text, "private-marker") {
		t.Fatal(p, text, err)
	}
	q := JWBFill{Snapshot: page.Snapshot, Values: values, Overwrite: true}
	if r, _, err := j.Fill(ctx, q); err != nil || r.Status != "partial" || fills != 1 {
		t.Fatal(r, err)
	}
	if _, _, err := j.Fill(ctx, q); !core.IsFailureCode(err, core.ErrChanged) {
		t.Fatal("replayed partial fill", err)
	}
	page, _, err = j.Inspect(ctx, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := j.SaveDraft(ctx, JWBSave{Snapshot: page.Snapshot, ReviewURL: review}); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatal("saved partial edit", err)
	}
}

func TestDraftReceiptAndReplay(t *testing.T) {
	for _, outcome := range []string{"saved", "wrong task", "disconnected"} {
		t.Run(outcome, func(t *testing.T) {
			ctx := t.Context()
			saves := 0
			j := openTestForm(t, func(q JWBRequest, r *JWBResult) error {
				switch q.Op {
				case "fill":
					r.Status, r.Filled = "filled", []string{"f1"}
				case "save":
					saves++
					r.Status = "saved"
					if outcome == "disconnected" {
						return errors.New("private-marker")
					}
					if outcome == "wrong task" {
						r.ReviewURL = jwbPath + "456/render?ticket=private-marker"
					}
				default:
					t.Fatal(q.Op)
				}
				return nil
			})
			inspect := func() string {
				r, _, err := j.Inspect(ctx, struct{}{})
				if err != nil || r.Snapshot == "" {
					t.Fatal(r, err)
				}
				return r.Snapshot
			}
			fill := JWBFill{Snapshot: inspect(), Values: []JWBValue{{"f1", "模拟"}}}
			if _, _, err := j.Fill(ctx, fill); err != nil {
				t.Fatal(err)
			}
			q := JWBSave{Snapshot: fill.Snapshot, ReviewURL: review}
			if _, _, err := j.SaveDraft(ctx, q); !core.IsFailureCode(err, core.ErrChanged) {
				t.Fatal("saved without reinspection", err)
			}
			q.Snapshot, q.ReviewURL = inspect(), jwbPath+"456/render"
			if _, _, err := j.SaveDraft(ctx, q); !core.IsFailureCode(err, core.ErrDenied) {
				t.Fatal("wrong target", err)
			}
			q.ReviewURL = review
			r, text, err := j.SaveDraft(ctx, q)
			want := "unverified"
			if outcome == "saved" {
				want = "saved"
			}
			if err != nil || r.Status != want || r.ReviewURL != review || strings.Contains(text, "private-marker") {
				t.Fatal(r, err)
			}
			if _, _, err := j.SaveDraft(ctx, q); !core.IsFailureCode(err, core.ErrChanged) || saves != 1 {
				t.Fatal("repeated save", err, saves)
			}
			fill.Snapshot = inspect()
			if _, _, err := j.Fill(ctx, fill); !core.IsFailureCode(err, core.ErrChanged) {
				t.Fatal("repeated write", err)
			}
		})
	}
}
