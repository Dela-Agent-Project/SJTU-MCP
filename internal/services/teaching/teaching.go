package teaching

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// Each multi-step lookup uses one snapshot, including session renewal and account checks.
type teachingSession struct {
	ctx    context.Context
	client *http.Client
	jar    *core.CookieJar
	route  string // Selected implementation for this call.
}

// ConnectTeaching replaces the single local session only after the new login works.
func (c *Client) ConnectTeaching(ctx context.Context, jar *core.CookieJar) error {
	if err := c.CheckTeaching(ctx, jar); err != nil {
		return err
	}
	return c.Store.SaveTeachingSession(ctx, jar)
}

// Login and status must use the same check. A teacher may have no access to
// student timetables. Verify the signed-in portal instead, never returning its contents.
func (c *Client) CheckTeaching(ctx context.Context, jar *core.CookieJar) error {
	if jar == nil {
		return core.NewFailure(core.ErrUsage)
	}
	switch jar.Role {
	case core.RoleStudent, core.RoleGraduate:
		_, err := FetchTimetableWithJar(ctx, c.HTTPClient(), jar, TimetableQuery{}, c.Time())
		if core.IsFailureCode(err, core.ErrDenied) {
			return shared.Failure(core.ErrDenied, core.TeachingRoleName(jar.Role)+"课表访问被拒绝。请核对所选身份和学校平台的访问权限。")
		}
		return err
	case core.RoleTeacher:
		// Verify the portal below.
	default:
		return core.NewFailure(core.ErrUsage)
	}
	raw, err := core.TeachingGet(ctx, c.HTTPClient(), jar, core.TeachingHome)
	if err != nil {
		if core.IsFailureCode(err, core.ErrExpired) {
			return shared.Failure(core.ErrExpired, "教务网登录已失效。请以教师身份重新连接，或运行 sjtu-mcp login --role teacher。")
		}
		return err
	}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return core.NewFailure(core.ErrInvalidData)
	}
	signedIn := false
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch shared.Attr(n, "id") {
		case "sessionUserKey":
			signedIn = n.Data == "input" && strings.TrimSpace(shared.Attr(n, "value")) != ""
		case "jsNav":
			// The site may offer several roles. Only the checked menu item is active.
			for icon := range n.Descendants() {
				if !strings.Contains(" "+shared.Attr(icon, "class")+" ", " glyphicon-ok ") {
					continue
				}
				selected := shared.NodeText(icon.Parent)
				if strings.Contains(selected, "学生") || selected == "本科生" || selected == "研究生" {
					return shared.Failure(core.ErrDenied, "教务网当前选中的是学生身份。请在学校页面确认身份，或选择本科生、研究生重新连接。")
				}
			}
		}
	}
	if !signedIn {
		return shared.Failure(core.ErrInvalidData, "无法从教务主页确认登录状态。请在教学信息服务网核对登录结果和当前身份。")
	}
	return nil
}

var semesterPattern = regexp.MustCompile(`^\d{4}-\d{4}-[123]$`)

func semesterForm(semester string) (url.Values, error) {
	if !semesterPattern.MatchString(semester) {
		return nil, shared.Failure(core.ErrUsage, "学期格式应为 2025-2026-1，末位 1、2、3 分别表示秋、春、夏。")
	}
	start, _ := strconv.Atoi(semester[:4])
	end, _ := strconv.Atoi(semester[5:9])
	if end != start+1 {
		return nil, shared.Failure(core.ErrUsage, "学年须包含连续的两个年份，如 2025-2026-1。")
	}
	code := []string{"3", "12", "16"}[semester[10]-'1']
	return url.Values{"xnm": {semester[:4]}, "xqm": {code}}, nil
}

func (c *Client) term(semester string) (string, url.Values, error) {
	if semester == "" {
		semester = jwc.CurrentSemester(c.Time())
	}
	form, err := semesterForm(semester)
	return semester, form, err
}

func validFilters(filters ...string) bool {
	for _, value := range filters {
		if value != "" {
			if _, err := shared.ValidateKeyword(value); err != nil {
				return false
			}
		}
	}
	return true
}

