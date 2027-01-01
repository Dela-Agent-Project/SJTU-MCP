package teaching

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func (g teachingGrid) grades() (map[string]any, error) {
	items := g.project(map[string]string{
		"kch": "courseCode", "kcmc": "courseName", "jxbmc": "className", "cj": "score", "bfzcj": "percent",
		"xf": "credits", "jd": "gradePoint", "kcxzmc": "nature", "kclbmc": "category", "ksxz": "examType",
		"cjxzmc": "gradeType", "khfsmc": "assessment", "jsxm": "teacher", "kkbmmc": "department",
	})
	for i, row := range g.Items {
		year, err := strconv.Atoi(row.text("xnm"))
		term := map[string]int{"3": 1, "12": 2, "16": 3}[row.text("xqm")]
		if err != nil || year < 1000 || year > 9998 || term == 0 || !row.has("kch", "kcmc", "cj") {
			return nil, core.NewFailure(core.ErrInvalidData)
		}
		items[i]["semester"] = fmt.Sprintf("%d-%d-%d", year, year+1, term)
	}
	return g.result(items), nil
}

func (c *Client) Grades(ctx context.Context, q TeachingTermQuery) (map[string]any, error) {
	form := url.Values{"xnm": {""}, "xqm": {""}}
	if q.Semester != "" {
		var err error
		form, err = semesterForm(q.Semester)
		if err != nil {
			return nil, err
		}
	}
	return withTeaching(ctx, c, "grades", false, func(s teachingSession) (map[string]any, error) {
		g, err := s.page("/cjcx/cjcx_cxXsgrcj.html?doType=query&gnmkdm=N305005", "", form, q.Page)
		if err != nil {
			return nil, err
		}
		return g.grades()
	})
}

type GradeDetailsQuery struct {
	Semester      string `json:"semester" jsonschema:"学期，如 2025-2026-1。"`
	CourseCode    string `json:"courseCode,omitempty" jsonschema:"课程代码。不填时只列出有成绩明细的课程。"`
	ClassName     string `json:"className,omitempty" jsonschema:"同一课程有多个教学班时，传回列表中的教学班名。"`
	Page          *int   `json:"page,omitempty" jsonschema:"课程列表页码，从 1 开始。"`
	ComponentPage *int   `json:"componentPage,omitempty" jsonschema:"分项成绩页码，从 1 开始。"`
}

func (c *Client) GradeDetails(ctx context.Context, q GradeDetailsQuery) (map[string]any, error) {
	form, err := semesterForm(q.Semester)
	if err != nil {
		return nil, err
	}
	if q.CourseCode == "" && (q.ClassName != "" || q.ComponentPage != nil) {
		return nil, shared.Failure(core.ErrUsage, "查询教学班或分项成绩时请指定 courseCode。")
	}
	if !validFilters(q.CourseCode, q.ClassName) || !validTeachingPage(q.ComponentPage) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	return withTeaching(ctx, c, "grade_details", false, func(s teachingSession) (map[string]any, error) {
		g, err := s.page("/cjcx/cjcx_cxXsKcList.html?gnmkdm=N305007", "", form, q.Page, "kch", "kcmc", "jxb_id")
		if err != nil {
			return nil, err
		}
		courses := g.project(map[string]string{"kch": "courseCode", "kcmc": "courseName", "jxbmc": "className", "xf": "credits", "zpcj": "totalScore"})
		if q.CourseCode == "" {
			result := g.result(courses)
			result["semester"] = q.Semester
			return result, nil
		}
		index := -1
		for i, r := range g.Items {
			if r.text("kch") != strings.TrimSpace(q.CourseCode) || q.ClassName != "" && r.text("jxbmc") != strings.TrimSpace(q.ClassName) {
				continue
			}
			if index != -1 {
				return nil, shared.Failure(core.ErrUsage, "同一课程有多个教学班，请传入列表中的 className。")
			}
			index = i
		}
		if index < 0 {
			return nil, shared.Failure(core.ErrNotFound, "本页未找到课程，请核对课程代码、教学班和课程列表页码。")
		}
		form.Set("jxb_id", g.Items[index].text("jxb_id"))
		parts, err := s.page("/cjcx/cjcx_cxXsXmcjList.html?gnmkdm=N305007", "", form, q.ComponentPage, "xmblmc")
		if err != nil {
			return nil, err
		}
		return map[string]any{"semester": q.Semester, "course": courses[index],
			"components": parts.result(parts.project(map[string]string{"xmblmc": "name", "xmcj": "score"}))}, nil
	})
}

