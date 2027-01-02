package canvas

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

type Action struct {
	Action       string   `json:"action" jsonschema:"submit、comment、post、reply、message、mark_read、calendar_create 或 calendar_delete。"`
	Course       int      `json:"course,omitempty"`
	Assignment   int      `json:"assignment,omitempty"`
	Body         string   `json:"body,omitempty" jsonschema:"正文。提交作业时在 body、url 和 files 中仅选一种。"`
	URL          string   `json:"url,omitempty"`
	Files        []string `json:"files,omitempty" jsonschema:"作业文件的本机绝对路径，单个最多 100 MiB。"`
	Comment      string   `json:"comment,omitempty" jsonschema:"提交时附带的评语，或 comment 操作的内容。"`
	Topic        int      `json:"topic,omitempty"`
	Entry        int      `json:"entry,omitempty" jsonschema:"回复指定楼层时填写。"`
	Announcement bool     `json:"announcement,omitempty"`
	Title        string   `json:"title,omitempty"`
	Conversation int      `json:"conversation,omitempty"`
	Recipients   []int    `json:"recipients,omitempty" jsonschema:"新会话的收件人 Canvas 用户编号。"`
	Event        int      `json:"event,omitempty"`
	Context      string   `json:"context,omitempty" jsonschema:"日历归属 user_编号 或 course_编号。"`
	Start        string   `json:"start,omitempty" jsonschema:"RFC3339。"`
	End          string   `json:"end,omitempty"`
	Location     string   `json:"location,omitempty"`
}

var eventContext = regexp.MustCompile(`^(user|course)_[1-9][0-9]*$`)

func (q Action) request() (string, string, url.Values, error) {
	form := url.Values{}
	course := fmt.Sprintf("courses/%d/", q.Course)
	assignment := course + fmt.Sprintf("assignments/%d/submissions", q.Assignment)
	topic := course + fmt.Sprintf("discussion_topics/%d", q.Topic)
	hasBody := strings.TrimSpace(q.Body) != ""
	switch q.Action {
	case "submit":
		if q.Course <= 0 || q.Assignment <= 0 {
			break
		}
		if q.Comment != "" {
			form.Set("comment[text_comment]", q.Comment)
		}
		switch {
		case hasBody && q.URL == "" && len(q.Files) == 0:
			form.Set("submission[submission_type]", "online_text_entry")
			form.Set("submission[body]", q.Body)
		case q.Body == "" && q.URL != "" && len(q.Files) == 0:
			u, e := url.Parse(q.URL)
			if e != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
				break
			}
			form.Set("submission[submission_type]", "online_url")
			form.Set("submission[url]", q.URL)
		case q.Body == "" && q.URL == "" && len(q.Files) > 0 && len(q.Files) <= 20:
			form.Set("submission[submission_type]", "online_upload")
		}
		if form.Get("submission[submission_type]") != "" {
			return "POST", assignment, form, nil
		}
	case "comment":
		if q.Course > 0 && q.Assignment > 0 && strings.TrimSpace(q.Comment) != "" {
			form.Set("comment[text_comment]", q.Comment)
			return "PUT", assignment + "/self", form, nil
		}
	case "post":
		if q.Course > 0 && hasBody && strings.TrimSpace(q.Title) != "" {
			form.Set("title", q.Title)
			form.Set("message", q.Body)
			form.Set("published", "true")
			if q.Announcement {
				form.Set("is_announcement", "true")
			}
			return "POST", course + "discussion_topics", form, nil
		}
	case "reply":
		if q.Course > 0 && q.Topic > 0 && q.Entry >= 0 && hasBody {
			path := topic + "/entries"
			if q.Entry > 0 {
				path += fmt.Sprintf("/%d/replies", q.Entry)
			}
			form.Set("message", q.Body)
			return "POST", path, form, nil
		}
	case "message":
		if !hasBody {
			break
		}
		form.Set("body", q.Body)
		if q.Conversation > 0 && len(q.Recipients) == 0 {
			return "POST", fmt.Sprintf("conversations/%d/add_message", q.Conversation), form, nil
		}
		if q.Conversation == 0 && len(q.Recipients) > 0 {
			for _, id := range q.Recipients {
				if id <= 0 {
					return "", "", nil, core.NewFailure(core.ErrUsage)
				}
				form.Add("recipients[]", strconv.Itoa(id))
			}
			form.Set("subject", q.Title)
			return "POST", "conversations", form, nil
		}
	case "mark_read":
		if q.Topic > 0 && q.Course > 0 && q.Conversation == 0 {
			return "PUT", topic + "/read", form, nil
		}
		if q.Conversation > 0 && q.Topic == 0 {
			form.Set("conversation[workflow_state]", "read")
			return "PUT", fmt.Sprintf("conversations/%d", q.Conversation), form, nil
		}
	case "calendar_create":
		start, e := time.Parse(time.RFC3339, q.Start)
		if e != nil || !eventContext.MatchString(q.Context) || strings.TrimSpace(q.Title) == "" {
			break
		}
		if q.End != "" {
			end, e := time.Parse(time.RFC3339, q.End)
			if e != nil || end.Before(start) {
				break
			}
		}
		for k, v := range map[string]string{"title": q.Title, "context_code": q.Context, "start_at": q.Start, "end_at": q.End, "location_name": q.Location, "description": q.Body} {
			if v != "" {
				form.Set("calendar_event["+k+"]", v)
			}
		}
		return "POST", "calendar_events", form, nil
	case "calendar_delete":
		if q.Event > 0 {
			path := fmt.Sprintf("calendar_events/%d", q.Event)
			if q.Body != "" {
				path += "?cancel_reason=" + url.QueryEscape(q.Body)
			}
			return "DELETE", path, form, nil
		}
	}
	return "", "", nil, core.NewFailure(core.ErrUsage)
}

