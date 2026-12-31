package services

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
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
	if q.Cohort != "all" && !cohortPattern.MatchString(q.Cohort) || utf8.RuneCountInString(q.Query) > 100 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if page < 1 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, err := ValidatePage(page)
	if err != nil {
		return nil, "", err
	}
	if q.Query != "" {
		q.Query, err = ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
	}
	params := url.Values{"grade": {q.Cohort}, "keyword": {q.Query}, "page": {strconv.Itoa(page)}}
	doc, err := c.publicHTML(ctx, curriculumSite+"?"+params.Encode())
	if err != nil {
		return nil, "", err
	}

	bad := core.NewFailure(core.ErrResponse)
	out := &CurriculaPage{Cohort: q.Cohort, Page: page, Items: []Curriculum{}, URL: curriculumSite,
		Note: "公开目录含尚未分流的专业，不含微专业。这里只列主修计划，实际毕业要求请核对学院通知和个人培养计划。"}
	card := firstClass(doc, "curriculum-results-card")
	if card == nil {
		return nil, "", bad
	}
	heading := firstClass(card, "curriculum-results-heading")
	count, ok := strings.CutSuffix(publicField(firstTag(heading, "span")), " 个计划")
	total, err := strconv.Atoi(count)
	if !ok || err != nil || total < 0 || total > 10000*curriculaPageSize {
		return nil, "", bad
	}
	out.Total = total
	// A search can be silently reset by the site. Verify both filters before returning results.
	var keywordOK, cohortOK bool
	for n := range doc.Descendants() {
		if n.Data == "input" && attr(n, "id") == "plan-keyword" && hasAttr(n, "value") && attr(n, "value") == q.Query {
			keywordOK = true
		}
		if n.Data == "option" && n.Parent != nil && attr(n.Parent, "id") == "plan-grade" && hasAttr(n, "selected") && attr(n, "value") == q.Cohort {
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
		if !strings.Contains(publicField(firstClass(card, "curriculum-empty")), "没有找到符合条件的培养计划") || firstClass(card, "curriculum-plan-row") != nil {
			return nil, "", bad
		}
	} else {
		table := firstClass(card, "curriculum-plan-list")
		if table == nil {
			return nil, "", bad
		}
		seen := map[string]bool{}
		for tr := range table.Descendants() {
			if tr.Type != html.ElementNode || tr.Data != "tr" || tr.Parent.Data != "tbody" {
				continue
			}
			id, ok := strings.CutPrefix(attr(tr, "id"), "plan-")
			a := firstTag(tr, "a")
			if !ok || !curriculumID.MatchString(id) || seen[id] || a == nil {
				return nil, "", bad
			}
			path, _, _ := strings.Cut(attr(a, "href"), "?")
			if path != "/jwc/plans/view/"+id+"/" {
				return nil, "", bad
			}
			seen[id] = true
			item := Curriculum{
				ID: id, URL: curriculumSite + "view/" + id + "/",
				Major:           publicField(firstClass(a, "curriculum-plan-title")),
				MajorCode:       publicField(firstClass(tr, "curriculum-code-chip")),
				College:         publicField(firstClass(tr, "curriculum-plan-college")),
				Cohort:          strings.TrimSuffix(publicField(firstClass(tr, "curriculum-grade-chip")), "级"),
				RequiredCredits: publicField(firstTag(firstClass(tr, "curriculum-plan-credits"), "strong")),
			}
			if item.Major == "" || item.College == "" || item.MajorCode == "" || !cohortPattern.MatchString(item.Cohort) || q.Cohort != "all" && item.Cohort != q.Cohort || !curriculumCredits.MatchString(item.RequiredCredits) {
				return nil, "", bad
			}
			out.Items = append(out.Items, item)
		}
		if len(out.Items) != min(curriculaPageSize, total-curriculaPageSize*(page-1)) {
			return nil, "", bad
		}
	}
	if total > curriculaPageSize {
		nav := firstClass(card, "curriculum-pagination")
		if nav == nil {
			return nil, "", bad
		}
		var current string
		for n := range nav.Descendants() {
			if attr(n, "aria-current") == "page" {
				current = publicField(n)
			}
		}
		if current != strconv.Itoa(page) {
			return nil, "", core.NewFailure(core.ErrPagination)
		}
		if page*curriculaPageSize < total {
			out.NextPage = new(page + 1)
		}
	}
	text := FormatRows(out.Items, out.NextPage, func(it Curriculum) string {
		return fmt.Sprintf("%s级  %s（%s）  %s  要求 %s 学分\n%s  %s", it.Cohort, it.Major, it.MajorCode, it.College, it.RequiredCredits, it.ID, it.URL)
	})
	return out, fmt.Sprintf("共 %d 个主修培养计划  %s\n%s", out.Total, out.Note, text), nil
}