const gpaPath = "/cjpmtj/gpapmtj_cxGpaxjfcxIndex.html?gnmkdm=N309131"

type GPAQuery struct {
	StartSemester string `json:"startSemester" jsonschema:"起始学期（含），如 2024-2025-1。"`
	EndSemester   string `json:"endSemester" jsonschema:"结束学期（含），如 2025-2026-2。"`
	Scope         string `json:"scope,omitempty" jsonschema:"core 统计核心课程，all 统计全部课程。默认遵循学校设置。"`
	Detail        string `json:"detail,omitempty" jsonschema:"counted 列出参与统计的课程，all 列出全部课程。默认只看汇总。"`
	Page          *int   `json:"page,omitempty" jsonschema:"明细页码，从 1 开始。"`
}

func statisticsTerm(term string) (string, error) {
	form, err := semesterForm(term)
	if err != nil {
		return "", err
	}
	code := form.Get("xqm")
	if len(code) == 1 {
		code = "0" + code
	}
	return form.Get("xnm") + code, nil
}

// The school's defaults include excluded courses, retakes, and grading policies.
func (s teachingSession) statisticsForm(from, to, scope string) (url.Values, error) {
	f, err := s.form(gpaPath + "&layout=default")
	if err != nil {
		return nil, err
	}
	if _, ok := f.values["btn_tj"]; !ok || !f.options["qsXnxq"].Has(from) || !f.options["zzXnxq"].Has(to) {
		return nil, shared.Failure(core.ErrUsage, "教务网未开放该统计区间，请核对起止学期。")
	}
	defaults, err := s.lookup("/cjgl/common_cxGnzdxxList.html?gnmkdm=N309130")
	if err != nil {
		return nil, err
	}
	selected := map[string][]string{}
	for _, r := range defaults {
		if !r.has("zdm", "szzlx") {
			return nil, core.NewFailure(core.ErrInvalidData)
		}
		name, value := r.text("zdm"), r.text("szz")
		if value == "" {
			continue
		}
		switch r.text("szzlx") {
		case "3", "4":
			selected[name] = strings.Split(value, ",")
		case "5":
			if _, ok := f.values[name+"_id"]; ok {
				f.values[name+"_id"] = value
			}
		default:
			if _, ok := f.values[name]; ok {
				f.values[name] = value
			}
		}
	}
	checked := url.Values{}
	for _, node := range f.inputs {
		name, v := shared.Attr(node, "name"), shared.Attr(node, "value")
		if shared.HasAttr(node, "checked") || slices.Contains(selected[name], v) {
			checked.Add(name, v)
		}
	}
	values := f.values
	params := url.Values{
		"qsXnxq": {from}, "zzXnxq": {to}, "tjgx": {strings.Join(checked["tjgx"], ",")},
		"sspjfblws": {values["cjblws"]}, "pjjdblws": {values["jdblws"]},
		"kch_ids": {values["tjqckc_id"]}, "bcjkc_id": {values["bcjkc_id"]}, "bcjkz_id": {values["bcjkz_id"]},
		"cjkz_id": {values["cjkz_id"]}, "cjxzm": {strings.Join(checked["cjxzm"], ",")},
		"tjfw": {values["tjfw"]}, "kcfw": {values["cjcx"]},
	}
	if scope != "" {
		params.Set("kcfw", map[string]string{"core": "hxkc", "all": "qbkc"}[scope])
	}
	var adjustments string
	if checked.Has("bkalsfj") {
		adjustments += "bk"
	}
	if checked.Has("cxalsfj") {
		adjustments += "cx"
	}
	params.Set("alsfj", adjustments)
	for _, key := range []string{"bjpjf", "bjjd"} {
		value := strings.Join(checked[key], ",")
		if value == "" {
			value = "wbz"
		}
		params.Set(key, value)
	}
	for _, key := range checked["atjc"] {
		// The form encodes each student-status filter as a yes/no pair.
		switch key {
		case "1":
			params.Set("xjzt", "1")
		case "2":
			params.Set("xjzt", "0")
		case "3":
			params.Set("zczt", "1")
		case "4":
			params.Set("zczt", "0")
		case "5":
			params.Set("sfzx", "1")
		case "6":
			params.Set("sfzx", "0")
		}
	}
	if params.Get("sspjfblws") == "" || params.Get("pjjdblws") == "" || params.Get("cjxzm") == "" || params.Get("tjfw") != "njzy" ||
		(params.Get("kcfw") != "hxkc" && params.Get("kcfw") != "qbkc") {
		return nil, shared.Failure(core.ErrInvalidData, "无法确认学校的 GPA 统计规则，请到教务网核对。")
	}
	return params, nil
}

