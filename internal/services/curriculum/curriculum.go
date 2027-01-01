package curriculum

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const curriculumSite = "https://mentor.sjtu.edu.cn/jwc/plans/"
const curriculaPageSize = 24

var curriculumID = regexp.MustCompile(`^[A-F0-9]{32}$`)
var curriculumCredits = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,3})?$`)

type CurriculaQuery struct {
	Cohort string `json:"cohort,omitempty" jsonschema:"四位适用年级，如 2026。留空或 all 查全部已展示年级。"`
	Query  string `json:"query,omitempty" jsonschema:"专业、学院或专业代码，最多 100 字，会提交给学校的公开培养计划查询页。"`
	Page   *int   `json:"page,omitempty" jsonschema:"公开目录页码，从 1 开始，每页最多 24 个计划。"`
}

type Curriculum struct {
	ID              string `json:"id"`
	Major           string `json:"major"`
	MajorCode       string `json:"majorCode"`
	College         string `json:"college"`
	Cohort          string `json:"cohort"`
	RequiredCredits string `json:"requiredCredits"`
	URL             string `json:"url"`
}

type CurriculaPage struct {
	Cohort   string       `json:"cohort"`
	Page     int          `json:"page"`
	Total    int          `json:"total"`
	Items    []Curriculum `json:"items"`
	NextPage *int         `json:"nextPage,omitempty"`
	Note     string       `json:"note"`
	URL      string       `json:"url"`
}

func (c *Client) ListCurricula(ctx context.Context, q CurriculaQuery) (*CurriculaPage, string, error) {
	if q.Cohort == "" {
		q.Cohort = "all"
	}
	if q.Cohort != "all" && !shared.CohortPattern.MatchString(q.Cohort) || utf8.RuneCountInString(q.Query) > 100 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if page < 1 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, err := shared.ValidatePage(page)
	if err != nil {
		return nil, "", err
	}
	if q.Query != "" {
		q.Query, err = shared.ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
	}
	params := url.Values{"grade": {q.Cohort}, "keyword": {q.Query}, "page": {strconv.Itoa(page)}}
	doc, err := c.HTML(ctx, curriculumSite+"?"+params.Encode())
	if err != nil {
		return nil, "", err
	}

	bad := core.NewFailure(core.ErrResponse)
	out := &CurriculaPage{Cohort: q.Cohort, Page: page, Items: []Curriculum{}, URL: curriculumSite,
		Note: "公开目录含尚未分流的专业，不含微专业。这里只列主修计划，实际毕业要求请核对学院通知和个人培养计划。"}
	card := shared.FirstClass(doc, "curriculum-results-card")
	if card == nil {
		return nil, "", bad
	}
	heading := shared.FirstClass(card, "curriculum-results-heading")
	count, ok := strings.CutSuffix(shared.PublicField(shared.FirstTag(heading, "span")), " 个计划")
	total, err := strconv.Atoi(count)
	if !ok || err != nil || total < 0 || total > 10000*curriculaPageSize {
		return nil, "", bad
	}
	out.Total = total
	// A search can be silently reset by the site. Verify both filters before returning results.
	var keywordOK, cohortOK bool
	for n := range doc.Descendants() {
		if n.Data == "input" && shared.Attr(n, "id") == "plan-keyword" && shared.HasAttr(n, "value") && shared.Attr(n, "value") == q.Query {
			keywordOK = true
		}
		if n.Data == "option" && n.Parent != nil && shared.Attr(n.Parent, "id") == "plan-grade" && shared.HasAttr(n, "selected") && shared.Attr(n, "value") == q.Cohort {
			cohortOK = true
		}
	}
	if !keywordOK || !cohortOK {
		return nil, "", bad
	}
	if page > 1 && (page-1)*curriculaPageSize >= total {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	if total == 0 {
		if !strings.Contains(shared.PublicField(shared.FirstClass(card, "curriculum-empty")), "没有找到符合条件的培养计划") || shared.FirstClass(card, "curriculum-plan-row") != nil {
			return nil, "", bad
		}
	} else {
		table := shared.FirstClass(card, "curriculum-plan-list")
		if table == nil {
			return nil, "", bad
		}
		seen := map[string]bool{}
		for tr := range table.Descendants() {
			if tr.Type != html.ElementNode || tr.Data != "tr" || tr.Parent.Data != "tbody" {
				continue
			}
			id, ok := strings.CutPrefix(shared.Attr(tr, "id"), "plan-")
			a := shared.FirstTag(tr, "a")
			if !ok || !curriculumID.MatchString(id) || seen[id] || a == nil {
				return nil, "", bad
			}
			path, _, _ := strings.Cut(shared.Attr(a, "href"), "?")
			if path != "/jwc/plans/view/"+id+"/" {
				return nil, "", bad
			}
			seen[id] = true
			item := Curriculum{
				ID: id, URL: curriculumSite + "view/" + id + "/",
				Major:           shared.PublicField(shared.FirstClass(a, "curriculum-plan-title")),
				MajorCode:       shared.PublicField(shared.FirstClass(tr, "curriculum-code-chip")),
				College:         shared.PublicField(shared.FirstClass(tr, "curriculum-plan-college")),
				Cohort:          strings.TrimSuffix(shared.PublicField(shared.FirstClass(tr, "curriculum-grade-chip")), "级"),
				RequiredCredits: shared.PublicField(shared.FirstTag(shared.FirstClass(tr, "curriculum-plan-credits"), "strong")),
			}
			if item.Major == "" || item.College == "" || item.MajorCode == "" || !shared.CohortPattern.MatchString(item.Cohort) || q.Cohort != "all" && item.Cohort != q.Cohort || !curriculumCredits.MatchString(item.RequiredCredits) {
				return nil, "", bad
			}
			out.Items = append(out.Items, item)
		}
		if len(out.Items) != min(curriculaPageSize, total-curriculaPageSize*(page-1)) {
			return nil, "", bad
		}
	}
	if total > curriculaPageSize {
		nav := shared.FirstClass(card, "curriculum-pagination")
		if nav == nil {
			return nil, "", bad
		}
		var current string
		for n := range nav.Descendants() {
			if shared.Attr(n, "aria-current") == "page" {
				current = shared.PublicField(n)
			}
		}
		if current != strconv.Itoa(page) {
			return nil, "", core.NewFailure(core.ErrPagination)
		}
		if page*curriculaPageSize < total {
			out.NextPage = new(page + 1)
		}
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(it Curriculum) string {
		return fmt.Sprintf("%s级  %s（%s）  %s  要求 %s 学分\n%s  %s", it.Cohort, it.Major, it.MajorCode, it.College, it.RequiredCredits, it.ID, it.URL)
	})
	return out, fmt.Sprintf("共 %d 个主修培养计划  %s\n%s", out.Total, out.Note, text), nil
}

type CurriculumQuery struct {
	ID string `json:"id" jsonschema:"list_sjtu_curricula 返回的公开主修计划 id，32 位大写十六进制。"`
}

type CurriculumCoursesQuery struct {
	CurriculumQuery
	Scope string `json:"scope,omitempty" jsonschema:"plan 只查计划直接列出的条目（默认）、group 只查关联课程组的候选项、all 两者。直接列出也可能是选修。"`
	Query string `json:"query,omitempty" jsonschema:"在本机按课程号、课名、建议学期、模块路径或课程组名称搜索，空格分隔的词需同时命中。"`
	Page  *int   `json:"page,omitempty" jsonschema:"从 1 开始，每页 15 条。"`
}

type CurriculumGroup struct {
	Name    string `json:"name"`
	Choices int    `json:"choices"`
	Remarks string `json:"remarks,omitempty"`
}

type CurriculumModule struct {
	Path           string            `json:"path"`
	Nature         string            `json:"nature,omitempty"`
	MinimumCredits string            `json:"minimumCredits"`
	Remarks        string            `json:"remarks,omitempty"`
	PlanEntries    int               `json:"planEntries"`
	Groups         []CurriculumGroup `json:"groups,omitempty"`
}

type CurriculumDetail struct {
	Plan         Curriculum         `json:"plan"`
	PlanEntries  int                `json:"planEntries"`
	GroupCount   int                `json:"groupCount"`
	GroupChoices int                `json:"groupChoices"`
	Modules      []CurriculumModule `json:"modules"`
	Note         string             `json:"note"`
}

type CurriculumCourse struct {
	Scope         string `json:"scope"`
	Module        string `json:"module"`
	Nature        string `json:"nature,omitempty"`
	Group         string `json:"group,omitempty"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Credits       string `json:"credits,omitempty"`
	Hours         string `json:"hours,omitempty"`
	SuggestedTerm string `json:"suggestedTerm,omitempty"`
	Remarks       string `json:"remarks,omitempty"`
}

