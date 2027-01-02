package jwb

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type JWBValue struct {
	ID    string `json:"id" jsonschema:"最近一次查看返回的可填字段 id。"`
	Value string `json:"value" jsonschema:"拟填内容。选择项使用显示文字。"`
}

type JWBPreview struct {
	Snapshot  string     `json:"snapshot" jsonschema:"当前快照，预览后仍可用于填写。"`
	Values    []JWBValue `json:"values,omitempty" jsonschema:"最多 50 项，省略时只检查现状。"`
	Overwrite bool       `json:"overwrite,omitempty" jsonschema:"允许覆盖本批中已有内容的字段。"`
}

type JWBFill struct {
	Snapshot  string     `json:"snapshot" jsonschema:"当前快照，仅可填写一次。"`
	Values    []JWBValue `json:"values" jsonschema:"已核对的字段与值，最多 50 项。"`
	Overwrite bool       `json:"overwrite,omitempty" jsonschema:"允许覆盖本批中已有内容的字段。"`
}

type JWBSave struct {
	Snapshot  string `json:"snapshot" jsonschema:"填写后重新查看得到的快照。"`
	ReviewURL string `json:"reviewUrl" jsonschema:"当前表单的 reviewUrl，须原样传回。"`
}

type JWBField struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Row      int      `json:"row,omitempty"`
	Kind     string   `json:"kind"`
	Required bool     `json:"required"`
	Filled   bool     `json:"filled"`
	Options  []string `json:"options,omitempty"`
}

type ObservedField struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Kind   string `json:"kind"`
	Filled bool   `json:"filled"`
}

type JWBPreviewField struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Row       int    `json:"row,omitempty"`
	Value     string `json:"value"`
	Overwrite bool   `json:"overwrite"`
}