// Only explicitly selected scalar fields may leave the teaching service.
type teachingRow map[string]any

func (row teachingRow) text(key string) string {
	switch v := row[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return ""
	}
}

func (row teachingRow) has(keys ...string) bool {
	for _, key := range keys {
		if row.text(key) == "" {
			return false
		}
	}
	return true
}

func (row teachingRow) project(fields map[string]string) map[string]any {
	out := make(map[string]any, len(fields))
	for key, name := range fields {
		switch v := row[key].(type) {
		case string:
			out[name] = shared.CleanField(v)
		case float64:
			out[name] = v
		}
	}
	return out
}

func (s teachingSession) lookup(path string) ([]teachingRow, error) {
	raw, err := core.TeachingGet(s.ctx, s.client, s.jar, path)
	if err != nil {
		return nil, err
	}
	var rows []teachingRow
	if json.Unmarshal(raw, &rows) != nil || rows == nil {
		return nil, core.NewFailure(core.ErrInvalidData)
	}
	return rows, nil
}

type teachingGrid struct {
	Items []teachingRow `json:"items"`
	Total *int          `json:"totalResult"`
	Pages *int          `json:"totalPage"`
	page  int
}

func (s teachingSession) grid(path, referer string, form url.Values, required ...string) (teachingGrid, error) {
	var grid teachingGrid
	raw, err := core.TeachingPost(s.ctx, s.client, s.jar, path, referer, form)
	if err != nil {
		return grid, err
	}
	if json.Unmarshal(raw, &grid) != nil || grid.Items == nil {
		return grid, core.NewFailure(core.ErrInvalidData)
	}
	for _, r := range grid.Items {
		if r == nil || !r.has(required...) {
			return grid, core.NewFailure(core.ErrInvalidData)
		}
	}
	return grid, nil
}

func validTeachingPage(page *int) bool {
	if page == nil {
		return true
	}
	_, err := shared.ValidatePage(*page)
	return err == nil && *page > 0
}

func (s teachingSession) page(path, referer string, form url.Values, page *int, required ...string) (teachingGrid, error) {
	if !validTeachingPage(page) {
		return teachingGrid{}, shared.Failure(core.ErrUsage, "页码应为 1 至 10000 的整数。")
	}
	n := 1
	if page != nil {
		n = *page
	}
	if referer == "" {
		referer = path
	}
	form.Set("queryModel.showCount", "30")
	form.Set("queryModel.currentPage", strconv.Itoa(n))
	grid, err := s.grid(path, referer, form, required...)
	if err != nil {
		return grid, err
	}
	if grid.Total == nil || grid.Pages == nil || *grid.Total < 0 || *grid.Pages < 0 {
		return grid, core.NewFailure(core.ErrInvalidData)
	}
	grid.page = n
	return grid, nil
}

func (g teachingGrid) result(items []map[string]any) map[string]any {
	result := map[string]any{"total": *g.Total, "page": g.page, "nextPage": nil, "items": items}
	if g.page < *g.Pages {
		result["nextPage"] = g.page + 1
	}
	return result
}

func (g teachingGrid) project(fields map[string]string) []map[string]any {
	items := make([]map[string]any, len(g.Items))
	for i, row := range g.Items {
		items[i] = row.project(fields)
	}
	return items
}

type teachingForm struct {
	values  map[string]string
	options map[string]url.Values
	inputs  []*html.Node
}

func (s teachingSession) form(path string) (teachingForm, error) {
	data, err := core.TeachingGet(s.ctx, s.client, s.jar, path)
	if err != nil {
		return teachingForm{}, err
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return teachingForm{}, core.NewFailure(core.ErrInvalidData)
	}
	f := teachingForm{values: make(map[string]string), options: make(map[string]url.Values)}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		id := shared.Attr(n, "id")
		value := shared.Attr(n, "value")
		switch n.Data {
		case "select":
			options := url.Values{}
			for opt := range n.Descendants() {
				if opt.Type != html.ElementNode || opt.Data != "option" {
					continue
				}
				key := shared.Attr(opt, "value")
				if len(options) == 0 || shared.HasAttr(opt, "selected") {
					value = key
				}
				options.Add(key, shared.NodeText(opt))
			}
			f.options[id] = options
			if name := shared.Attr(n, "name"); name != "" {
				f.options[name] = options
			}
		case "input":
			f.inputs = append(f.inputs, n)
		case "textarea":
			value = shared.NodeText(n)
		default:
			if id != "btn_tj" {
				continue
			}
		}
		if id != "" {
			f.values[id] = strings.TrimSpace(value)
		}
	}
	return f, nil
}

