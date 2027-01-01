package curriculum

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const minorsAPI = curriculumSite + "api/minors/"

var minorCode = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}$`)

type MinorsQuery struct {
	Cohort string `json:"cohort,omitempty" jsonschema:"四位适用年级。省略时取学校当前公布的最新辅修年级。"`
	Query  string `json:"query,omitempty" jsonschema:"本机筛选辅修名称或代码，例如计算机、法学。"`
}

type Minor struct {
	Code string `json:"code"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type Minors struct {
	AvailableCohorts []string `json:"availableCohorts"`
	Cohort           string   `json:"cohort"`
	Items            []Minor  `json:"items"`
	Note             string   `json:"note"`
	URL              string   `json:"url"`
}

func minorURL(year, code string) string {
	return curriculumSite + "minors/" + code + "/?grade=" + year
}

func (c *Client) ListMinors(ctx context.Context, q MinorsQuery) (*Minors, string, error) {
	if q.Cohort != "" && !shared.CohortPattern.MatchString(q.Cohort) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	_, filter, err := shared.PageFilter(q.Query, 1)
	if err != nil {
		return nil, "", err
	}
	bad := core.NewFailure(core.ErrResponse)
	body, err := c.GetJSON(ctx, minorsAPI+"available_grades/", "")
	if err != nil {
		return nil, "", err
	}
	var data struct {
		Grades []string `json:"grades"`
	}
	if json.Unmarshal(body, &data) != nil || len(data.Grades) == 0 || len(data.Grades) > 100 {
		return nil, "", bad
	}
	slices.Sort(data.Grades)
	slices.Reverse(data.Grades)
	for i, year := range data.Grades {
		if !shared.CohortPattern.MatchString(year) || i > 0 && year == data.Grades[i-1] {
			return nil, "", bad
		}
	}
	if q.Cohort == "" {
		q.Cohort = data.Grades[0]
	}
	out := &Minors{AvailableCohorts: data.Grades, Cohort: q.Cohort, Items: []Minor{}, Note: "辅修目录按适用年级展示。同一专业的代码可能随年级变化。报名资格与开放名额请核对当年教务处通知。", URL: curriculumSite + "#curriculum-minors"}
	years := "可查年级  " + strings.Join(data.Grades, "、")
	if !slices.Contains(data.Grades, q.Cohort) {
		out.Note = "辅修目录尚未列出 " + q.Cohort + " 级。"
		return out, out.Note + "\n" + years + "\n" + out.URL, nil
	}
	body, err = c.GetJSON(ctx, minorsAPI+"grade/"+q.Cohort+"/", "")
	if err != nil {
		return nil, "", err
	}
	var list struct {
		Grade string  `json:"grade"`
		Items []Minor `json:"minors"`
	}
	if json.Unmarshal(body, &list) != nil || list.Grade != q.Cohort || list.Items == nil || len(list.Items) > 200 {
		return nil, "", bad
	}
	seen := map[string]bool{}
	for _, item := range list.Items {
		item.Name = shared.CleanField(item.Name)
		if !minorCode.MatchString(item.Code) || item.Name == "" || seen[item.Code] {
			return nil, "", bad
		}
		seen[item.Code] = true
		if !strings.Contains(shared.NormalizeSearch(item.Code+" "+item.Name), filter) {
			continue
		}
		item.URL = minorURL(q.Cohort, item.Code)
		out.Items = append(out.Items, item)
	}
	out.URL = curriculumSite + "?minor_grade=" + q.Cohort + "#curriculum-minors"
	text := shared.FormatRows(out.Items, nil, func(m Minor) string { return m.Code + "  " + m.Name + "  " + m.URL })
	return out, fmt.Sprintf("%s级  共 %d 条匹配记录  %s\n%s\n%s\n%s", out.Cohort, len(out.Items), out.Note, years, text, out.URL), nil
}