type CurriculumCoursesPage struct {
	Plan     Curriculum         `json:"plan"`
	Scope    string             `json:"scope"`
	Total    int                `json:"total"`
	Page     int                `json:"page"`
	NextPage *int               `json:"nextPage,omitempty"`
	Items    []CurriculumCourse `json:"items"`
	Note     string             `json:"note"`
}

// Column order matters: a table redesign must not silently interchange hours and credits.
func curriculumCells(row *html.Node) []string {
	var cells []string
	if row == nil {
		return nil
	}
	for cell := range row.ChildNodes() {
		if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
			value := shared.PublicField(cell)
			if value == "—" {
				value = ""
			}
			cells = append(cells, value)
		}
	}
	return cells
}

func readCurriculumTable(table *html.Node, module CurriculumModule, group string) ([]CurriculumCourse, error) {
	bad := core.NewFailure(core.ErrResponse)
	columns := curriculumCells(shared.FirstTag(shared.FirstTag(table, "thead"), "tr"))
	if !slices.Equal(columns, []string{"课程代码", "课程名称", "学分", "学时", "建议修读", "备注"}) {
		return nil, bad
	}
	body := shared.FirstTag(table, "tbody")
	if body == nil {
		return nil, bad
	}
	var rows []CurriculumCourse
	for tr := range body.ChildNodes() {
		if tr.Type != html.ElementNode {
			continue
		}
		if tr.Data != "tr" || !shared.HasAttr(tr, "data-course-row") {
			return nil, bad
		}
		cells := curriculumCells(tr)
		if len(cells) != 6 || cells[0] == "" || cells[1] == "" || cells[2] != "" && !curriculumCredits.MatchString(cells[2]) || cells[3] != "" && !curriculumCredits.MatchString(cells[3]) {
			return nil, bad
		}
		scope := "plan"
		if group != "" {
			scope = "group"
		}
		rows = append(rows, CurriculumCourse{Scope: scope, Module: module.Path, Nature: module.Nature, Group: group,
			Code: cells[0], Name: cells[1], Credits: cells[2], Hours: cells[3], SuggestedTerm: cells[4], Remarks: cells[5]})
	}
	return rows, nil
}