func (c *Client) GPA(ctx context.Context, q GPAQuery) (map[string]any, error) {
	from, err := statisticsTerm(q.StartSemester)
	if err != nil {
		return nil, err
	}
	to, err := statisticsTerm(q.EndSemester)
	if err != nil {
		return nil, err
	}
	if from > to {
		return nil, shared.Failure(core.ErrUsage, "起始学期不能晚于结束学期。")
	}
	if !slices.Contains([]string{"", "all", "core"}, q.Scope) || !slices.Contains([]string{"", "all", "counted"}, q.Detail) || !validTeachingPage(q.Page) {
		return nil, shared.Failure(core.ErrUsage, "请核对统计范围 scope（core 或 all）、明细 detail（counted 或 all）和页码 page（从 1 开始）。")
	}
	return withTeaching(ctx, c, "gpa", false, func(s teachingSession) (map[string]any, error) {
		params, err := s.statisticsForm(from, to, q.Scope)
		if err != nil {
			return nil, err
		}
		raw, err := core.TeachingPost(ctx, s.client, s.jar, "/cjpmtj/gpapmtj_tjGpapmtj.html?gnmkdm=N309131", gpaPath, params)
		if err != nil {
			return nil, err
		}
		var message string
		if json.Unmarshal(raw, &message) != nil || message != "统计成功！" {
			return nil, shared.Failure(core.ErrInvalidData, "教务网未确认统计成功，请到 GPA / 学积分查询页核对。")
		}
		summary, err := s.page(gpaPath+"&doType=query", gpaPath, params, nil, "tj_id", "kcfw", "ms")
		if err != nil {
			return nil, err
		}
		want := map[string]string{"hxkc": "核心课程", "qbkc": "全部课程"}[params.Get("kcfw")]
		if len(summary.Items) != 1 || *summary.Total != 1 || summary.Items[0].text("kcfw") != want {
			return nil, shared.Failure(core.ErrInvalidData, "教务网未返回所选范围的个人统计结果。")
		}
		row := summary.Items[0]
		result := row.project(map[string]string{"kcfw": "scope", "gpa": "gpa", "gpapm": "gpaRank", "xjf": "academicScore", "xjfpm": "academicScoreRank",
			"ms": "courses", "bjgms": "failedCourses", "zxf": "totalCredits", "hdxf": "earnedCredits", "bjgxf": "failedCredits", "tgl": "passRate"})
		result["startSemester"], result["endSemester"], result["rankingGroup"] = q.StartSemester, q.EndSemester, "同年级同专业"
		if q.Detail != "" {
			path := map[string]string{"counted": "cxTjmxView", "all": "cxAllCjxx"}[q.Detail]
			g, err := s.page("/cjpmtj/gpapmtj_"+path+".html?doType=query&gnmkdm=N309131", gpaPath, url.Values{"tj_id": {row.text("tj_id")}}, q.Page)
			if err != nil {
				return nil, err
			}
			records, err := g.grades()
			if err != nil {
				return nil, err
			}
			result["detail"], result["records"] = q.Detail, records
		}
		return result, nil
	})
}
