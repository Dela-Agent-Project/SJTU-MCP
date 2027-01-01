package teaching

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var (
	teacherPrefix     = regexp.MustCompile(`\w+\|`)
	staffNumber       = regexp.MustCompile(`\(\w+\)`)
	syllabusIDPattern = regexp.MustCompile(`^[\w-]{1,100}$`)
)

type OfferingsQuery struct {
	TeachingTermQuery
	Course           string `json:"course,omitempty" jsonschema:"课程名或课程代码。"`
	Department       string `json:"department,omitempty" jsonschema:"开课院系，匹配多项时从 departmentChoices 选择完整名称。"`
	Cohort           string `json:"cohort,omitempty" jsonschema:"四位入学年份。"`
	ClassName        string `json:"className,omitempty" jsonschema:"教学班名称。"`
	GeneralEducation *bool  `json:"generalEducation,omitempty" jsonschema:"true 仅查通识课，false 排除通识课，省略不限。"`
}

func (c *Client) Offerings(ctx context.Context, q OfferingsQuery) (map[string]any, error) {
	const referer = "/design/viewFunc_cxDesignFuncPageIndex.html?gnmkdm=N2199113&layout=default"
	const path = "/design/funcData_cxFuncDataList.html?func_widget_guid=8B04B7BBB49C4455E0530200A8C06482&gnmkdm=N2199113"
	semester, form, err := c.term(q.Semester)
	if err != nil {
		return nil, err
	}
	if !validTeachingPage(q.Page) || !validFilters(q.Course, q.Department, q.ClassName) || q.Cohort != "" && !shared.CohortPattern.MatchString(q.Cohort) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	if q.Course != "" {
		form.Set("kcdm", strings.TrimSpace(q.Course))
	}
	if q.ClassName != "" {
		form.Set("jxbmc", strings.TrimSpace(q.ClassName))
	}
	if q.Cohort != "" {
		form.Set("nj", q.Cohort)
	}
	if q.GeneralEducation != nil {
		value := "否"
		if *q.GeneralEducation {
			value = "是"
		}
		form.Set("sftsk", value)
	}
	return withTeaching(ctx, c, "offerings", false, func(s teachingSession) (map[string]any, error) {
		if q.Department != "" {
			f, err := s.form(referer)
			if err != nil {
				return nil, err
			}
			if f.options["kkbm_id"] == nil {
				return nil, core.NewFailure(core.ErrInvalidData)
			}
			id, choices := resolveChoice(f.options["kkbm_id"], strings.TrimSpace(q.Department))
			if choices != nil {
				return map[string]any{"semester": semester, "departmentChoices": choices}, nil
			}
			form.Set("kkbm_id", id)
		}
		g, err := s.page(path, referer, form, q.Page, "kcdm", "kcmc")
		if err != nil {
			return nil, err
		}
		items := g.project(map[string]string{
			"kcdm": "courseCode", "kcmc": "courseName", "jxbmc": "className", "kkbm": "department", "js": "classroom",
			"xkrs": "enrolled", "xf": "credits", "xs": "hours", "skyy": "language", "sftsk": "generalEducation",
			"kzmc": "module", "nj": "cohort", "xkbz": "note",
		})
		for i, r := range g.Items {
			if r.has("rkjs") {
				items[i]["teacher"] = shared.CleanField(teacherPrefix.ReplaceAllString(r.text("rkjs"), ""))
			}
			if r.has("kcap") {
				items[i]["schedule"] = shared.PlainTextHTML(r.text("kcap"), 2000)
			}
		}
		out := g.result(items)
		out["semester"] = semester
		return out, nil
	})
}

type SyllabiQuery struct {
	TeachingTermQuery
	Course string `json:"course" jsonschema:"课程名或课程代码。"`
}

func (c *Client) Syllabi(ctx context.Context, q SyllabiQuery) (map[string]any, error) {
	course, err := shared.ValidateKeyword(q.Course)
	if err != nil {
		return nil, err
	}
	semester, form, err := c.term(q.Semester)
	if err != nil {
		return nil, err
	}
	form.Set("kch", course)
	return withTeaching(ctx, c, "syllabi", false, func(s teachingSession) (map[string]any, error) {
		g, err := s.page("/kckgl/kcdgwh_cxKcdgwhIndex.html?doType=query&gnmkdm=N151029", "", form, q.Page, "kcdg_id", "kch", "kcmc")
		if err != nil {
			return nil, err
		}
		items := g.project(map[string]string{"kcdg_id": "syllabusId", "kch": "courseCode", "kcmc": "courseName", "kkbmmc": "department", "xf": "credits", "zxs": "hours", "kclxmc": "type"})
		for i, r := range g.Items {
			if !syllabusIDPattern.MatchString(r.text("kcdg_id")) {
				return nil, core.NewFailure(core.ErrInvalidData)
			}
			if r.has("kcfzrmc") {
				items[i]["coordinator"] = shared.CleanField(staffNumber.ReplaceAllString(r.text("kcfzrmc"), ""))
			}
		}
		out := g.result(items)
		out["semester"] = semester
		return out, nil
	})
}

