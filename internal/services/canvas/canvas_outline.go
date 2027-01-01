package canvas

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CanvasOutlineQuery struct {
	Course int `json:"course" jsonschema:"Canvas 课程编号，由 list_canvas_courses 返回。"`
}

type CanvasSyllabus struct {
	CourseID int    `json:"courseId"`
	Name     string `json:"name"`
	Body     string `json:"body"`
	URL      string `json:"url"`
}

func (c *Client) CanvasSyllabus(ctx context.Context, q CanvasOutlineQuery) (*CanvasSyllabus, string, error) {
	if q.Course <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasSyllabus, error) {
		row, err := c.canvasCourse(ctx, token, q.Course, true)
		if err != nil {
			return nil, err
		}
		item := &CanvasSyllabus{CourseID: row.ID, Name: canvasContentText(shared.CleanField(row.Name)),
			Body: canvasPlainText(row.Syllabus, 12000), URL: fmt.Sprintf("%s/courses/%d/assignments/syllabus", canvasOrigin, q.Course)}
		if item.Body == "" {
			item.Body = "Canvas 未返回可提取的大纲文字。可查看原页、课程文件或公告。"
		}
		return item, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, out.Name + "\n" + out.Body + "\n图片与附件请看课程原页。\n" + out.URL, nil
}

type CanvasAssignmentGrade struct {
	ID       int      `json:"assignmentId"`
	Name     string   `json:"name"`
	Grade    string   `json:"grade,omitempty"`
	Score    *float64 `json:"score,omitempty"`
	Points   *float64 `json:"pointsPossible,omitempty"`
	PostedAt string   `json:"postedAt"`
	Matches  *bool    `json:"matchesCurrentSubmission,omitempty"`
	URL      string   `json:"url"`
}

// Both grade queries verify the submission owner and release time under one login.
// The assignment and deadline tools never decode the score.
type rawCanvasGrade struct {
	UserID       int        `json:"user_id"`
	AssignmentID int        `json:"assignment_id"`
	Score        *float64   `json:"score"`
	Grade        string     `json:"grade"`
	PostedAt     *time.Time `json:"posted_at"`
	Matches      *bool      `json:"grade_matches_current_submission"`
}

func (g rawCanvasGrade) posted(now time.Time) bool {
	return g.PostedAt != nil && !g.PostedAt.IsZero() && !g.PostedAt.After(now)
}

func (c *Client) ListCanvasAssignmentGrades(ctx context.Context, q CanvasCourseQuery) (CanvasPage[CanvasAssignmentGrade], string, error) {
	page, needle, err := shared.PageFilter(q.Query, q.Page)
	limit, limitErr := shared.ValidateLimit(q.Limit, 15, 50)
	if q.Course <= 0 || err != nil || limitErr != nil {
		return CanvasPage[CanvasAssignmentGrade]{}, "", core.NewFailure(core.ErrUsage)
	}
	type assignment struct {
		ID         int      `json:"id"`
		CourseID   int      `json:"course_id"`
		Name       string   `json:"name"`
		Points     *float64 `json:"points_possible"`
		Published  bool     `json:"published"`
		Submission *struct {
			rawCanvasGrade
			Excused bool `json:"excused"`
		} `json:"submission"`
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (CanvasPage[CanvasAssignmentGrade], error) {
		p := CanvasPage[CanvasAssignmentGrade]{Items: []CanvasAssignmentGrade{}}
		self, err := c.canvasSelfID(ctx, token)
		if err != nil {
			return p, err
		}
		now := c.Time()
		path := fmt.Sprintf("courses/%d/assignments", q.Course)
		toSkip := (page - 1) * limit
		err = walkCanvas(ctx, c, token, path+"?include[]=submission", func(a assignment) (bool, error) {
			if a.ID < 1 || a.CourseID != q.Course {
				return false, core.NewFailure(core.ErrResponse)
			}
			s := a.Submission
			// The assignment can still be muted for classmates. Only the
			// signed-in student's posting date describes their release.
			if !a.Published || s == nil || s.Excused || !s.posted(now) {
				return true, nil
			}
			if s.UserID != self || s.AssignmentID != a.ID {
				return false, core.NewFailure(core.ErrResponse)
			}
			name, grade := canvasContentText(shared.CleanField(a.Name)), canvasContentText(shared.CleanField(s.Grade))
			if name == "" {
				return false, core.NewFailure(core.ErrResponse)
			}
			if s.Score == nil && grade == "" || !canvasTextMatches(name, needle) {
				return true, nil
			}
			if toSkip > 0 {
				toSkip--
				return true, nil
			}
			if len(p.Items) == limit {
				p.NextPage = new(page + 1)
				return false, nil
			}
			p.Items = append(p.Items, CanvasAssignmentGrade{ID: a.ID, Name: name, Grade: grade, Score: s.Score, Points: a.Points,
				PostedAt: s.PostedAt.In(shared.Shanghai).Format(time.RFC3339), Matches: s.Matches, URL: fmt.Sprintf("%s/%s/%d", canvasOrigin, path, a.ID)})
			return true, nil
		})
		return p, err
	})
	if err != nil {
		return CanvasPage[CanvasAssignmentGrade]{}, "", err
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(it CanvasAssignmentGrade) string {
		parts := []string{it.Name}
		if it.Score != nil {
			parts = append(parts, fmt.Sprintf("得分 %g", *it.Score))
		}
		if it.Points != nil {
			parts = append(parts, fmt.Sprintf("满分 %g", *it.Points))
		}
		if it.Grade != "" && (it.Score == nil || it.Grade != fmt.Sprint(*it.Score)) {
			parts = append(parts, "平台标记 "+it.Grade)
		}
		if it.Matches != nil && !*it.Matches {
			parts = append(parts, "对应之前的提交")
		}
		return strings.Join(parts, "  ") + "\n公布于 " + shared.LocalTime(it.PostedAt) + "（上海）  " + it.URL
	})
	return out, text + "\n只列 Canvas 标为已向本人公布的作业评分。未列出不代表零分，课程总评请查教务网。", nil
}

