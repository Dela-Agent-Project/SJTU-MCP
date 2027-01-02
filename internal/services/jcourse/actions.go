package jcourse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

type TeacherQuery struct {
	Teacher int `json:"teacher"`
}

func (c *Client) Teacher(ctx context.Context, q TeacherQuery) (*JCourseTeacher, string, error) {
	if q.Teacher <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return account.Result(core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCourseTeacher, error) {
		b, e := c.jcourseGet(ctx, key, fmt.Sprintf("teacher/%d", q.Teacher), nil)
		if e != nil {
			return nil, e
		}
		var t JCourseTeacher
		if json.Unmarshal(b, &t) != nil || t.ID != q.Teacher {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &t, nil
	}))
}

type Announcement struct {
	ID      int    `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Message string `json:"message,omitempty"`
}

type Bulletin struct {
	Items []Announcement `json:"items"`
}

func (c *Client) Announcements(ctx context.Context, q struct{}) (*Bulletin, string, error) {
	return account.Result(core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*Bulletin, error) {
		b, e := c.jcourseGet(ctx, key, "announcement/", nil)
		if e != nil {
			return nil, e
		}
		var items []Announcement
		if json.Unmarshal(b, &items) != nil {
			var page struct{ Results []Announcement }
			if json.Unmarshal(b, &page) != nil || page.Results == nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			items = page.Results
		}
		return &Bulletin{items}, nil
	}))
}

type Change struct {
	Action     string `json:"action" jsonschema:"set_notification、create_review、update_review、delete_review、vote、add_enrollment 或 delete_enrollment。"`
	Course     int    `json:"course,omitempty"`
	Review     int    `json:"review,omitempty"`
	Enrollment int    `json:"enrollment,omitempty"`
	Level      *int   `json:"level,omitempty" jsonschema:"0 普通，1 关注，2 忽略。"`
	Vote       *int   `json:"vote,omitempty" jsonschema:"1 赞同，0 取消，-1 反对。"`
	Rating     int    `json:"rating,omitempty" jsonschema:"星级 1–5。"`
	Content    string `json:"content,omitempty"`
	Semester   string `json:"semester,omitempty"`
	Score      string `json:"score,omitempty"`
}

func (q Change) request() (string, string, map[string]any, error) {
	invalid := core.NewFailure(core.ErrUsage)
	body := map[string]any{}
	switch q.Action {
	case "set_notification":
		if q.Course > 0 && q.Level != nil && *q.Level >= 0 && *q.Level <= 2 {
			return "POST", fmt.Sprintf("course/%d/notification", q.Course), map[string]any{"level": *q.Level}, nil
		}
	case "vote":
		if q.Review > 0 && q.Vote != nil && *q.Vote >= -1 && *q.Vote <= 1 {
			return "POST", fmt.Sprintf("review/%d/vote", q.Review), map[string]any{"vote_type": *q.Vote}, nil
		}
	case "add_enrollment":
		if q.Course > 0 && strings.TrimSpace(q.Semester) != "" {
			return "POST", fmt.Sprintf("course/%d/enrollment", q.Course), map[string]any{"semester": q.Semester}, nil
		}
	case "delete_enrollment":
		if q.Enrollment > 0 {
			return "DELETE", fmt.Sprintf("course/enrollment/%d", q.Enrollment), nil, nil
		}
	case "delete_review":
		if q.Review > 0 {
			return "DELETE", fmt.Sprintf("review/%d", q.Review), nil, nil
		}
	case "create_review", "update_review":
		if q.Rating < 1 || q.Rating > 5 || strings.TrimSpace(q.Content) == "" {
			break
		}
		body["rating"] = q.Rating
		body["content"] = q.Content
		if q.Semester != "" {
			body["semester"] = q.Semester
		}
		if q.Score != "" {
			body["score"] = q.Score
		}
		if q.Action == "create_review" && q.Course > 0 {
			body["course_id"] = q.Course
			return "POST", "review/", body, nil
		}
		if q.Action == "update_review" && q.Review > 0 {
			return "PUT", fmt.Sprintf("review/%d", q.Review), body, nil
		}
	}
	return "", "", nil, invalid
}

func (c *Client) Write(ctx context.Context, q Change) (*account.Receipt, string, error) {
	method, path, data, e := q.request()
	if e != nil {
		return nil, "", e
	}
	return account.Result(core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, id string) (*account.Receipt, error) {
		me, e := c.currentUserID(ctx, key)
		if e != nil {
			return nil, e
		}
		if e = c.Store.Approve(ctx, core.ServiceJCourse, id, fmt.Sprintf("选课社区 · 账号 %d · 点评公开，删除不可恢复，选课记录仅影响社区", me), q); e != nil {
			return nil, e
		}
		var body bytes.Buffer
		if data != nil {
			if e = json.NewEncoder(&body).Encode(data); e != nil {
				return nil, e
			}
		}
		e = c.Request(ctx, method, jcourseOrigin+"/api/"+path, map[string]string{"Authorization": "Bearer " + key, "Content-Type": "application/json"}, &body, nil)
		return &account.Receipt{Action: q.Action}, e
	}))
}
