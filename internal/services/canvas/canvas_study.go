package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const canvasCourseGradesNote = "仅反映 Canvas 平台当前汇总数据，部分课程未启用加权或未录入全部成绩，课程总评请以教务网为准。"

type CanvasTodoItem struct {
	Type           string `json:"type,omitempty"`
	CourseID       int    `json:"courseId,omitempty"`
	CourseName     string `json:"courseName,omitempty"`
	Title          string `json:"title,omitempty"`
	AssignmentID   int    `json:"assignmentId,omitempty"`
	AssignmentName string `json:"assignmentName,omitempty"`
	DueAt          string `json:"dueAt,omitempty"`
}

type CanvasTodoList struct {
	Items []CanvasTodoItem `json:"items"`
}

func (c *Client) ListCanvasTodo(ctx context.Context, _ struct{}) (*CanvasTodoList, string, error) {
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasTodoList, error) {
		type rawTodo struct {
			Type       string `json:"type"`
			CourseID   int    `json:"course_id"`
			Context    string `json:"context_name"`
			Title      string `json:"title"`
			Assignment *struct {
				ID    int        `json:"id"`
				Name  string     `json:"name"`
				DueAt *time.Time `json:"due_at"`
			} `json:"assignment"`
		}
		result := &CanvasTodoList{Items: []CanvasTodoItem{}}
		err := walkCanvas(ctx, c, token, "users/self/todo", func(r rawTodo) (bool, error) {
			if r.CourseID < 0 {
				return false, core.NewFailure(core.ErrResponse)
			}
			item := CanvasTodoItem{
				Type:       shared.CleanField(r.Type),
				CourseID:   r.CourseID,
				CourseName: canvasContentText(shared.CleanField(r.Context)),
				Title:      canvasContentText(shared.CleanField(r.Title)),
			}
			if r.Assignment != nil {
				if r.Assignment.ID < 0 {
					return false, core.NewFailure(core.ErrResponse)
				}
				item.AssignmentID = r.Assignment.ID
				item.AssignmentName = canvasContentText(shared.CleanField(r.Assignment.Name))
				item.DueAt = canvasLocalTime(r.Assignment.DueAt)
			}
			result.Items = append(result.Items, item)
			return true, nil
		})
		if err != nil {
			return nil, err
		}
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	if len(out.Items) == 0 {
		return out, "当前没有 Canvas 待办事项。", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Canvas 待办事项（共 %d 项）", len(out.Items))
	for _, it := range out.Items {
		name := it.AssignmentName
		if name == "" {
			name = it.Title
		}
		if name == "" {
			name = "未命名事项"
		}
		course := it.CourseName
		if course == "" && it.CourseID > 0 {
			course = fmt.Sprintf("课程 %d", it.CourseID)
		} else if course != "" && it.CourseID > 0 {
			course = fmt.Sprintf("%s（%d）", course, it.CourseID)
		}
		due := "未设截止时间"
		if it.DueAt != "" {
			due = "截止 " + shared.LocalTime(it.DueAt) + "（上海）"
		}
		parts := []string{name}
		if it.AssignmentID > 0 {
			parts = append(parts, fmt.Sprintf("[作业 %d]", it.AssignmentID))
		}
		if course != "" {
			parts = append(parts, course)
		}
		if it.Type != "" {
			parts = append(parts, it.Type)
		}
		parts = append(parts, due)
		b.WriteString("\n" + strings.Join(parts, "  "))
	}
	return out, b.String(), nil
}

type CanvasCourseGradesQuery struct {
	Course int `json:"course" jsonschema:"Canvas 课程编号。"`
}

type CanvasCourseGrades struct {
	CourseID     int      `json:"courseId"`
	CurrentScore *float64 `json:"currentScore,omitempty"`
	FinalScore   *float64 `json:"finalScore,omitempty"`
	CurrentGrade string   `json:"currentGrade,omitempty"`
	FinalGrade   string   `json:"finalGrade,omitempty"`
	Note         string   `json:"note"`
}

func (c *Client) GetCanvasCourseGrades(ctx context.Context, q CanvasCourseGradesQuery) (*CanvasCourseGrades, string, error) {
	if q.Course <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasCourseGrades, error) {
		target, _ := url.Parse(fmt.Sprintf("%scourses/%d/enrollments", canvasAPI, q.Course))
		target.RawQuery = url.Values{"user_id": {"self"}, "type[]": {"StudentEnrollment"}}.Encode()
		body, _, err := c.canvasGet(ctx, token, target)
		if err != nil {
			return nil, err
		}
		// Never decode unposted_* grade fields.
		type rawGrades struct {
			CurrentScore *float64 `json:"current_score"`
			FinalScore   *float64 `json:"final_score"`
			CurrentGrade string   `json:"current_grade"`
			FinalGrade   string   `json:"final_grade"`
		}
		var enrollments []struct {
			Type   string     `json:"type"`
			Grades *rawGrades `json:"grades"`
		}
		if err := json.Unmarshal(body, &enrollments); err != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		for _, en := range enrollments {
			if (en.Type == "" || en.Type == "StudentEnrollment") && en.Grades != nil {
				return &CanvasCourseGrades{
					CourseID:     q.Course,
					CurrentScore: en.Grades.CurrentScore,
					FinalScore:   en.Grades.FinalScore,
					CurrentGrade: shared.CleanField(en.Grades.CurrentGrade),
					FinalGrade:   shared.CleanField(en.Grades.FinalGrade),
					Note:         canvasCourseGradesNote,
				}, nil
			}
		}
		return nil, core.NewFailure(core.ErrNotFound)
	})
	if err != nil {
		return nil, "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "课程 %d  Canvas 汇总成绩", out.CourseID)
	hasValue := false
	if out.CurrentScore != nil || out.CurrentGrade != "" {
		hasValue = true
		b.WriteString("\n当前成绩：" + formatCanvasGrade(out.CurrentScore, out.CurrentGrade))
	}
	if out.FinalScore != nil || out.FinalGrade != "" {
		hasValue = true
		b.WriteString("\n最终成绩：" + formatCanvasGrade(out.FinalScore, out.FinalGrade))
	}
	if !hasValue {
		b.WriteString("\n暂无已公布的汇总成绩。")
	}
	b.WriteString("\n" + out.Note)
	return out, b.String(), nil
}

func formatCanvasGrade(score *float64, grade string) string {
	var parts []string
	if score != nil {
		parts = append(parts, strconv.FormatFloat(*score, 'f', -1, 64))
	}
	if grade != "" {
		parts = append(parts, grade)
	}
	return strings.Join(parts, " / ")
}
