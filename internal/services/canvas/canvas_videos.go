package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CanvasVideosQuery struct {
	Course int    `json:"course" jsonschema:"list_canvas_courses 返回的课程编号。"`
	Date   string `json:"date,omitempty" jsonschema:"按开课日期筛选，YYYY-MM-DD，上海时间。"`
	Page   int    `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit  int    `json:"limit,omitempty" jsonschema:"每页 1 至 50 节，默认 20 节。"`
}

type CanvasVideo struct {
	ID        int    `json:"recordingId"`
	Subject   string `json:"subject,omitempty"`
	BeginTime string `json:"beginTime,omitempty"`
	EndTime   string `json:"endTime,omitempty"`
	Teacher   string `json:"teacher,omitempty"`
	Classroom string `json:"classroom,omitempty"`
	Week      int    `json:"week,omitempty"`
}

type CanvasVideosPage struct {
	CourseID        int           `json:"courseId"`
	CourseName      string        `json:"courseName,omitempty"`
	TeachingClassID int           `json:"teachingClassId,omitempty"`
	Total           int           `json:"total"`
	Page            int           `json:"page"`
	NextPage        *int          `json:"nextPage,omitempty"`
	Note            string        `json:"note,omitempty"`
	Items           []CanvasVideo `json:"items"`
}

var videoLink = regexp.MustCompile(`(?i)(?:https?:)?//[^\s<>"，。]+`)

func videoText(raw string, limit int) string {
	return shared.CleanText(videoLink.ReplaceAllString(canvasPlainText(raw, limit), "[链接已省略]"), limit)
}

// The platform sends teacher names either as one string or a list.
type teacherNames string

func (names *teacherNames) UnmarshalJSON(raw []byte) error {
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		var one string
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		list = []string{one}
	}
	*names = teacherNames(videoText(strings.Join(list, "、"), 500))
	return nil
}

type rawRecording struct {
	ID            int          `json:"id"`
	CourID        int          `json:"courId"`
	CourseID      int          `json:"courseId"`
	Subject       string       `json:"subjName"`
	Begin         string       `json:"courBeginTime"`
	End           string       `json:"courEndTime"`
	Teachers      teacherNames `json:"teacNames"`
	ClassTeachers teacherNames `json:"teclTeacNames"`
	Room          string       `json:"clroName"`
	Week          int          `json:"week"`
	WeekNumber    int          `json:"weekNumber"`
}

func (r rawRecording) video() CanvasVideo {
	id := r.ID
	if id <= 0 {
		id = r.CourID
	}
	if id <= 0 {
		id = r.CourseID
	}
	if r.Teachers == "" {
		r.Teachers = r.ClassTeachers
	}
	if r.Week <= 0 {
		r.Week = r.WeekNumber
	}
	return CanvasVideo{ID: id, Subject: videoText(r.Subject, 500), BeginTime: videoTime(r.Begin), EndTime: videoTime(r.End), Teacher: string(r.Teachers), Classroom: videoText(r.Room, 100), Week: r.Week}
}

func videoTime(raw string) string {
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.In(shared.Shanghai).Format(time.DateTime)
	}
	return videoText(raw, 64)
}