type SyllabusQuery struct {
	SyllabusID string `json:"syllabusId" jsonschema:"syllabi 返回的大纲编号。"`
}

func (c *Client) Syllabus(ctx context.Context, q SyllabusQuery) (map[string]any, error) {
	if !syllabusIDPattern.MatchString(q.SyllabusID) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	return withTeaching(ctx, c, "syllabus", false, func(s teachingSession) (map[string]any, error) {
		path := "/kckgl/kcdgwh_ckKcdgxx.html?gnmkdm=N151029&kcdg_id=" + q.SyllabusID
		f, err := s.form(path)
		if err != nil {
			return nil, err
		}
		fields := f.values
		if fields["kch_id"] == "" || fields["xnm"] == "" || fields["xqm"] == "" || fields["kcmc_cx"] == "" {
			return nil, shared.Failure(core.ErrNotFound, "未找到教学大纲，请重新查询该学期的大纲列表。")
		}
		params := url.Values{"gnmkdm": {"N151029"}, "model.kch_id": {fields["kch_id"]}, "model.xnm": {fields["xnm"]}, "model.xqm": {fields["xqm"]}}
		const base = "/kckgl/kcdgwh_cx"
		chapters, err := s.grid(base+"Jxnrjdxx.html?doType=query&"+params.Encode(), path, url.Values{})
		if err != nil {
			return nil, err
		}
		params.Set("model.lyFlag", fields["lyFlag"])
		books, err := s.grid(base+"Jckcxx.html?"+params.Encode(), path, url.Values{}, "jcmc")
		if err != nil {
			return nil, err
		}
		items := chapters.project(map[string]string{"xs": "hours"})
		for i, row := range chapters.Items {
			for key, field := range map[string]string{"zj": "chapter", "jxnr": "content", "jxfs": "method", "kcrrd": "focus", "dykcmb": "objectives"} {
				if row.has(key) {
					items[i][field] = shared.PlainTextHTML(row.text(key), 4000)
				}
			}
		}
		return map[string]any{
			"syllabusId": q.SyllabusID, "courseCode": shared.CleanField(fields["kch"]), "courseName": shared.CleanField(fields["kcmc_cx"]),
			"credits": shared.CleanField(fields["xf"]), "hours": shared.CleanField(fields["zxs"]),
			"coordinator": shared.CleanField(staffNumber.ReplaceAllString(fields["kcfzrmc"], "")),
			"language":    shared.CleanField(fields["kcsyfwhskyymc"]), "prerequisites": shared.CleanField(fields["xxkcmc"]), "followUp": shared.CleanField(fields["hxkcmc"]),
			"introduction": shared.PlainTextHTML(fields["zwkcjj"], 8000), "introductionEn": shared.PlainTextHTML(fields["ywkcjj"], 8000),
			"objectives": shared.PlainTextHTML(fields["kcmb"], 4000), "assessment": shared.PlainTextHTML(fields["khfs"], 4000),
			"chapters": items, "textbooks": books.project(map[string]string{"jcmc": "title", "jczz": "authors", "cbs": "publisher", "cbrq": "publicationDate"}),
		}, nil
	})
}

type TeachingProgressQuery struct {
	TeachingTermQuery
	CourseCode string `json:"courseCode" jsonschema:"课程代码，如从 offerings 查询到的 courseCode。"`
	Teacher    string `json:"teacher,omitempty" jsonschema:"任课教师姓名。"`
	ClassName  string `json:"className,omitempty" jsonschema:"教学班名称。"`
	Week       *int   `json:"week,omitempty" jsonschema:"教学周，范围 1 至 30。"`
}

func (c *Client) TeachingProgress(ctx context.Context, q TeachingProgressQuery) (map[string]any, error) {
	semester, form, err := c.term(q.Semester)
	if err != nil {
		return nil, err
	}
	if q.CourseCode == "" || !validFilters(q.CourseCode, q.Teacher, q.ClassName) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	form.Set("kch", strings.TrimSpace(q.CourseCode))
	form.Set("jsxm", strings.TrimSpace(q.Teacher))
	form.Set("jxbmc", strings.TrimSpace(q.ClassName))
	form.Set("zc", "")
	if q.Week != nil {
		if *q.Week < 1 || *q.Week > 30 {
			return nil, core.NewFailure(core.ErrWrongWeek)
		}
		form.Set("zc", strconv.Itoa(*q.Week))
	}
	return withTeaching(ctx, c, "teaching_progress", false, func(s teachingSession) (map[string]any, error) {
		g, err := s.page("/jxjcgl/jxjcwh_cxJxjdcxdcIndex.html?doType=query&gnmkdm=N155325", "", form, q.Page, "kch", "kcmc")
		if err != nil {
			return nil, err
		}
		out := g.result(g.project(map[string]string{"kch": "courseCode", "kcmc": "courseName", "jxbmc": "className",
			"xsmc": "hourType", "skxzmc": "instruction", "xiaoqmc": "campus", "xf": "credits", "zhxs": "hours", "kcxzmc": "nature", "rlztmc": "status"}))
		out["semester"] = semester
		return out, nil
	})
}