func readCurriculumModule(section *html.Node) (CurriculumModule, []CurriculumCourse, error) {
	var m CurriculumModule
	bad := core.NewFailure(core.ErrResponse)
	header := shared.FirstClass(section, "curriculum-module-heading")
	if header == nil {
		return m, nil, bad
	}
	m.Path = shared.PublicField(shared.FirstTag(header, "h2"))
	m.Nature = shared.PublicField(shared.FirstClass(header, "curriculum-nature-badge"))
	credits := shared.FirstClass(header, "curriculum-module-credits")
	m.MinimumCredits = shared.PublicField(shared.FirstTag(credits, "strong"))
	if m.Path == "" || !curriculumCredits.MatchString(m.MinimumCredits) || !strings.Contains(shared.PublicField(credits), "最低") {
		return m, nil, bad
	}
	if parent := shared.PublicField(shared.FirstClass(header, "curriculum-module-path")); parent != "" {
		m.Path = parent + " / " + m.Path
	}
	var courses []CurriculumCourse
	for child := range section.ChildNodes() {
		if child.Type != html.ElementNode {
			continue
		}
		if slices.Contains(strings.Fields(shared.Attr(child, "class")), "curriculum-module-remarks") {
			m.Remarks = strings.TrimSpace(m.Remarks + " " + shared.PublicField(child))
			continue
		}
		// Group-level remarks and candidates belong to this details block, not the entire module.
		group := ""
		if child.Data == "details" {
			group = shared.CleanField(shared.Attr(child, "data-group-name"))
			if group == "" {
				return m, nil, bad
			}
		}
		table := shared.FirstClass(child, "curriculum-table")
		if table == nil && group == "" {
			continue
		}
		var rows []CurriculumCourse
		if table != nil {
			var err error
			rows, err = readCurriculumTable(table, m, group)
			if err != nil {
				return m, nil, err
			}
		}
		courses = append(courses, rows...)
		if group == "" {
			m.PlanEntries += len(rows)
		} else {
			summary := shared.FirstClass(child, "curriculum-group-summary-left")
			if shared.PublicField(shared.FirstTag(summary, "span")) != fmt.Sprintf("%d 门可选课程", len(rows)) {
				return m, nil, bad
			}
			m.Groups = append(m.Groups, CurriculumGroup{Name: group, Choices: len(rows), Remarks: shared.PublicField(shared.FirstClass(child, "curriculum-module-remarks"))})
		}
	}
	return m, courses, nil
}

