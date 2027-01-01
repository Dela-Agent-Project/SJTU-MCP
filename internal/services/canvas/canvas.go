package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const (
	canvasOrigin = "https://oc.sjtu.edu.cn"
	canvasAPI    = canvasOrigin + "/api/v1/"
)

var nextLinkPattern = regexp.MustCompile(`(?i)<([^>]+)>\s*;\s*rel="?next"?`)

func canvasAuth(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func canvasLocalTime(stamp *time.Time) string {
	if stamp == nil {
		return ""
	}
	return stamp.In(shared.Shanghai).Format(time.RFC3339)
}

// CheckCanvas verifies a Canvas personal access token online.
func (c *Client) CheckCanvas(ctx context.Context, token string) error {
	_, err := c.canvasSelfID(ctx, token)
	return err
}

func (c *Client) canvasSelfID(ctx context.Context, token string) (int, error) {
	u, _ := url.Parse(canvasAPI + "users/self/profile")
	body, _, err := c.GetJSON(ctx, u, canvasAuth(token))
	if err != nil {
		return 0, err
	}
	var profile struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(body, &profile); err != nil || profile.ID <= 0 {
		return 0, core.NewFailure(core.ErrResponse)
	}
	return profile.ID, nil
}

// CanvasListQuery holds common list/search/pagination parameters for Canvas endpoints.
type CanvasListQuery struct {
	Course int    `json:"course,omitempty" jsonschema:"可选的 Canvas 课程 id，由 list_canvas_courses 返回。"`
	Query  string `json:"query,omitempty" jsonschema:"在本地按标题或课程名筛选。"`
	Page   int    `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit  int    `json:"limit,omitempty" jsonschema:"每页 1 至 50 项，默认 15 项。"`
}

// CanvasPage is a generic paginated Canvas result.
type CanvasPage[T any] struct {
	Items    []T  `json:"items"`
	NextPage *int `json:"nextPage"`
}

// canvasGet distinguishes a denied course from an expired session.
func (c *Client) canvasGet(ctx context.Context, token string, target *url.URL) ([]byte, string, error) {
	body, link, err := c.GetJSON(ctx, target, canvasAuth(token))
	if core.IsFailureCode(err, core.ErrExpired) || core.IsFailureCode(err, core.ErrDenied) {
		if checkErr := c.CheckCanvas(ctx, token); checkErr != nil {
			// A failed identity check cannot establish that just one course
			// is inaccessible. Stop bulk queries instead of retrying every course.
			if core.IsFailureCode(checkErr, core.ErrDenied) || core.IsFailureCode(checkErr, core.ErrNotFound) {
				return nil, "", &core.Failure{Code: core.ErrResponse, Message: "Canvas 无法核对当前账号，查询已停止。请检查本人资料的访问权限。"}
			}
			return nil, "", checkErr
		}
		return nil, "", core.NewFailure(core.ErrDenied)
	}
	return body, link, err
}

// walkCanvas follows Canvas's Link headers under one credential snapshot.
// The visitor returns false when the requested page is full.
func walkCanvas[Raw any](ctx context.Context, c *Client, token, relPath string, visit func(Raw) (bool, error)) error {
	first, err := url.Parse(canvasAPI + relPath)
	if err != nil {
		return core.NewFailure(core.ErrResponse)
	}
	params := first.Query()
	params.Set("per_page", "50")
	first.RawQuery = params.Encode()
	current := first
	seen := map[string]bool{}
	for {
		if seen[current.String()] || len(seen) >= 20 {
			return core.NewFailure(core.ErrPagination)
		}
		seen[current.String()] = true
		body, link, err := c.canvasGet(ctx, token, current)
		if err != nil {
			return err
		}
		var batch []Raw
		if err := json.Unmarshal(body, &batch); err != nil || batch == nil {
			return core.NewFailure(core.ErrResponse)
		}
		for _, raw := range batch {
			more, err := visit(raw)
			if err != nil || !more {
				return err
			}
		}
		m := nextLinkPattern.FindStringSubmatch(link)
		if len(m) < 2 {
			return nil
		}
		// Never forward Authorization to another origin or another Canvas API path.
		nextRef, err := url.Parse(m[1])
		if err != nil {
			return core.NewFailure(core.ErrResponse)
		}
		next := first.ResolveReference(nextRef)
		if strings.ToLower(next.Scheme)+"://"+strings.ToLower(next.Host) != canvasOrigin || next.Path != first.Path || next.User != nil {
			return core.NewFailure(core.ErrResponse)
		}
		current = next
	}
}

func canvasTextMatches(text, needle string) bool {
	return needle == "" || strings.Contains(shared.NormalizeSearch(text), needle)
}

func canvasFetchPage[Raw any, Out any](
	ctx context.Context,
	c *Client,
	relPath string,
	q CanvasListQuery,
	convert func(Raw) (Out, bool),
	matches func(Out, string) bool,
) (CanvasPage[Out], error) {
	page, needle, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return CanvasPage[Out]{}, err
	}
	limit, err := shared.ValidateLimit(q.Limit, 15, 50)
	if err != nil {
		return CanvasPage[Out]{}, err
	}
	start := (page - 1) * limit
	return core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (CanvasPage[Out], error) {
		result := CanvasPage[Out]{Items: []Out{}}
		found := 0
		err := walkCanvas(ctx, c, token, relPath, func(raw Raw) (bool, error) {
			item, ok := convert(raw)
			if !ok {
				return false, core.NewFailure(core.ErrResponse)
			}
			if !matches(item, needle) {
				return true, nil
			}
			if len(result.Items) == limit {
				result.NextPage = new(page + 1)
				return false, nil
			}
			if found >= start {
				result.Items = append(result.Items, item)
			}
			found++
			return true, nil
		})
		return result, err
	})
}

// CanvasCourse is a projected Canvas course record.
type CanvasCourse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Code string `json:"code,omitempty"`
	Term string `json:"term,omitempty"`
	URL  string `json:"url"`
}

type rawCanvasCourse struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	CourseCode string `json:"course_code"`
	Syllabus   string `json:"syllabus_body"`
	Weighted   *bool  `json:"apply_assignment_group_weights"`
	Term       *struct {
		Name string `json:"name"`
	} `json:"term"`
}

func (c *Client) canvasCourse(ctx context.Context, token string, id int, syllabus bool) (rawCanvasCourse, error) {
	target, _ := url.Parse(fmt.Sprintf("%scourses/%d", canvasAPI, id))
	if syllabus {
		target.RawQuery = url.Values{"include[]": {"syllabus_body"}}.Encode()
	}
	body, _, err := c.canvasGet(ctx, token, target)
	if err != nil {
		return rawCanvasCourse{}, err
	}
	var course rawCanvasCourse
	if json.Unmarshal(body, &course) != nil || course.ID != id {
		return rawCanvasCourse{}, core.NewFailure(core.ErrResponse)
	}
	return course, nil
}

func (c *Client) activeStudentCourses(ctx context.Context, token string) ([]rawCanvasCourse, error) {
	seen := map[int]bool{}
	var courses []rawCanvasCourse
	err := walkCanvas(ctx, c, token, "courses?enrollment_state=active&enrollment_type=student", func(row rawCanvasCourse) (bool, error) {
		if row.ID <= 0 {
			return false, core.NewFailure(core.ErrResponse)
		}
		if !seen[row.ID] {
			seen[row.ID] = true
			courses = append(courses, row)
		}
		return true, nil
	})
	return courses, err
}

// ListCanvasCourses lists visible Canvas courses.
func (c *Client) ListCanvasCourses(ctx context.Context, q CanvasListQuery) (CanvasPage[CanvasCourse], string, error) {
	page, err := canvasFetchPage(ctx, c, "courses?include[]=term", q,
		func(r rawCanvasCourse) (CanvasCourse, bool) {
			if r.ID <= 0 {
				return CanvasCourse{}, false
			}
			name := shared.CleanField(r.Name)
			code := shared.CleanField(r.CourseCode)
			if name == "" {
				name = code
			}
			if name == "" {
				name = "未命名课程"
			}
			term := ""
			if r.Term != nil {
				term = shared.CleanField(r.Term.Name)
			}
			return CanvasCourse{
				ID:   r.ID,
				Name: name,
				Code: code,
				Term: term,
				URL:  fmt.Sprintf("%s/courses/%d", canvasOrigin, r.ID),
			}, true
		},
		func(item CanvasCourse, needle string) bool {
			return canvasTextMatches(item.Name+" "+item.Code+" "+item.Term, needle)
		},
	)
	if err != nil {
		return page, "", err
	}
	text := shared.FormatRows(page.Items, page.NextPage, func(it CanvasCourse) string {
		return strings.TrimRight(fmt.Sprintf("%d  %s  %s  %s", it.ID, it.Name, it.Term, it.Code), " ")
	})
	return page, text, nil
}

// CanvasAssignment is a projected Canvas assignment with submission state.
type CanvasAssignment struct {
	ID          int      `json:"id"`
	GroupID     int      `json:"assignmentGroupId,omitempty"`
	Name        string   `json:"name"`
	DueAt       string   `json:"dueAt,omitempty"`
	Status      string   `json:"status"`
	SubmittedAt string   `json:"submittedAt,omitempty"`
	Points      *float64 `json:"points,omitempty"`
	Description string   `json:"description"`
	URL         string   `json:"url"`
}

type rawCanvasSubmission struct {
	WorkflowState string `json:"workflow_state"`
	SubmittedAt   string `json:"submitted_at"`
	Missing       bool   `json:"missing"`
	Late          bool   `json:"late"`
	Excused       bool   `json:"excused"`
	RedoRequest   bool   `json:"redo_request"`
}

type rawCanvasAssignment struct {
	CourseID        *int                 `json:"course_id"`
	GroupID         int                  `json:"assignment_group_id"`
	ID              int                  `json:"id"`
	Name            string               `json:"name"`
	Description     string               `json:"description"`
	DueAt           string               `json:"due_at"`
	SubmissionTypes []string             `json:"submission_types"`
	PointsPossible  *float64             `json:"points_possible"`
	Submission      *rawCanvasSubmission `json:"submission"`
}

func canvasSubmissionStatus(r rawCanvasAssignment) string {
	if s := r.Submission; s != nil {
		if s.Excused {
			return "已豁免"
		}
		if s.RedoRequest {
			return "需重交"
		}
		if s.Missing {
			return "缺交"
		}
		if s.WorkflowState == "graded" {
			return "已批改"
		}
		if s.SubmittedAt != "" || s.WorkflowState == "submitted" || s.WorkflowState == "pending_review" {
			if s.Late {
				return "已迟交"
			}
			return "已提交"
		}
	}
	if len(r.SubmissionTypes) > 0 && !slices.ContainsFunc(r.SubmissionTypes, func(t string) bool {
		return t != "on_paper" && t != "none"
	}) {
		return "线下或无需提交"
	}
	if r.Submission != nil && r.Submission.WorkflowState == "unsubmitted" {
		return "未提交"
	}
	return "状态未知"
}

// ListCanvasAssignments lists assignments and submission status for a Canvas course.
func (c *Client) ListCanvasAssignments(ctx context.Context, q CanvasListQuery) (CanvasPage[CanvasAssignment], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasAssignment]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := fmt.Sprintf("courses/%d/assignments?include[]=submission", q.Course)
	page, err := canvasFetchPage(ctx, c, path, q,
		func(r rawCanvasAssignment) (CanvasAssignment, bool) {
			if r.ID <= 0 || r.GroupID < 0 || (r.CourseID != nil && *r.CourseID != q.Course) {
				return CanvasAssignment{}, false
			}
			submittedAt := ""
			if r.Submission != nil {
				submittedAt = shared.CleanField(r.Submission.SubmittedAt)
			}
			return CanvasAssignment{
				ID:          r.ID,
				GroupID:     r.GroupID,
				Name:        canvasContentText(shared.CleanField(r.Name)),
				DueAt:       shared.CleanField(r.DueAt),
				Status:      canvasSubmissionStatus(r),
				SubmittedAt: submittedAt,
				Points:      r.PointsPossible,
				Description: canvasPlainText(r.Description, 2500),
				URL:         fmt.Sprintf("%s/courses/%d/assignments/%d", canvasOrigin, q.Course, r.ID),
			}, true
		},
		func(it CanvasAssignment, needle string) bool { return canvasTextMatches(it.Name, needle) },
	)
	if err != nil {
		return page, "", err
	}
	text := shared.FormatRows(page.Items, page.NextPage, func(a CanvasAssignment) string {
		due := "未设截止时间"
		if a.DueAt != "" {
			due = fmt.Sprintf("截止 %s（上海）", shared.LocalTime(a.DueAt))
		}
		label := fmt.Sprintf("%s  [作业 %d]", a.Name, a.ID)
		if a.GroupID > 0 {
			label = fmt.Sprintf("%s  [作业 %d · 分组 %d]", a.Name, a.ID, a.GroupID)
		}
		return fmt.Sprintf("%s  %s  %s\n%s\n%s", label, a.Status, due, a.Description, a.URL)
	})
	return page, text, nil
}

// CanvasAnnouncement is a projected Canvas course announcement.
type CanvasAnnouncement struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	PostedAt string `json:"postedAt,omitempty"`
	Text     string `json:"text"`
	URL      string `json:"url"`
}

type rawCanvasAnnouncement struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	PostedAt string `json:"posted_at"`
	Message  string `json:"message"`
}

// ListCanvasAnnouncements lists announcements for a Canvas course.
func (c *Client) ListCanvasAnnouncements(ctx context.Context, q CanvasListQuery) (CanvasPage[CanvasAnnouncement], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasAnnouncement]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := fmt.Sprintf("courses/%d/discussion_topics?only_announcements=true", q.Course)
	page, err := canvasFetchPage(ctx, c, path, q,
		func(r rawCanvasAnnouncement) (CanvasAnnouncement, bool) {
			if r.ID <= 0 {
				return CanvasAnnouncement{}, false
			}
			return CanvasAnnouncement{
				ID:       r.ID,
				Title:    canvasContentText(shared.CleanField(r.Title)),
				PostedAt: shared.CleanField(r.PostedAt),
				Text:     canvasPlainText(r.Message, 3000),
				URL:      fmt.Sprintf("%s/courses/%d/discussion_topics/%d", canvasOrigin, q.Course, r.ID),
			}, true
		},
		func(it CanvasAnnouncement, needle string) bool { return canvasTextMatches(it.Title, needle) },
	)
	if err != nil {
		return page, "", err
	}
	text := shared.FormatRows(page.Items, page.NextPage, func(a CanvasAnnouncement) string {
		return fmt.Sprintf("%s  %s\n%s\n%s", a.Title, shared.LocalTime(a.PostedAt), a.Text, a.URL)
	})
	return page, text, nil
}

type CanvasDiscussionsQuery struct {
	CanvasCourseQuery
	UnreadOnly bool `json:"unreadOnly,omitempty" jsonschema:"只看主题标为未读或有未读回复的讨论，默认全部。"`
}

type CanvasDiscussion struct {
	ID             int    `json:"id"`
	Title          string `json:"title"`
	Replies        *int   `json:"replies,omitempty"`
	ReadState      string `json:"readState,omitempty"`
	Unread         *int   `json:"unreadCount,omitempty"`
	LastActivityAt string `json:"lastActivityAt,omitempty"`
	Pinned         bool   `json:"pinned,omitempty"`
	Closed         bool   `json:"closedForComments,omitempty"`
	InitialPost    bool   `json:"requiresInitialPost,omitempty"`
	URL            string `json:"url"`
	skip           bool
}

// Use only the course discussion index. Fetching a topic itself can change
// its read state. Never request entries, authors or a group's discussion.
func (c *Client) ListCanvasDiscussions(ctx context.Context, q CanvasDiscussionsQuery) (CanvasPage[CanvasDiscussion], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasDiscussion]{}, "", core.NewFailure(core.ErrUsage)
	}
	type topic struct {
		ID           int        `json:"id"`
		Title        string     `json:"title"`
		Announcement bool       `json:"is_announcement"`
		Published    *bool      `json:"published"`
		Replies      *int       `json:"discussion_subentry_count"`
		ReadState    string     `json:"read_state"`
		Unread       *int       `json:"unread_count"`
		LastReplyAt  *time.Time `json:"last_reply_at"`
		Pinned       bool       `json:"pinned"`
		Closed       bool       `json:"locked"`
		InitialPost  bool       `json:"require_initial_post"`
	}
	path := fmt.Sprintf("courses/%d/discussion_topics", q.Course)
	page, err := canvasFetchPage(ctx, c, path+"?order_by=recent_activity&exclude_context_module_locked_topics=true", CanvasListQuery(q.CanvasCourseQuery),
		func(r topic) (CanvasDiscussion, bool) {
			if r.Announcement || r.Published != nil && !*r.Published {
				return CanvasDiscussion{skip: true}, true
			}
			it := CanvasDiscussion{ID: r.ID, Title: canvasContentText(shared.CleanField(r.Title)), Replies: r.Replies, ReadState: r.ReadState, Unread: r.Unread,
				Pinned: r.Pinned, Closed: r.Closed, InitialPost: r.InitialPost, URL: fmt.Sprintf("%s/%s/%d", canvasOrigin, path, r.ID)}
			if r.LastReplyAt != nil {
				it.LastActivityAt = r.LastReplyAt.In(shared.Shanghai).Format(time.RFC3339)
			}
			ok := it.ID > 0 && it.Title != "" && (r.Replies == nil || *r.Replies >= 0) && (r.Unread == nil || *r.Unread >= 0) &&
				(r.ReadState == "" || r.ReadState == "read" || r.ReadState == "unread")
			return it, ok
		}, func(it CanvasDiscussion, needle string) bool {
			unread := it.ReadState == "unread" || it.Unread != nil && *it.Unread > 0
			return !it.skip && (!q.UnreadOnly || unread) && canvasTextMatches(it.Title, needle)
		})
	if err != nil {
		return page, "", err
	}
	text := shared.FormatRows(page.Items, page.NextPage, func(it CanvasDiscussion) string {
		parts := []string{it.Title}
		if it.Pinned {
			parts = append(parts, "置顶")
		}
		if it.ReadState == "unread" {
			parts = append(parts, "主题未读")
		}
		if it.Replies != nil {
			parts = append(parts, fmt.Sprintf("回复 %d", *it.Replies))
		}
		if it.Unread != nil {
			parts = append(parts, fmt.Sprintf("未读回复 %d", *it.Unread))
		}
		if it.LastActivityAt != "" {
			parts = append(parts, "最近活动（Canvas 标注） "+shared.LocalTime(it.LastActivityAt))
		}
		if it.Closed {
			parts = append(parts, "已关闭评论")
		}
		if it.InitialPost {
			parts = append(parts, "设置为先发言再看回复")
		}
		return strings.Join(parts, "  ") + "\n" + it.URL
	})
	return page, text + "\n仅列课程讨论。未读筛选只保留 Canvas 明确标记的主题或未读回复数大于零的讨论。", nil
}

type CanvasFolderQuery struct {
	CanvasCourseQuery
	Folder *int `json:"folder,omitempty" jsonschema:"只看这个文件夹的直接子项，使用 list_canvas_folders 返回的同一课程文件夹 id。省略查整门课。"`
}

type CanvasFolder struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"fullName"`
	ParentID *int   `json:"parentId,omitempty"`
	Files    *int   `json:"filesCount,omitempty"`
	Folders  *int   `json:"foldersCount,omitempty"`
	Locked   bool   `json:"locked,omitempty"`
	hidden   bool
}

// Filter within the requested course. Never use a bare folder id to fetch
// another course, a group folder or a user's personal file area.
func (c *Client) ListCanvasFolders(ctx context.Context, q CanvasFolderQuery) (CanvasPage[CanvasFolder], string, error) {
	if q.Course <= 0 || q.Folder != nil && *q.Folder <= 0 {
		return CanvasPage[CanvasFolder]{}, "", core.NewFailure(core.ErrUsage)
	}
	type folder struct {
		ID          int    `json:"id"`
		ContextType string `json:"context_type"`
		ContextID   int    `json:"context_id"`
		Name        string `json:"name"`
		FullName    string `json:"full_name"`
		ParentID    *int   `json:"parent_folder_id"`
		Files       *int   `json:"files_count"`
		Folders     *int   `json:"folders_count"`
		Locked      bool   `json:"locked_for_user"`
		Hidden      bool   `json:"hidden_for_user"`
	}
	path := fmt.Sprintf("courses/%d/folders", q.Course)
	page, err := canvasFetchPage(ctx, c, path, CanvasListQuery(q.CanvasCourseQuery), func(r folder) (CanvasFolder, bool) {
		it := CanvasFolder{ID: r.ID, Name: canvasContentText(shared.CleanField(r.Name)), FullName: canvasContentText(shared.CleanField(r.FullName)), ParentID: r.ParentID, Files: r.Files, Folders: r.Folders, Locked: r.Locked, hidden: r.Hidden}
		ok := r.ContextType == "Course" && r.ContextID == q.Course && it.ID > 0 && it.Name != "" && it.FullName != "" &&
			(it.ParentID == nil || *it.ParentID > 0 && *it.ParentID != it.ID) && (it.Files == nil || *it.Files >= 0) && (it.Folders == nil || *it.Folders >= 0)
		return it, ok
	}, func(it CanvasFolder, needle string) bool {
		return !it.hidden && (q.Folder == nil || it.ParentID != nil && *it.ParentID == *q.Folder) && canvasTextMatches(it.FullName+" "+it.Name, needle)
	})
	if err != nil {
		return page, "", err
	}
	text := shared.FormatRows(page.Items, page.NextPage, func(it CanvasFolder) string {
		line := fmt.Sprintf("%s  [id=%d]", it.FullName, it.ID)
		if it.ParentID != nil {
			line += fmt.Sprintf("  [parentId=%d]", *it.ParentID)
		}
		if it.Locked {
			line += "  [锁定]"
		}
		if it.Files != nil {
			line += fmt.Sprintf("  文件 %d", *it.Files)
		}
		if it.Folders != nil {
			line += fmt.Sprintf("  子文件夹 %d", *it.Folders)
		}
		return line
	})
	return page, text, nil
}

// CanvasFile is a projected Canvas course file (never exposing signed verifier download URLs).
type CanvasFile struct {
	ID        int `json:"id"`
	FolderID  int `json:"folderId,omitempty"`
	hidden    bool
	Name      string `json:"name"`
	Size      *int64 `json:"size,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Locked    bool   `json:"locked,omitempty"`
	URL       string `json:"url"`
}

type rawCanvasFile struct {
	ID            int    `json:"id"`
	FolderID      int    `json:"folder_id"`
	Hidden        bool   `json:"hidden_for_user"`
	DisplayName   string `json:"display_name"`
	Size          *int64 `json:"size"`
	UpdatedAt     string `json:"updated_at"`
	LockedForUser bool   `json:"locked_for_user"`
}

// ListCanvasFiles lists files for a Canvas course.
func (c *Client) ListCanvasFiles(ctx context.Context, q CanvasFolderQuery) (CanvasPage[CanvasFile], string, error) {
	if q.Course <= 0 || q.Folder != nil && *q.Folder <= 0 {
		return CanvasPage[CanvasFile]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := fmt.Sprintf("courses/%d/files", q.Course)
	page, err := canvasFetchPage(ctx, c, path, CanvasListQuery(q.CanvasCourseQuery),
		func(r rawCanvasFile) (CanvasFile, bool) {
			if r.ID <= 0 || r.FolderID < 0 || q.Folder != nil && r.FolderID == 0 {
				return CanvasFile{}, false
			}
			return CanvasFile{
				ID:       r.ID,
				FolderID: r.FolderID, hidden: r.Hidden,
				Name:      canvasContentText(shared.CleanField(r.DisplayName)),
				Size:      r.Size,
				UpdatedAt: shared.CleanField(r.UpdatedAt),
				Locked:    r.LockedForUser,
				URL:       fmt.Sprintf("%s/courses/%d/files/%d", canvasOrigin, q.Course, r.ID),
			}, true
		},
		func(it CanvasFile, needle string) bool {
			return !it.hidden && (q.Folder == nil || it.FolderID == *q.Folder) && canvasTextMatches(it.Name, needle)
		},
	)
	if err != nil {
		return page, "", err
	}
	text := shared.FormatRows(page.Items, page.NextPage, func(f CanvasFile) string {
		locked := ""
		if f.Locked {
			locked = "[锁定] "
		}
		folder := ""
		if f.FolderID > 0 {
			folder = fmt.Sprintf("  [folder=%d]", f.FolderID)
		}
		return fmt.Sprintf("%s  [file=%d]%s  %s%s", f.Name, f.ID, folder, locked, f.URL)
	})
	return page, text, nil
}
