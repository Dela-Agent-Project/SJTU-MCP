package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type CanvasQuiz struct {
	ID              int    `json:"id"`
	Title           string `json:"title"`
	Kind            string `json:"kind"`
	QuestionCount   *int   `json:"questionCount,omitempty"`
	TimeLimit       *int   `json:"timeLimitMinutes,omitempty"`
	AllowedAttempts *int   `json:"allowedAttempts,omitempty"`
	UnlockAt        string `json:"unlockAt,omitempty"`
	DueAt           string `json:"dueAt,omitempty"`
	LockAt          string `json:"lockAt,omitempty"`
	Locked          *bool  `json:"lockedForUser,omitempty"`
	Published       *bool  `json:"published,omitempty"`
	URL             string `json:"url"`
}

func (c *Client) ListCanvasQuizzes(ctx context.Context, q CanvasCourseQuery) (CanvasPage[CanvasQuiz], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasQuiz]{}, "", core.NewFailure(core.ErrUsage)
	}
	// The list may also contain access codes, descriptions and signed
	// URLs. Do not decode those fields or request submissions/questions.
	type quiz struct {
		ID        int        `json:"id"`
		Title     string     `json:"title"`
		Kind      string     `json:"quiz_type"`
		Questions *int       `json:"question_count"`
		Minutes   *int       `json:"time_limit"`
		Attempts  *int       `json:"allowed_attempts"`
		Unlock    *time.Time `json:"unlock_at"`
		Due       *time.Time `json:"due_at"`
		Lock      *time.Time `json:"lock_at"`
		Locked    *bool      `json:"locked_for_user"`
		Published *bool      `json:"published"`
	}
	local := func(stamp *time.Time) string {
		if stamp == nil {
			return ""
		}
		return stamp.In(shanghaiLoc).Format(time.RFC3339)
	}
	path := fmt.Sprintf("courses/%d/quizzes", q.Course)
	page, err := canvasFetchPage(ctx, c, path, CanvasListQuery(q), func(r quiz) (CanvasQuiz, bool) {
		item := CanvasQuiz{ID: r.ID, Title: canvasContentText(CleanField(r.Title)), Kind: "测验",
			QuestionCount: r.Questions, TimeLimit: r.Minutes, AllowedAttempts: r.Attempts,
			UnlockAt: local(r.Unlock), DueAt: local(r.Due), LockAt: local(r.Lock), Locked: r.Locked, Published: r.Published,
			URL: fmt.Sprintf("%s/%s/%d", canvasOrigin, path, r.ID)}
		switch r.Kind {
		case "assignment":
			item.Kind = "计分测验"
		case "practice_quiz":
			item.Kind = "练习测验"
		case "graded_survey":
			item.Kind = "计分调查"
		case "survey":
			item.Kind = "调查"
		}
		return item, item.ID > 0 && item.Title != "" && (r.Questions == nil || *r.Questions >= 0) && (r.Minutes == nil || *r.Minutes >= 0) && (r.Attempts == nil || *r.Attempts >= -1)
	}, func(it CanvasQuiz, needle string) bool { return canvasTextMatches(it.Title, needle) })
	if core.IsFailureCode(err, core.ErrNotFound) {
		return CanvasPage[CanvasQuiz]{}, "", &core.Failure{Code: core.ErrNotFound, Message: "未找到该课程的测验列表。请核对课程编号，也可查看课程作业或章节中的测验入口。"}
	}
	if err != nil {
		return CanvasPage[CanvasQuiz]{}, "", err
	}
	text := FormatRows(page.Items, page.NextPage, func(it CanvasQuiz) string {
		parts := []string{it.Kind + " · " + it.Title}
		if it.Published != nil && !*it.Published {
			parts = append(parts, "未发布")
		}
		if it.Locked != nil && *it.Locked {
			parts = append(parts, "对本人锁定")
		}
		if it.QuestionCount != nil {
			parts = append(parts, fmt.Sprintf("%d 题", *it.QuestionCount))
		}
		if it.TimeLimit != nil && *it.TimeLimit > 0 {
			parts = append(parts, fmt.Sprintf("限时 %d 分钟", *it.TimeLimit))
		}
		if it.AllowedAttempts != nil {
			if *it.AllowedAttempts == -1 {
				parts = append(parts, "不限尝试次数")
			} else {
				parts = append(parts, fmt.Sprintf("设定 %d 次", *it.AllowedAttempts))
			}
		}
		if it.UnlockAt != "" {
			parts = append(parts, "开放 "+LocalTime(it.UnlockAt))
		}
		if it.DueAt != "" {
			parts = append(parts, "截止 "+LocalTime(it.DueAt))
		} else {
			parts = append(parts, "未提供截止时间")
		}
		if it.LockAt != "" {
			parts = append(parts, "关闭 "+LocalTime(it.LockAt))
		}
		return strings.Join(parts, "  ") + "\n" + it.URL
	})
	return page, text + "\n时间按上海时区显示。尝试次数是测验设置，个人剩余次数、额外时长及新版测验请核对课程页。", nil
}