func (c *Client) curriculumDetail(ctx context.Context, id string) (*CurriculumDetail, []CurriculumCourse, error) {
	if !curriculumID.MatchString(id) {
		return nil, nil, core.NewFailure(core.ErrUsage)
	}
	path := "/jwc/plans/view/" + id + "/"
	doc, err := c.HTML(ctx, "https://mentor.sjtu.edu.cn"+path)
	if err != nil {
		return nil, nil, err
	}
	bad := core.NewFailure(core.ErrResponse)
	matches := false
	for n := range doc.Descendants() {
		if n.Data == "input" && shared.Attr(n, "name") == "next" && shared.Attr(n, "value") == path {
			matches = true
			break
		}
	}
	root := shared.FirstClass(doc, "curriculum-detail")
	if !matches || root == nil {
		return nil, nil, bad
	}
	meta := shared.FirstClass(root, "curriculum-meta")
	metrics := shared.FirstClass(root, "curriculum-metrics")
	main := shared.FirstClass(root, "curriculum-modules")
	if meta == nil || metrics == nil || main == nil {
		return nil, nil, bad
	}
	var info []string
	for n := range meta.ChildNodes() {
		if n.Type == html.ElementNode && n.Data == "span" {
			info = append(info, shared.PublicField(n))
		}
	}
	if len(info) != 3 || !strings.HasPrefix(info[2], "专业代码 ") {
		return nil, nil, bad
	}
	plan := Curriculum{ID: id, URL: curriculumSite + "view/" + id + "/", Major: shared.PublicField(shared.FirstTag(root, "h1")),
		College: info[0], Cohort: strings.TrimSuffix(info[1], "级"), MajorCode: strings.TrimPrefix(info[2], "专业代码 ")}
	stats := map[string]string{}
	for n := range metrics.ChildNodes() {
		if n.Type != html.ElementNode {
			continue
		}
		label := shared.PublicField(shared.FirstTag(n, "span"))
		stats[label] = shared.PublicField(shared.FirstTag(n, "strong"))
	}
	plan.RequiredCredits = stats["要求总学分"]
	if plan.Major == "" || plan.MajorCode == "" || plan.College == "" || !shared.CohortPattern.MatchString(plan.Cohort) || !curriculumCredits.MatchString(plan.RequiredCredits) {
		return nil, nil, bad
	}
	out := &CurriculumDetail{Plan: plan, Note: "各层级学分有包含关系，请结合模块备注核对，不能直接相加。计划条目可能含选修，关联课程组只列候选课。个人毕业要求以学院和本人修读计划为准。"}
	var courses []CurriculumCourse
	for n := range main.Descendants() {
		if n.Type != html.ElementNode || n.Data != "section" || !shared.HasAttr(n, "data-module-name") {
			continue
		}
		m, entries, err := readCurriculumModule(n)
		if err != nil {
			return nil, nil, err
		}
		out.Modules = append(out.Modules, m)
		out.PlanEntries += m.PlanEntries
		out.GroupCount += len(m.Groups)
		out.GroupChoices += len(entries) - m.PlanEntries
		courses = append(courses, entries...)
	}
	if len(out.Modules) == 0 || stats["课程模块"] != strconv.Itoa(len(out.Modules)) || stats["计划课程条目"] != strconv.Itoa(out.PlanEntries) || stats["关联课程组"] != strconv.Itoa(out.GroupCount) {
		return nil, nil, bad
	}
	return out, courses, nil
}