type MinorQuery struct {
	Cohort string `json:"cohort" jsonschema:"list_sjtu_minors 返回的适用年级，必须与代码同时提供。"`
	Code   string `json:"code" jsonschema:"该年级目录中的辅修代码，保留前导零，如 FX008。"`
}

type MinorCourse struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Credits string `json:"credits,omitempty"`
	Nature  string `json:"nature,omitempty"`
}

type MinorGroup struct {
	Name        string        `json:"name"`
	Requirement string        `json:"requirement,omitempty"`
	Courses     []MinorCourse `json:"courses"`
}

type MinorCurriculum struct {
	Cohort string       `json:"cohort"`
	Minor  Minor        `json:"minor"`
	Groups []MinorGroup `json:"groups"`
	Note   string       `json:"note"`
}

func (c *Client) GetMinorCurriculum(ctx context.Context, q MinorQuery) (*MinorCurriculum, string, error) {
	if !shared.CohortPattern.MatchString(q.Cohort) || !minorCode.MatchString(q.Code) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	target := minorURL(q.Cohort, q.Code)
	doc, err := c.HTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	bad := core.NewFailure(core.ErrResponse)
	title := shared.PublicField(shared.FirstClass(doc, "mpd-title"))
	name, yearMatches := strings.CutPrefix(title, q.Cohort+"级 ")
	name, codeMatches := strings.CutSuffix(name, " 辅修培养计划（"+q.Code+"）")
	if !yearMatches || !codeMatches || name == "" {
		return nil, "", bad
	}
	table := shared.FirstClass(doc, "mpd-table")
	columns := curriculumCells(shared.FirstTag(shared.FirstTag(table, "thead"), "tr"))
	rows := shared.FirstTag(table, "tbody")
	if rows == nil || !slices.Equal(columns, []string{"课程代码", "课程名称", "学分", "课程性质"}) {
		return nil, "", bad
	}
	// Reject a split table instead of reporting only its first block of courses.
	for node := range table.Descendants() {
		if node.Type == html.ElementNode && node.Data == "tbody" && node != rows {
			return nil, "", bad
		}
	}
	out := &MinorCurriculum{Cohort: q.Cohort, Minor: Minor{Code: q.Code, Name: name, URL: target}, Note: "按校方原分组列出要求，限选课需结合所在组要求。课程和学分请核对本人适用年级与学院通知。"}
	lines := []string{title, out.Note, target}
	for tr := range rows.ChildNodes() {
		if tr.Type != html.ElementNode {
			continue
		}
		if tr.Data != "tr" {
			return nil, "", bad
		}
		if slices.Contains(strings.Fields(shared.Attr(tr, "class")), "mpd-group-title") {
			label := shared.PublicField(shared.FirstClass(tr, "mpd-group-name"))
			if label == "" {
				return nil, "", bad
			}
			req := shared.PublicField(shared.FirstClass(tr, "mpd-group-req"))
			out.Groups = append(out.Groups, MinorGroup{Name: label, Requirement: req, Courses: []MinorCourse{}})
			lines = append(lines, strings.TrimSpace(label+"  "+req))
			continue
		}
		cells := curriculumCells(tr)
		if len(out.Groups) == 0 || len(cells) != 4 || cells[0] == "" || cells[1] == "" || cells[2] != "" && !curriculumCredits.MatchString(cells[2]) {
			return nil, "", bad
		}
		group := &out.Groups[len(out.Groups)-1]
		group.Courses = append(group.Courses, MinorCourse{Code: cells[0], Name: cells[1], Credits: cells[2], Nature: cells[3]})
		if cells[2] != "" {
			cells[2] += " 学分"
		}
		lines = append(lines, "  "+strings.TrimSpace(strings.Join(cells, "  ")))
	}
	if len(out.Groups) == 0 {
		return nil, "", bad
	}
	for _, group := range out.Groups {
		if len(group.Courses) == 0 {
			return nil, "", bad
		}
	}
	return out, strings.Join(lines, "\n"), nil
}