func (c *Client) Write(ctx context.Context, q Action) (*account.Receipt, string, error) {
	method, path, form, e := q.request()
	if e != nil || q.Action != "submit" && len(q.Files) > 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(token, login string) (*account.Receipt, error) {
		user, e := c.canvasSelfID(ctx, token)
		if e != nil {
			return nil, e
		}
		details := map[string]any{"request": q}
		if q.Action == "submit" {
			var a struct {
				ID         int
				Name       string
				Due        string `json:"due_at"`
				Submission struct {
					Submitted string `json:"submitted_at"`
				}
			}
			endpoint := fmt.Sprintf("%scourses/%d/assignments/%d?include[]=submission", canvasAPI, q.Course, q.Assignment)
			if e = c.Request(ctx, "GET", endpoint, canvasAuth(token), nil, &a); e != nil {
				return nil, e
			}
			if a.ID != q.Assignment {
				return nil, core.NewFailure(core.ErrResponse)
			}
			details["作业"] = a.Name
			details["截止"] = a.Due
			details["上一次提交"] = a.Submission.Submitted
		}
		var uploads []*account.Upload
		for _, file := range q.Files {
			f, e := account.OpenUpload(file, 100<<20)
			if e != nil {
				return nil, e
			}
			defer f.File.Close()
			uploads = append(uploads, f)
		}
		if len(uploads) > 0 {
			details["上传文件"] = uploads
		}
		if e = c.Store.Approve(ctx, core.ServiceCanvas, login, fmt.Sprintf("Canvas · 账号 %d · 将写入线上数据，请核对操作", user), details); e != nil {
			return nil, e
		}
		for _, f := range uploads {
			id, e := c.upload(ctx, token, path, f)
			if e != nil {
				return nil, e
			}
			form.Add("submission[file_ids][]", strconv.Itoa(id))
		}
		headers := canvasAuth(token)
		headers["Content-Type"] = "application/x-www-form-urlencoded"
		e = c.Request(ctx, method, canvasAPI+path, headers, strings.NewReader(form.Encode()), nil)
		return &account.Receipt{Action: q.Action}, e
	})
}

func (c *Client) upload(ctx context.Context, token, path string, f *account.Upload) (int, error) {
	filename := filepath.Base(f.Path)
	if strings.ContainsAny(filename, "\r\n") {
		return 0, core.NewFailure(core.ErrUsage)
	}
	init := url.Values{"name": {filename}, "size": {strconv.FormatInt(f.Size, 10)}, "content_type": {"application/octet-stream"}}
	headers := canvasAuth(token)
	headers["Content-Type"] = "application/x-www-form-urlencoded"
	var ticket struct {
		URL    string            `json:"upload_url"`
		Params map[string]string `json:"upload_params"`
	}
	if e := c.Request(ctx, "POST", canvasAPI+path+"/self/files", headers, strings.NewReader(init.Encode()), &ticket); e != nil {
		return 0, e
	}
	u, e := url.Parse(ticket.URL)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Host != "s3.jcloud.sjtu.edu.cn" && u.Host != "oc.sjtu.edu.cn" {
		return 0, core.NewFailure(core.ErrDenied)
	}
	var data bytes.Buffer
	w := multipart.NewWriter(&data)
	for k, v := range ticket.Params {
		if strings.ContainsAny(k, "\r\n") || w.WriteField(k, v) != nil {
			return 0, core.NewFailure(core.ErrResponse)
		}
	}
	part, e := w.CreateFormFile("file", filename)
	if e != nil {
		return 0, e
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(h, part), io.NewSectionReader(f.File, 0, f.Size))
	if e != nil || n != f.Size || fmt.Sprintf("%x", h.Sum(nil)) != f.Digest || w.Close() != nil {
		return 0, core.NewFailure(core.ErrChanged)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	resp, e := c.Send(ctx, "POST", ticket.URL, map[string]string{"Content-Type": w.FormDataContentType()}, &data)
	if e != nil {
		return 0, e
	}
	defer resp.Body.Close()
	var file struct{ ID int }
	if resp.StatusCode/100 == 3 {
		dest, e := resp.Location()
		if e != nil || dest.User != nil || !strings.HasPrefix(dest.String(), canvasAPI) {
			return 0, core.NewFailure(core.ErrDenied)
		}
		if e = c.Request(ctx, "GET", dest.String(), canvasAuth(token), nil, &file); e != nil {
			return 0, e
		}
	} else {
		if e = account.CheckStatus(resp.StatusCode); e != nil {
			return 0, e
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&file) != nil {
			return 0, account.Uncertain()
		}
	}
	if file.ID <= 0 {
		return 0, account.Uncertain()
	}
	return file.ID, nil
}