type CanvasAssignmentGroup struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	Weight      *float64 `json:"weightPercent,omitempty"`
	DropLowest  int      `json:"dropLowest,omitempty"`
	DropHighest int      `json:"dropHighest,omitempty"`
	NeverDrop   []int    `json:"neverDropAssignmentIds,omitempty"`
}

type CanvasAssignmentGroups struct {
	CourseID int                     `json:"courseId"`
	Weighted *bool                   `json:"weighted,omitempty"`
	Items    []CanvasAssignmentGroup `json:"items"`
	Note     string                  `json:"note"`
	URL      string                  `json:"url"`
}

func (c *Client) CanvasAssignmentGroups(ctx context.Context, q CanvasOutlineQuery) (*CanvasAssignmentGroups, string, error) {
	if q.Course <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	type group struct {
		ID     int      `json:"id"`
		Name   string   `json:"name"`
		Weight *float64 `json:"group_weight"`
		Rules  struct {
			Lowest     int   `json:"drop_lowest"`
			Highest    int   `json:"drop_highest"`
			Exceptions []int `json:"never_drop"`
		} `json:"rules"`
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasAssignmentGroups, error) {
		course, err := c.canvasCourse(ctx, token, q.Course, false)
		if err != nil {
			return nil, err
		}
		p := &CanvasAssignmentGroups{CourseID: course.ID, Weighted: course.Weighted, Items: []CanvasAssignmentGroup{}, URL: fmt.Sprintf("%s/courses/%d/assignments", canvasOrigin, q.Course)}
		switch {
		case p.Weighted == nil:
			p.Note = "Canvas 未明确课程是否启用分组加权，已省略权重。"
		case *p.Weighted:
			p.Note = "Canvas 已启用分组加权，百分比为平台配置值。"
		default:
			p.Note = "Canvas 未启用分组加权，已省略权重。"
		}
		p.Note += " 分组及舍弃规则只反映平台设置，最终考核办法请核对课程大纲。"
		seen := map[int]bool{}
		err = walkCanvas(ctx, c, token, fmt.Sprintf("courses/%d/assignment_groups", q.Course), func(g group) (bool, error) {
			item := CanvasAssignmentGroup{ID: g.ID, Name: canvasContentText(shared.CleanField(g.Name)), DropLowest: g.Rules.Lowest, DropHighest: g.Rules.Highest, NeverDrop: g.Rules.Exceptions}
			if g.ID <= 0 || seen[g.ID] || item.Name == "" || item.DropLowest < 0 || item.DropHighest < 0 || len(seen) >= 1000 || len(item.NeverDrop) > 1000 {
				return false, core.NewFailure(core.ErrResponse)
			}
			for _, id := range item.NeverDrop {
				if id <= 0 {
					return false, core.NewFailure(core.ErrResponse)
				}
			}
			seen[g.ID] = true
			// Canvas can retain numeric weights on an unweighted course.
			if p.Weighted != nil && *p.Weighted {
				item.Weight = g.Weight
			}
			p.Items = append(p.Items, item)
			return true, nil
		})
		if err != nil {
			return nil, err
		}
		return p, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := shared.FormatRows(out.Items, nil, func(it CanvasAssignmentGroup) string {
		parts := []string{fmt.Sprintf("%s  [分组 %d]", it.Name, it.ID)}
		if it.Weight != nil {
			parts = append(parts, fmt.Sprintf("权重 %g%%", *it.Weight))
		} else if out.Weighted != nil && *out.Weighted {
			parts = append(parts, "未提供权重")
		}
		if it.DropLowest > 0 {
			parts = append(parts, fmt.Sprintf("舍弃最低 %d 项", it.DropLowest))
		}
		if it.DropHighest > 0 {
			parts = append(parts, fmt.Sprintf("舍弃最高 %d 项", it.DropHighest))
		}
		if len(it.NeverDrop) > 0 {
			parts = append(parts, fmt.Sprintf("始终保留作业 %v", it.NeverDrop))
		}
		return strings.Join(parts, "  ")
	})
	return out, out.Note + "\n" + text + "\n" + out.URL, nil
}
