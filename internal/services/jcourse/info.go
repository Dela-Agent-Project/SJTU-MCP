package jcourse

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// JCourseTeacherQuery specifies the teacher ID for get_jcourse_teacher.
type JCourseTeacherQuery struct {
	Teacher int `json:"teacher" jsonschema:"选课社区的教师 id，来自 search_jcourse_teachers。"`
}

// GetJCourseTeacher fetches a single teacher's basic profile by community teacher ID.
func (c *Client) GetJCourseTeacher(ctx context.Context, q JCourseTeacherQuery) (*JCourseTeacher, string, error) {
	if q.Teacher <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	teacher, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCourseTeacher, error) {
		body, err := c.jcourseGet(ctx, key, fmt.Sprintf("teacher/%d", q.Teacher), nil)
		if err != nil {
			return nil, err
		}
		var raw rawJCourseTeacher
		if err := json.Unmarshal(body, &raw); err != nil || raw.ID != q.Teacher {
			return nil, core.NewFailure(core.ErrResponse)
		}
		name := shared.CleanField(raw.Name)
		if name == "" {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &JCourseTeacher{
			ID:         raw.ID,
			Name:       name,
			Department: shared.CleanField(raw.Department),
			Title:      shared.CleanField(raw.Title),
		}, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := strings.TrimRight(fmt.Sprintf("%d  %s  %s  %s", teacher.ID, teacher.Name, teacher.Department, teacher.Title), " ")
	return teacher, text, nil
}

// JCourseAnnouncement is a projected community announcement record.
type JCourseAnnouncement struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// JCourseAnnouncements holds community announcements returned by list_jcourse_announcements.
type JCourseAnnouncements struct {
	Items []JCourseAnnouncement `json:"items"`
}

type rawJCourseAnnouncement struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Message   string `json:"message"`
	CreatedAt string `json:"created_at"`
}

// ListJCourseAnnouncements fetches announcements from the course community.
func (c *Client) ListJCourseAnnouncements(ctx context.Context) (*JCourseAnnouncements, string, error) {
	out, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCourseAnnouncements, error) {
		body, err := c.jcourseGet(ctx, key, "announcement/", nil)
		if err != nil {
			return nil, err
		}
		var rawItems []rawJCourseAnnouncement
		if json.Unmarshal(body, &rawItems) != nil || rawItems == nil {
			var page struct {
				Results []rawJCourseAnnouncement `json:"results"`
			}
			if json.Unmarshal(body, &page) != nil || page.Results == nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			rawItems = page.Results
		}
		items := make([]JCourseAnnouncement, 0, len(rawItems))
		for _, r := range rawItems {
			title := shared.CleanField(r.Title)
			content := shared.CleanText(r.Content, 4000)
			if content == "" {
				content = shared.CleanText(r.Message, 4000)
			}
			if r.ID <= 0 || (title == "" && content == "") {
				return nil, core.NewFailure(core.ErrResponse)
			}
			items = append(items, JCourseAnnouncement{
				ID:        r.ID,
				Title:     title,
				Content:   content,
				CreatedAt: shared.CleanField(r.CreatedAt),
			})
		}
		return &JCourseAnnouncements{Items: items}, nil
	})
	if err != nil {
		return nil, "", err
	}
	if len(out.Items) == 0 {
		return out, "选课社区暂无公告。", nil
	}
	blocks := make([]string, 0, len(out.Items))
	for _, item := range out.Items {
		header := fmt.Sprintf("[公告 %d]", item.ID)
		if item.Title != "" {
			header += "  " + item.Title
		}
		if item.CreatedAt != "" {
			header += "  " + shared.LocalTime(item.CreatedAt)
		}
		if item.Content != "" {
			blocks = append(blocks, header+"\n"+item.Content)
		} else {
			blocks = append(blocks, header)
		}
	}
	return out, strings.Join(blocks, "\n\n"), nil
}