// Fetch the course's recording IDs from the authenticated teaching class.
// Even detail requests verify membership before asking for a transcript or summary.
func (c *Client) courseVideos(ctx context.Context, jwt string, course int) (*CanvasVideosPage, error) {
	var info struct {
		Record *struct {
			ClassID int `json:"teachingClassId"`
		} `json:"canvasRecord"`
		Course struct {
			Name string `json:"externalCourseName"`
		} `json:"course"`
	}
	if err := c.videoGet(ctx, jwt, "lms/launch-context", nil, &info); err != nil {
		return nil, err
	}
	out := &CanvasVideosPage{CourseID: course, CourseName: videoText(info.Course.Name, 500), Items: []CanvasVideo{}}
	if info.Record == nil || info.Record.ClassID <= 0 {
		out.Note = "该课程暂无云录播教学班记录。"
		return out, nil
	}
	out.TeachingClassID = info.Record.ClassID
	params := url.Values{"page.pageSize": {"50"}, "teclIds": {strconv.Itoa(out.TeachingClassID)}, "page.orders[0].asc": {"false"}, "page.orders[0].field": {"courBeginTime"}}
	seen := map[int]bool{}
	for page := 1; page <= 20; page++ {
		params.Set("page.pageIndex", strconv.Itoa(page))
		var feed struct {
			Count   *int           `json:"rowCount"`
			Pages   int            `json:"pageCount"`
			Records []rawRecording `json:"records"`
			Rows    []rawRecording `json:"rows"`
			List    []rawRecording `json:"list"`
		}
		if err := c.videoGet(ctx, jwt, "v1/subject_vod_list_new", params, &feed); err != nil {
			return nil, err
		}
		rows := feed.Records
		if rows == nil {
			rows = feed.Rows
		}
		if rows == nil {
			rows = feed.List
		}
		if rows == nil && (feed.Count == nil || *feed.Count != 0) {
			return nil, core.NewFailure(core.ErrResponse)
		}
		for _, row := range rows {
			v := row.video()
			if v.ID <= 0 || seen[v.ID] {
				return nil, core.NewFailure(core.ErrResponse)
			}
			seen[v.ID] = true
			out.Items = append(out.Items, v)
		}
		if page >= feed.Pages && (feed.Count == nil || len(out.Items) >= *feed.Count) {
			return out, nil
		}
		if len(rows) == 0 {
			break
		}
	}
	return nil, core.NewFailure(core.ErrPagination)
}

func videoPage[T any](items []T, page, limit int) ([]T, *int) {
	start := min((page-1)*limit, len(items))
	if len(items)-start > limit {
		return items[start : start+limit], new(page + 1)
	}
	return items[start:], nil
}

func (c *Client) ListCanvasVideos(ctx context.Context, q CanvasVideosQuery) (*CanvasVideosPage, string, error) {
	page, err := shared.ValidatePage(q.Page)
	limit, limitErr := shared.ValidateLimit(q.Limit, 20, 50)
	if _, dateErr := time.Parse(time.DateOnly, q.Date); q.Course <= 0 || err != nil || limitErr != nil || q.Date != "" && dateErr != nil {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasVideosPage, error) {
		jwt, err := c.launchVideo(ctx, token, q.Course)
		if err != nil {
			return nil, err
		}
		return c.courseVideos(ctx, jwt, q.Course)
	})
	if err != nil {
		return nil, "", err
	}
	items := out.Items[:0]
	for _, v := range out.Items {
		if strings.HasPrefix(v.BeginTime, q.Date) {
			items = append(items, v)
		}
	}
	out.Page, out.Total = page, len(items)
	out.Items, out.NextPage = videoPage(items, page, limit)
	label := fmt.Sprintf("%s  [课程 %d · 共 %d 节]", out.CourseName, q.Course, out.Total)
	if out.Note != "" {
		return out, label + "\n" + out.Note, nil
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(v CanvasVideo) string {
		when := v.BeginTime
		if v.EndTime != "" {
			when += " 至 " + v.EndTime
		}
		return strings.TrimSpace(fmt.Sprintf("[录播 %d]  %s  %s  %s  %s", v.ID, when, v.Subject, v.Teacher, v.Classroom))
	})
	return out, label + "\n" + text, nil
}

type CanvasVideoQuery struct {
	Course    int `json:"course" jsonschema:"Canvas 课程编号。"`
	Recording int `json:"recording" jsonschema:"本课程 list_canvas_videos 返回的 recordingId。"`
}

func withRecording[T any](ctx context.Context, c *Client, q CanvasVideoQuery, read func(string) (*T, error)) (*T, error) {
	if q.Course <= 0 || q.Recording <= 0 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	return core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*T, error) {
		jwt, err := c.launchVideo(ctx, token, q.Course)
		if err != nil {
			return nil, err
		}
		videos, err := c.courseVideos(ctx, jwt, q.Course)
		if err != nil {
			return nil, err
		}
		for _, v := range videos.Items {
			if v.ID == q.Recording {
				return read(jwt)
			}
		}
		return nil, core.NewFailure(core.ErrNotFound)
	})
}