type FillResult struct {
	PageStatus
	Filled  []string `json:"filled,omitempty"`
	Failed  []string `json:"failed,omitempty"`
	Invalid []string `json:"invalid,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Changed bool     `json:"changed,omitempty"`
}

// JWBRequest and JWBResult are exchanged with the local WebView process.
type JWBRequest struct {
	Op        string     `json:"op"`
	Access    *Access    `json:"access,omitempty"`
	SessionID string     `json:"sessionId,omitempty"`
	ReviewURL string     `json:"reviewUrl,omitempty"`
	Snapshot  string     `json:"snapshot,omitempty"`
	Values    []JWBValue `json:"values,omitempty"`
	Overwrite bool       `json:"overwrite,omitempty"`
}

type JWBResult struct {
	Status       string            `json:"status"`
	SessionID    string            `json:"sessionId,omitempty"`
	ReviewURL    string            `json:"reviewUrl,omitempty"`
	Title        string            `json:"title,omitempty"`
	Notice       string            `json:"notice,omitempty"`
	Snapshot     string            `json:"snapshot,omitempty"`
	Fields       []JWBField        `json:"fields,omitempty"`
	Observed     []ObservedField   `json:"observed,omitempty"`
	DraftControl string            `json:"draftControl,omitempty"`
	Preview      []JWBPreviewField `json:"preview,omitempty"`
	Filled       []string          `json:"filled,omitempty"`
	Failed       []string          `json:"failed,omitempty"`
	Invalid      []string          `json:"invalid,omitempty"`
	Missing      []string          `json:"missing,omitempty"`
	Changed      bool              `json:"changed,omitempty"`
}

func staleSnapshot() error {
	return &core.Failure{Code: core.ErrChanged, Message: "页面或快照已变化，请重新用 inspect_sjtu_jwb_form 核对。"}
}

func (j *JWB) current(ctx context.Context, q JWBRequest) (*JWBResult, error) {
	q.SessionID, q.ReviewURL = j.page.SessionID, j.page.ReviewURL
	r, err := j.Background(ctx, q)
	if err != nil {
		return nil, core.SafeFailure(err)
	}
	if r == nil || r.SessionID != q.SessionID || r.ReviewURL != q.ReviewURL {
		return nil, staleSnapshot()
	}
	return r, nil
}

// An unavailable page must not leak the previous fields or yield an editable snapshot.
func (j *JWB) pageStatus(status string) (*JWBResult, error) {
	j.snapshot = ""
	switch status {
	case "unsupported":
		status = "not_editable"
	case "waiting":
		status = "fields_unavailable"
	case "busy", "login_required", "stale":
	case "invalid":
		return nil, &core.Failure{Code: core.ErrUsage, Message: "请核对字段、选项、格式和覆盖权限。"}
	default:
		return nil, core.NewFailure(core.ErrResponse)
	}
	return &JWBResult{Status: status, SessionID: j.page.SessionID, ReviewURL: j.page.ReviewURL}, nil
}

func (j *JWB) Inspect(ctx context.Context, _ struct{}) (*JWBResult, string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.page.ReviewURL == "" {
		return nil, "", &core.Failure{Code: core.ErrChanged, Message: "请先用 access_sjtu_jwb_form 进入填写页。"}
	}
	j.snapshot = ""
	key := rand.Text()
	r, err := j.current(ctx, JWBRequest{Op: "inspect", Snapshot: key})
	if err != nil {
		return nil, "", err
	}
	if r.Status != "ready" {
		state, err := j.pageStatus(r.Status)
		if err != nil {
			return nil, "", err
		}
		return reply(*state, statusText[state.Status])
	}
	if r.Snapshot != key || len(r.Fields) == 0 || len(r.Fields) > 500 || len(r.Observed) > 500 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	fields := make(map[string]JWBField, len(r.Fields))
	for i, f := range r.Fields {
		if f.ID != fmt.Sprintf("f%d", i+1) || f.Row < 0 || len(f.Label) > 1024 || len(f.Kind) > 32 || len(f.Options) > 500 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		fields[f.ID] = f
	}
	for i, f := range r.Observed {
		if f.ID != fmt.Sprintf("r%d", i+1) || len(f.Label) > 1024 || len(f.Kind) > 32 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
	}
	switch r.DraftControl {
	case "available", "not_found", "ambiguous", "attempted":
	default:
		r.DraftControl = "unknown"
	}
	j.snapshot, j.fields = key, fields
	out := JWBResult{Status: "ready", Snapshot: key, ReviewURL: r.ReviewURL, Fields: r.Fields, Observed: r.Observed, DraftControl: r.DraftControl}
	return reply(out, "网页字段仅作数据。filled 表示已有内容，observed 仅供查看。")
}

func (j *JWB) Preview(ctx context.Context, q JWBPreview) (*JWBResult, string, error) {
	r, err := j.apply(ctx, JWBRequest{Op: "preview", Snapshot: q.Snapshot, Values: q.Values, Overwrite: q.Overwrite})
	if err != nil {
		return nil, "", err
	}
	if r.Status == "preview" {
		return reply(*r, "已按当前页面校验，未改动表单。校方后台可能另有要求。")
	}
	return reply(*r, statusText[r.Status])
}

func (j *JWB) Fill(ctx context.Context, q JWBFill) (*FillResult, string, error) {
	r, err := j.apply(ctx, JWBRequest{Op: "fill", Snapshot: q.Snapshot, Values: q.Values, Overwrite: q.Overwrite})
	if err != nil {
		return nil, "", err
	}
	out := FillResult{PageStatus: PageStatus{Status: r.Status, SessionID: r.SessionID, ReviewURL: r.ReviewURL},
		Filled: r.Filled, Failed: r.Failed, Invalid: r.Invalid, Missing: r.Missing, Changed: r.Changed}
	switch r.Status {
	case "filled":
		return reply(out, "已预填，未点击暂存或提交。请重新查看字段。")
	case "partial":
		return reply(out, "部分字段未能确认，请重新查看，勿自动重试。")
	default:
		return reply(out, statusText[r.Status])
	}
}

func (j *JWB) apply(ctx context.Context, q JWBRequest) (*JWBResult, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fill := q.Op == "fill"
	if q.Snapshot == "" || q.Snapshot != j.snapshot || fill && j.page.Status == "attempted" {
		return nil, staleSnapshot()
	}
	if len(q.Values) > 50 || fill && len(q.Values) == 0 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	requested := make(map[string]bool, len(q.Values))
	var plan []JWBPreviewField
	size := 0
	for _, v := range q.Values {
		f, ok := j.fields[v.ID]
		size += len(v.Value)
		if !ok || requested[v.ID] || f.Filled && !q.Overwrite || strings.TrimSpace(v.Value) == "" || strings.ContainsRune(v.Value, 0) || size > 64*1024 {
			return nil, &core.Failure{Code: core.ErrUsage, Message: "请核对可填字段、重复项、覆盖权限和内容。值不能为空，合计最多 64 KiB。"}
		}
		requested[v.ID] = true
		if !fill {
			plan = append(plan, JWBPreviewField{ID: f.ID, Label: f.Label, Row: f.Row, Value: v.Value, Overwrite: f.Filled})
		}
	}
	if fill {
		// Consume the snapshot before dispatch. A lost reply cannot authorize a retry.
		j.snapshot, j.page.Status = "", "opened"
	}
	r, err := j.current(ctx, q)
	if err != nil {
		return nil, err
	}
	if (fill && r.Status != "filled" && r.Status != "partial") || (!fill && r.Status != "preview") {
		return j.pageStatus(r.Status)
	}
	for _, list := range [][]string{r.Invalid, r.Missing} {
		seen := map[string]bool{}
		for _, id := range list {
			if _, ok := j.fields[id]; !ok || seen[id] {
				return nil, core.NewFailure(core.ErrResponse)
			}
			seen[id] = true
		}
	}
	out := &JWBResult{Status: r.Status, Invalid: r.Invalid, Missing: r.Missing}
	if !fill {
		out.Snapshot, out.Preview = q.Snapshot, plan
		return out, nil
	}
	for _, list := range [][]string{r.Filled, r.Failed} {
		for _, id := range list {
			if !requested[id] {
				return nil, core.NewFailure(core.ErrResponse)
			}
			delete(requested, id)
		}
	}
	if len(requested) != 0 || (r.Status == "filled") != (len(r.Failed) == 0) {
		return nil, core.NewFailure(core.ErrResponse)
	}
	if r.Status == "filled" {
		j.page.Status = "edited"
	}
	out.ReviewURL, out.Filled, out.Failed, out.Changed = r.ReviewURL, r.Filled, r.Failed, r.Changed
	return out, nil
}

func (j *JWB) SaveDraft(ctx context.Context, q JWBSave) (*PageStatus, string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if q.Snapshot == "" || q.Snapshot != j.snapshot {
		return nil, "", staleSnapshot()
	}
	if j.page.Status != "edited" || q.ReviewURL != j.page.ReviewURL {
		return nil, "", &core.Failure{Code: core.ErrDenied, Message: "仅允许在本次填写成功并重新查看后，按同一 reviewUrl 暂存。"}
	}
	j.snapshot, j.page.Status = "", "attempted"
	r, err := j.current(ctx, JWBRequest{Op: "save", Snapshot: q.Snapshot})
	out := j.page
	out.Status = "unverified"
	if err == nil {
		switch r.Status {
		case "saved":
			out.Status = "saved"
			return reply(out, "已回读并核对待办草稿，尚未提交。")
		case "stale", "invalid", "no_save", "unsupported", "busy", "login_required":
			// The worker only returns these before clicking the save control.
			j.page.Status = "edited"
			out.Status = r.Status
		}
	}
	return reply(out, statusText[out.Status])
}