// TeachingTermQuery selects a page of results, with tool-specific semester defaults.
type TeachingTermQuery struct {
	Semester string `json:"semester,omitempty" jsonschema:"学期，如 2025-2026-1，末位 1 秋、2 春、3 夏。"`
	Page     *int   `json:"page,omitempty" jsonschema:"页码，从 1 开始，每页 30 条。"`
}

const examPath = "/kwgl/kscx_cxXsksxxIndex.html?doType=query&gnmkdm=N358105"

func (s teachingSession) examPage(term string, form url.Values, page *int) (teachingGrid, error) {
	if s.route != core.RoleStudent {
		return teachingGrid{}, core.NewFailure(core.ErrDenied)
	}
	g, err := s.page(examPath, "", form, page)
	if err != nil {
		return g, err
	}
	for _, row := range g.Items {
		// ksmc is the exam title. Non-course examinations may lack kcmc.
		if !row.has("kcmc") && !row.has("ksmc") {
			return teachingGrid{}, core.NewFailure(core.ErrInvalidData)
		}
		year := strings.TrimSuffix(row.text("xnmc"), "学年")
		season := strings.TrimSuffix(strings.TrimPrefix(row.text("xqmmc"), "第"), "学期")
		switch season {
		case "秋", "秋季":
			season = "1"
		case "春", "春季":
			season = "2"
		case "夏", "夏季":
			season = "3"
		}
		if year != "" && year != term[:9] || season != "" && season != term[10:] ||
			row.has("xnm") && row.text("xnm") != form.Get("xnm") || row.has("xqm") && row.text("xqm") != form.Get("xqm") {
			return teachingGrid{}, shared.Failure(core.ErrInvalidData, "返回的考试学期与所查学期不符，请核对教务网。")
		}
		if !row.has("cdxqmc") && row.has("xqmc") {
			row["cdxqmc"] = row["xqmc"]
		}
	}
	return g, nil
}

// ExamScheduleQuery selects only the signed-in student's published examinations.
type ExamScheduleQuery struct {
	Semester string `json:"semester,omitempty" jsonschema:"学期，如 2025-2026-1，末位 1 秋、2 春、3 夏。"`
	Page     *int   `json:"page,omitempty" jsonschema:"页码，从 1 开始，本科每页 30 条，研究生每页 10 条。"`
	Graduate bool   `json:"graduate,omitempty" jsonschema:"默认按登录身份查询。传 true 可指定研究生平台。"`
}

func (c *Client) ExamSchedule(ctx context.Context, q ExamScheduleQuery) (map[string]any, error) {
	if !validTeachingPage(q.Page) {
		return nil, shared.Failure(core.ErrUsage, "页码应为 1 至 10000 的整数。")
	}
	term, form, err := c.term(q.Semester)
	if err != nil {
		return nil, err
	}
	return withTeaching(ctx, c, "exam_schedule", q.Graduate, func(s teachingSession) (map[string]any, error) {
		if s.route == core.RoleGraduate {
			return graduateExamSchedule(s, term, q.Page)
		}
		g, err := s.examPage(term, form, q.Page)
		if err != nil {
			return nil, err
		}
		out := g.result(g.project(map[string]string{
			"kcmc": "courseName", "kch": "courseCode", "ksmc": "exam", "kssj": "time", "cdxqmc": "campus",
			"cdmc": "room", "ksfs": "format", "khfs": "assessment", "jxbmc": "className",
		}))
		out["semester"], out["timezone"] = term, "Asia/Shanghai"
		return out, nil
	})
}