func (p Curriculum) heading() string {
	return fmt.Sprintf("%s级 %s（%s）  %s  要求 %s 学分\n%s", p.Cohort, p.Major, p.MajorCode, p.College, p.RequiredCredits, p.URL)
}

func (c *Client) GetCurriculum(ctx context.Context, q CurriculumQuery) (*CurriculumDetail, string, error) {
	out, _, err := c.curriculumDetail(ctx, q.ID)
	if err != nil {
		return nil, "", err
	}
	lines := []string{out.Plan.heading(), fmt.Sprintf("共 %d 个课程模块，%d 条计划课程，另有 %d 个关联课程组、%d 条候选记录。", len(out.Modules), out.PlanEntries, out.GroupCount, out.GroupChoices), out.Note}
	for _, m := range out.Modules {
		line := fmt.Sprintf("%s  %s  最低 %s 学分  直接列出 %d 条", m.Path, m.Nature, m.MinimumCredits, m.PlanEntries)
		if m.Remarks != "" {
			line += "  " + m.Remarks
		}
		lines = append(lines, line)
		for _, g := range m.Groups {
			lines = append(lines, strings.TrimRight(fmt.Sprintf("  可选课程组  %s  %d 门  %s", g.Name, g.Choices, g.Remarks), " "))
		}
	}
	return out, strings.Join(lines, "\n"), nil
}

func (c *Client) ListCurriculumCourses(ctx context.Context, q CurriculumCoursesQuery) (*CurriculumCoursesPage, string, error) {
	if q.Scope == "" {
		q.Scope = "plan"
	}
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if page < 1 || q.Scope != "plan" && q.Scope != "group" && q.Scope != "all" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Query, page)
	if err != nil {
		return nil, "", err
	}
	detail, rows, err := c.curriculumDetail(ctx, q.ID)
	if err != nil {
		return nil, "", err
	}
	const size = 15
	out := &CurriculumCoursesPage{Plan: detail.Plan, Scope: q.Scope, Items: []CurriculumCourse{}, Page: page,
		Note: "按原计划条目展示，可能有重复课号或资料缺项。计划条目也含选修。课程组仅供选择。建议学期与实际开课可能不同，请结合模块要求和备注核对。"}
	terms := strings.Fields(filter)
	for _, r := range rows {
		if q.Scope != "all" && q.Scope != r.Scope {
			continue
		}
		label := shared.NormalizeSearch(strings.Join([]string{r.Code, r.Name, r.SuggestedTerm, r.Module, r.Group, r.Nature}, " "))
		if slices.ContainsFunc(terms, func(t string) bool { return !strings.Contains(label, t) }) {
			continue
		}
		if out.Total >= (page-1)*size && len(out.Items) < size {
			out.Items = append(out.Items, r)
		}
		out.Total++
	}
	if out.Total > page*size {
		out.NextPage = new(page + 1)
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(r CurriculumCourse) string {
		line := r.Code + "  " + r.Name
		if r.Credits != "" {
			line += "  " + r.Credits + " 学分"
		}
		if r.Hours != "" {
			line += "  " + r.Hours + " 学时"
		}
		if r.SuggestedTerm != "" {
			line += "  建议 " + r.SuggestedTerm
		}
		line += "\n  " + strings.TrimSpace(r.Module+"  "+r.Nature)
		if r.Group != "" {
			line += "  候选课程组 " + r.Group
		}
		if r.Remarks != "" {
			line += "  " + r.Remarks
		}
		return line
	})
	if out.Total > 0 && len(out.Items) == 0 {
		text = "页码超出范围，请查看前面的页码。"
	}
	return out, fmt.Sprintf("%s\n共 %d 条匹配记录  %s\n%s", out.Plan.heading(), out.Total, out.Note, text), nil
}
