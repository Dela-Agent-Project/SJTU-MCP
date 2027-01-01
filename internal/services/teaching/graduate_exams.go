package teaching

import (
	"encoding/json"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func graduateExamGrid(raw []byte, page int) (teachingGrid, error) {
	var response struct {
		Code  json.Number `json:"code"`
		Datas map[string]struct {
			Rows  []teachingRow `json:"rows"`
			Total flexInt       `json:"totalSize"`
			Page  flexInt       `json:"pageNumber"`
			Size  flexInt       `json:"pageSize"`
			Ext   struct {
				Pages flexInt `json:"totalPage"`
				Code  flexInt `json:"code"`
			} `json:"extParams"`
		} `json:"datas"`
	}
	bad := shared.Failure(core.ErrInvalidData, "研究生考试查询失败（分页数据校验）。请到研究生应用管理平台核对。")
	if json.Unmarshal(raw, &response) != nil || response.Code != "0" {
		return teachingGrid{}, shared.Failure(core.ErrInvalidData, "研究生考试查询失败（响应外层结构）。请到研究生应用管理平台核对。")
	}
	d, ok := response.Datas["wdksxxcx"]
	if !ok || d.Rows == nil {
		return teachingGrid{}, shared.Failure(core.ErrInvalidData, "研究生考试查询失败（缺少考试数据表）。请到研究生应用管理平台核对。")
	}
	if d.Rows == nil || !d.Total.set || !d.Page.set || !d.Size.set || !d.Ext.Pages.set || !d.Ext.Code.set || d.Ext.Code.val != 1 ||
		d.Total.val < 0 || d.Page.val != page || d.Size.val != core.GraduateExamPageSize || d.Ext.Pages.val < 0 {
		return teachingGrid{}, bad
	}
	pages := d.Total.val / d.Size.val
	if d.Total.val%d.Size.val != 0 {
		pages++
	}
	if page > max(1, pages) || d.Ext.Pages.val != pages && !(d.Total.val == 0 && d.Ext.Pages.val == 1) {
		return teachingGrid{}, bad
	}
	want := 0
	if page <= pages {
		want = min(d.Size.val, d.Total.val-(page-1)*d.Size.val)
	}
	if len(d.Rows) != want {
		return teachingGrid{}, bad
	}
	for _, row := range d.Rows {
		if row == nil {
			return teachingGrid{}, bad
		}
	}
	return teachingGrid{Items: d.Rows, Total: &d.Total.val, Pages: &pages, page: page}, nil
}

func graduateExamSchedule(s teachingSession, term string, requested *int) (map[string]any, error) {
	page := 1
	if requested != nil {
		page = *requested
	}
	code := graduateSemesterCode(term)
	raw, owner, err := core.GraduateExamPage(s.ctx, s.client, s.jar, code, page)
	if err != nil {
		return nil, err
	}
	g, err := graduateExamGrid(raw, page)
	if err != nil {
		return nil, err
	}
	for _, row := range g.Items {
		if !row.has("XH", "XNXQDM", "KSAPWID", "KCMC") || row.text("XH") != owner || row.text("XNXQDM") != code || row.text("SFFBKSAP") != "1" {
			return nil, shared.Failure(core.ErrInvalidData, "研究生考试记录与本人、学期或已发布安排不符，请到研究生应用管理平台核对。")
		}
	}
	out := g.result(g.project(map[string]string{
		"KCMC": "courseName", "KCDM": "courseCode", "KSSJMS": "time", "JASMC": "room", "KSLXDM_DISPLAY": "format",
	}))
	out["semester"], out["timezone"], out["graduate"] = term, "Asia/Shanghai", true
	return out, nil
}
