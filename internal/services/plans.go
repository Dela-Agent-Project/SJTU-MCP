package services

import (
	"archive/zip"
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type StudyProgressQuery struct {
	Module *int `json:"module,omitempty" jsonschema:"先不传以列出修业模块，再传返回的模块序号查看课程。"`
}

func (c *Client) StudyProgress(ctx context.Context, q StudyProgressQuery) (map[string]any, error) {
	const path = "/xjyj/xsxyqk_ckXsXyxxHtmlView.html?gnmkdm=N551225"
	if q.Module != nil && *q.Module < 1 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	return c.withTeaching(ctx, func(s teachingSession) (map[string]any, error) {
		f, err := s.form(path)
		if err != nil {
			return nil, err
		}
		student := f.values["xh_id"]
		if student == "" {
			return nil, teachingError(core.ErrDenied, "无法读取本人的修业信息，请检查校园登录和修业查询权限。")
		}
		form := url.Values{"xh_id": {student}}
		g, err := s.grid(path+"&doType=query", path, form, "hdxf", "xfyqjd_id")
		if err != nil {
			return nil, err
		}
		modules := make([]map[string]any, len(g.Items))
		for i, row := range g.Items {
			var labels []string
			for _, key := range []string{"level2", "level3", "level4", "level5"} {
				if v := PlainTextHTML(row.text(key), 300); v != "" {
					labels = append(labels, v)
				}
			}
			module := map[string]any{"module": i + 1, "path": labels, "requiredCredits": nil, "earnedCredits": CleanField(row.text("hdxf"))}
			if row.has("yqzdxf") {
				module["requiredCredits"] = CleanField(row.text("yqzdxf"))
			}
			modules[i] = module
		}
		if q.Module == nil {
			return map[string]any{"modules": modules}, nil
		}
		if *q.Module > len(modules) {
			return nil, teachingError(core.ErrNotFound, "修业模块不存在，请先查询模块列表。")
		}
		idx := *q.Module - 1
		form.Set("xfyqjd_id", g.Items[idx].text("xfyqjd_id"))
		courses, err := s.grid("/xjyj/xsxyqk_ckDynamicGridData.html?doType=query&gnmkdm=N551225", path, form, "kcmc")
		if err != nil {
			return nil, err
		}
		items := courses.project(map[string]string{"kch": "courseCode", "kcmc": "courseName", "xf": "credits", "jyxdxnmc": "recommendedYear", "jyxdxqmc": "recommendedTerm"})
		states := map[string]string{"1": "在修", "2": "未过", "3": "未修", "4": "已修", "5": "校内被替代课程", "6": "校内替代课程", "7": "校内课程替节点", "8": "校外课程替代/校外课程替代节点", "9": "校内被认定课"}
		for i, r := range courses.Items {
			code := r.text("xdzt")
			if code != "" {
				label := states[code]
				if label == "" {
					label = "状态码 " + CleanField(code)
				}
				items[i]["status"] = label
			}
		}
		modules[idx]["courses"] = items
		return modules[idx], nil
	})
}

const (
	trainingPath = "/jxzxjhgl/pyjhkcxxcx_cxPyjhkcxxIndex.html?gnmkdm=N153521"
	programsPath = "/jxzxjhgl/jxzxjhck_cxJxzxjhckIndex.html?doType=query&gnmkdm=N153540"
)

var cohortPattern = regexp.MustCompile(`^\d{4}$`)

type ProgramQuery struct {
	Cohort string `json:"cohort" jsonschema:"入学年份，如 2024。"`
	Major  string `json:"major,omitempty" jsonschema:"专业名称，匹配多项时从 majorChoices 选择完整名称。"`
	Page   *int   `json:"page,omitempty" jsonschema:"方案或计划列表页码，默认 1。"`
}

type TrainingPlanQuery struct {
	ProgramQuery
	Course   string `json:"course,omitempty" jsonschema:"课程名称或代码，与专业至少提供一个。"`
	Semester string `json:"semester,omitempty" jsonschema:"建议修读学期，如 2025-2026-2，与入学年份独立。"`
}

type DownloadPlanQuery struct {
	ProgramQuery
	ProgramID string `json:"programId" jsonschema:"program_plans 返回的 programId。沿用相同入学年份、专业和页码。"`
}

// Prefer an exact name; if it is ambiguous, return only the public names.
func resolveChoice(choices url.Values, name string) (string, []string) {
	var exact, partial []string
	var exactID, partialID string
	for id, labels := range choices {
		if id == "" {
			continue
		}
		for _, label := range labels {
			if label == name {
				exact, exactID = append(exact, CleanField(label)), id
			} else if strings.Contains(label, name) {
				partial, partialID = append(partial, CleanField(label)), id
			}
		}
	}
	if len(exact) == 1 {
		return exactID, nil
	}
	if len(exact) > 0 {
		partial = exact
	} else if len(partial) == 1 {
		return partialID, nil
	}
	sort.Strings(partial)
	if partial == nil {
		partial = []string{}
	}
	return "", partial
}

func (q ProgramQuery) validate() error {
	if !cohortPattern.MatchString(q.Cohort) || !validFilters(q.Major) || !validTeachingPage(q.Page) {
		return core.NewFailure(core.ErrUsage)
	}
	return nil
}

func (s teachingSession) programForm(q ProgramQuery, menu string) (url.Values, []string, error) {
	form := url.Values{"njdm_id": {q.Cohort}}
	if q.Major != "" {
		rows, err := s.lookup("/xtgl/comm_cxZydmList.html?gnmkdm=" + menu + "&njdm_id=" + q.Cohort)
		if err != nil {
			return nil, nil, err
		}
		choices := url.Values{}
		for _, r := range rows {
			if !r.has("zyh_id", "zymc") {
				return nil, nil, core.NewFailure(core.ErrInvalidData)
			}
			choices.Add(r.text("zyh_id"), r.text("zymc"))
		}
		id, labels := resolveChoice(choices, strings.TrimSpace(q.Major))
		if labels != nil {
			return nil, labels, nil
		}
		form.Set("zyh_id", id)
	}
	return form, nil, nil
}

func (c *Client) TrainingPlan(ctx context.Context, q TrainingPlanQuery) (map[string]any, error) {
	if q.Course == "" && q.Major == "" {
		return nil, teachingError(core.ErrUsage, "请提供专业名称 major 或课程名称、代码 course。")
	}
	if q.validate() != nil || !validFilters(q.Course) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	var term url.Values
	if q.Semester != "" {
		var err error
		term, err = semesterForm(q.Semester)
		if err != nil {
			return nil, err
		}
	}
	return c.withTeaching(ctx, func(s teachingSession) (map[string]any, error) {
		form, choices, err := s.programForm(q.ProgramQuery, "N153521")
		if err != nil {
			return nil, err
		}
		if choices != nil {
			return map[string]any{"cohort": q.Cohort, "majorChoices": choices}, nil
		}
		if q.Course != "" {
			form.Set("kch", strings.TrimSpace(q.Course))
		}
		if term != nil {
			form.Set("jyxdxnm", term.Get("xnm"))
			form.Set("jyxdxqm", term.Get("xqm"))
		}
		g, err := s.page(trainingPath+"&doType=query", trainingPath, form, q.Page, "njdm_id", "kch", "kcmc")
		if err != nil {
			return nil, err
		}
		return g.result(g.project(map[string]string{
			"njdm_id": "cohort", "jgmc": "school", "zymc": "major", "zyfxmc": "direction", "kch": "courseCode", "kcmc": "courseName",
			"xf": "credits", "zxs": "hours", "kclbmc": "category", "kcxzmc": "nature", "xfyqjdmc": "module", "zyhxkcbj": "core",
			"jyxdxnm": "recommendedYear", "jyxdxqm": "recommendedTerm", "yyxdxnxqmc": "allowedTerms", "kkbmmc": "department",
		})), nil
	})
}

func (s teachingSession) programs(q ProgramQuery) (teachingGrid, []string, error) {
	form, choices, err := s.programForm(q, "N153540")
	if err != nil || choices != nil {
		return teachingGrid{}, choices, err
	}
	g, err := s.page(programsPath, "", form, q.Page, "jxzxjhxx_id", "njdm", "zymc")
	return g, nil, err
}

func (c *Client) ProgramPlans(ctx context.Context, q ProgramQuery) (map[string]any, error) {
	if err := q.validate(); err != nil {
		return nil, err
	}
	return c.withTeaching(ctx, func(s teachingSession) (map[string]any, error) {
		g, choices, err := s.programs(q)
		if err != nil {
			return nil, err
		}
		if choices != nil {
			return map[string]any{"cohort": q.Cohort, "majorChoices": choices}, nil
		}
		items := g.project(map[string]string{"jxzxjhxx_id": "programId", "njdm": "cohort", "zymc": "major", "zyh": "majorCode",
			"xqmc": "campus", "xz": "duration", "zdxf": "minimumCredits", "kcs": "courseCount"})
		for i, r := range g.Items {
			if r.has("fjsclj", "fjm") {
				items[i]["attachment"] = sanitizeAttachmentName(r.text("fjm"), "培养方案")
			}
		}
		return g.result(items), nil
	})
}

func planExtension(data []byte) string {
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return ".pdf"
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return ""
	}
	doc, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	var contentTypes, document bool
	for _, f := range doc.File {
		switch strings.ToLower(f.Name) {
		case "[content_types].xml":
			contentTypes = true
		case "word/document.xml":
			document = true
		case "word/vbaproject.bin":
			return ""
		}
	}
	if contentTypes && document {
		return ".docx"
	}
	return ""
}

func (c *Client) DownloadPlan(ctx context.Context, q DownloadPlanQuery) (map[string]any, error) {
	if q.validate() != nil || q.ProgramID == "" || !validFilters(q.ProgramID) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	var filename string
	data, err := core.WithTeachingSession(ctx, c.Store, func(jar *core.CookieJar) ([]byte, error) {
		s := teachingSession{ctx, c.httpClient(), jar}
		g, choices, err := s.programs(q.ProgramQuery)
		if err != nil {
			return nil, err
		}
		if choices != nil {
			return nil, teachingError(core.ErrUsage, "请先用 program_plans 确认专业全名。")
		}
		for _, r := range g.Items {
			if r.text("jxzxjhxx_id") != q.ProgramID || r.text("njdm") != q.Cohort || !r.has("fjsclj", "fjm") {
				continue
			}
			filename = sanitizeAttachmentName(r.text("fjm"), "培养方案")
			return core.TeachingDownload(ctx, s.client, jar, programsPath, url.Values{"fjm": {r.text("fjm")}, "fjsclj": {r.text("fjsclj")}})
		}
		return nil, teachingError(core.ErrNotFound, "本页没有找到该方案附件，请核对专业、入学年份和页码。")
	})
	if err != nil {
		return nil, err
	}
	ext := planExtension(data)
	if ext == "" {
		return nil, teachingError(core.ErrInvalidData, "教务网未返回有效的 PDF 或 DOCX 文件。")
	}
	dir, err := c.Store.DownloadDir()
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	stem := strings.TrimSuffix(filename, filepath.Ext(filename))
	if stem == "" || len(stem) > 210 {
		stem = "培养方案"
	}
	name := localAttachmentFilename(stem + ext)
	pending, err := os.CreateTemp(dir, ".plan-*.part")
	if err != nil {
		return nil, core.NewFailure(core.ErrDownload)
	}
	defer os.Remove(pending.Name())
	_, writeErr := pending.Write(data)
	closeErr := pending.Close()
	if writeErr != nil || closeErr != nil {
		return nil, core.NewFailure(core.ErrDownload)
	}
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	path := filepath.Join(dir, name)
	if err := os.Link(pending.Name(), path); err != nil {
		return nil, core.NewFailure(core.ErrDownload)
	}
	return map[string]any{"path": path, "name": name, "bytes": len(data)}, nil
}

type EquivalenceQuery struct {
	Course string `json:"course" jsonschema:"课程名称或代码。"`
	Page   *int   `json:"page,omitempty" jsonschema:"页码，默认 1。"`
}

func (c *Client) CourseEquivalences(ctx context.Context, q EquivalenceQuery) (map[string]any, error) {
	course, err := ValidateKeyword(q.Course)
	if err != nil {
		return nil, err
	}
	return c.withTeaching(ctx, func(s teachingSession) (map[string]any, error) {
		g, err := s.page("/kcthgl/kcthxxwh_cxKcthjbxxIndex.html?doType=query&gnmkdm=N151505", "", url.Values{"kch": {course}}, q.Page,
			"thkch", "thkcmc", "tkkch", "tkkcmc", "tybj")
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, len(g.Items))
		for i, r := range g.Items {
			items[i] = map[string]any{
				"left":     r.project(map[string]string{"thkch": "courseCode", "thkcmc": "courseName", "thxf": "credits"}),
				"relation": CleanField(r.text("ccgx")),
				"right":    r.project(map[string]string{"tkkch": "courseCode", "tkkcmc": "courseName", "tkxf": "credits"}),
				"enabled":  r.text("tybj") == "0",
			}
		}
		return g.result(items), nil
	})
}
