package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const maxDiscussionDepth = 32

var validConversationScopes = []string{"inbox", "unread", "sent", "archived"}

// CanvasDiscussionQuery identifies a course discussion topic and reply page.
type CanvasDiscussionQuery struct {
	Course int `json:"course" jsonschema:"Canvas 课程 id，由 list_canvas_courses 返回。"`
	Topic  int `json:"topic" jsonschema:"list_canvas_discussions 返回的同一课程讨论主题 id。"`
	Page   int `json:"page,omitempty" jsonschema:"从 1 开始的回复页码。"`
	Limit  int `json:"limit,omitempty" jsonschema:"每页 1 至 100 条回复，默认 30 条。"`
}

// CanvasDiscussionReply is a flattened reply entry without user contact details.
type CanvasDiscussionReply struct {
	ID        int    `json:"id"`
	ParentID  int    `json:"parentId,omitempty"`
	Author    string `json:"author,omitempty"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// CanvasDiscussionThread is a discussion topic with paginated replies.
type CanvasDiscussionThread struct {
	CourseID     int                     `json:"courseId"`
	TopicID      int                     `json:"topicId"`
	Title        string                  `json:"title"`
	Text         string                  `json:"text"`
	URL          string                  `json:"url"`
	TotalReplies int                     `json:"totalReplies"`
	Page         int                     `json:"page"`
	NextPage     *int                    `json:"nextPage"`
	Truncated    bool                    `json:"truncated,omitempty"`
	Replies      []CanvasDiscussionReply `json:"replies"`
}

type rawDiscussionReply struct {
	ID        int                  `json:"id"`
	AuthorID  int                  `json:"user_id"`
	CreatedAt string               `json:"created_at"`
	Message   string               `json:"message"`
	Replies   []rawDiscussionReply `json:"replies"`
}

func formatCanvasTimestamp(raw string) string {
	cleaned := shared.CleanField(raw)
	if cleaned == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, cleaned); err == nil {
			return canvasLocalTime(&ts)
		}
	}
	return cleaned
}

// GetCanvasDiscussion reads a single discussion topic and paginates its flattened replies.
func (c *Client) GetCanvasDiscussion(ctx context.Context, q CanvasDiscussionQuery) (*CanvasDiscussionThread, string, error) {
	if q.Course <= 0 || q.Topic <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, err := shared.ValidatePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	limit, err := shared.ValidateLimit(q.Limit, 30, 100)
	if err != nil {
		return nil, "", err
	}
	result, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasDiscussionThread, error) {
		relPath := fmt.Sprintf("courses/%d/discussion_topics/%d", q.Course, q.Topic)
		topicURL, err := url.Parse(canvasAPI + relPath)
		if err != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		topicBody, _, err := c.canvasGet(ctx, token, topicURL)
		if err != nil {
			return nil, err
		}
		var topic struct {
			ID      int    `json:"id"`
			Title   string `json:"title"`
			Message string `json:"message"`
		}
		if json.Unmarshal(topicBody, &topic) != nil || topic.ID != q.Topic {
			return nil, core.NewFailure(core.ErrResponse)
		}
		viewURL, err := url.Parse(canvasAPI + relPath + "/view")
		if err != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		viewBody, _, err := c.canvasGet(ctx, token, viewURL)
		if err != nil {
			return nil, err
		}
		var view struct {
			Participants []struct {
				ID          int    `json:"id"`
				DisplayName string `json:"display_name"`
			} `json:"participants"`
			View []rawDiscussionReply `json:"view"`
		}
		if json.Unmarshal(viewBody, &view) != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		names := make(map[int]string, len(view.Participants))
		for _, p := range view.Participants {
			if p.ID > 0 {
				names[p.ID] = shared.CleanField(p.DisplayName)
			}
		}
		all := make([]CanvasDiscussionReply, 0)
		truncated := false
		var visit func([]rawDiscussionReply, int, int)
		visit = func(items []rawDiscussionReply, parent, depth int) {
			if depth >= maxDiscussionDepth {
				if len(items) > 0 {
					truncated = true
				}
				return
			}
			for _, r := range items {
				if r.ID <= 0 {
					continue
				}
				all = append(all, CanvasDiscussionReply{
					ID:        r.ID,
					ParentID:  parent,
					Author:    names[r.AuthorID],
					Text:      canvasPlainText(r.Message, 4000),
					CreatedAt: formatCanvasTimestamp(r.CreatedAt),
				})
				if len(r.Replies) > 0 {
					visit(r.Replies, r.ID, depth+1)
				}
			}
		}
		visit(view.View, 0, 0)
		total := len(all)
		start := (page - 1) * limit
		replies := []CanvasDiscussionReply{}
		if start < total {
			end := min(start+limit, total)
			replies = append(replies, all[start:end]...)
		}
		var nextPage *int
		if start+limit < total {
			next := page + 1
			nextPage = &next
		}
		title := shared.CleanField(topic.Title)
		if title == "" {
			title = "未命名讨论"
		}
		return &CanvasDiscussionThread{
			CourseID:     q.Course,
			TopicID:      q.Topic,
			Title:        title,
			Text:         canvasPlainText(topic.Message, 8000),
			URL:          canvasOrigin + "/" + relPath,
			TotalReplies: total,
			Page:         page,
			NextPage:     nextPage,
			Truncated:    truncated,
			Replies:      replies,
		}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return result, result.format(), nil
}

func (d *CanvasDiscussionThread) format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  [讨论 %d]\n", d.Title, d.TopicID)
	if d.Text != "" {
		b.WriteString(d.Text)
	} else {
		b.WriteString("（主帖无正文）")
	}
	fmt.Fprintf(&b, "\n%s\n", d.URL)
	if d.TotalReplies == 0 {
		b.WriteString("\n暂无回复。")
	} else {
		fmt.Fprintf(&b, "\n回复共 %d 条（第 %d 页）", d.TotalReplies, d.Page)
		if d.Truncated {
			b.WriteString("（部分过深层级已截断）")
		}
		if len(d.Replies) == 0 {
			b.WriteString("\n本页没有回复。")
		}
		for _, r := range d.Replies {
			header := fmt.Sprintf("[#%d]", r.ID)
			if r.ParentID > 0 {
				header += fmt.Sprintf(" 回复 #%d", r.ParentID)
			}
			if r.Author != "" {
				header += " " + r.Author
			}
			if r.CreatedAt != "" {
				header += "  " + shared.LocalTime(r.CreatedAt)
			}
			body := r.Text
			if body == "" {
				body = "（无正文）"
			}
			fmt.Fprintf(&b, "\n\n%s\n%s", header, body)
		}
		if d.NextPage != nil {
			fmt.Fprintf(&b, "\n\n下一页  --page %d", *d.NextPage)
		}
	}
	return b.String()
}

// CanvasConversationsQuery selects either a conversation list page or one conversation.
type CanvasConversationsQuery struct {
	Scope        string `json:"scope,omitempty" jsonschema:"会话范围：inbox、unread、sent 或 archived，默认 inbox。指定 conversation 时须省略或保持 inbox。"`
	Conversation int    `json:"conversation,omitempty" jsonschema:"指定会话编号时读取单条完整会话，保留未读状态；不可与非默认 scope 或 page 同用。"`
	Page         int    `json:"page,omitempty" jsonschema:"从 1 开始的列表页码，默认 1。"`
}

// CanvasConversationParticipant exposes only ID and cleaned display name.
type CanvasConversationParticipant struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// CanvasConversationMessage is a single cleaned message inside a conversation.
type CanvasConversationMessage struct {
	ID        int    `json:"id"`
	AuthorID  int    `json:"authorId,omitempty"`
	Author    string `json:"author,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	Body      string `json:"body"`
}

// CanvasConversation is either a list summary or a full conversation thread.
type CanvasConversation struct {
	ID            int                             `json:"id"`
	Subject       string                          `json:"subject"`
	LastMessage   string                          `json:"lastMessage,omitempty"`
	WorkflowState string                          `json:"workflowState,omitempty"`
	Participants  []CanvasConversationParticipant `json:"participants,omitempty"`
	Messages      []CanvasConversationMessage     `json:"messages,omitempty"`
}

// CanvasConversations holds either a paginated list or a single conversation in Items.
type CanvasConversations struct {
	Scope    string               `json:"scope,omitempty"`
	Page     int                  `json:"page,omitempty"`
	NextPage *int                 `json:"nextPage"`
	Items    []CanvasConversation `json:"items"`
}

type rawCanvasParticipant struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type rawCanvasMessage struct {
	ID        int    `json:"id"`
	AuthorID  int    `json:"author_id"`
	CreatedAt string `json:"created_at"`
	Body      string `json:"body"`
}

type rawCanvasConversation struct {
	ID            int                    `json:"id"`
	Subject       string                 `json:"subject"`
	LastMessage   string                 `json:"last_message"`
	WorkflowState string                 `json:"workflow_state"`
	Participants  []rawCanvasParticipant `json:"participants"`
	Messages      []rawCanvasMessage     `json:"messages"`
}

func cleanParticipants(raw []rawCanvasParticipant) ([]CanvasConversationParticipant, map[int]string) {
	if len(raw) == 0 {
		return nil, map[int]string{}
	}
	out := make([]CanvasConversationParticipant, 0, len(raw))
	names := make(map[int]string, len(raw))
	for _, p := range raw {
		if p.ID <= 0 {
			continue
		}
		name := shared.CleanField(p.Name)
		out = append(out, CanvasConversationParticipant{ID: p.ID, Name: name})
		names[p.ID] = name
	}
	if len(out) == 0 {
		return nil, names
	}
	return out, names
}

func conversationStateLabel(state string) string {
	switch state {
	case "unread":
		return "未读"
	case "read":
		return "已读"
	case "archived":
		return "已归档"
	default:
		return state
	}
}

func conversationScopeLabel(scope string) string {
	switch scope {
	case "inbox":
		return "收件箱"
	case "unread":
		return "未读"
	case "sent":
		return "已发送"
	case "archived":
		return "已归档"
	default:
		return scope
	}
}

// GetCanvasConversations lists Canvas conversations or reads one without marking it read.
func (c *Client) GetCanvasConversations(ctx context.Context, q CanvasConversationsQuery) (*CanvasConversations, string, error) {
	scope := q.Scope
	if scope == "" {
		scope = "inbox"
	}
	if q.Conversation < 0 || q.Page < 0 || q.Page > 10000 || !slices.Contains(validConversationScopes, scope) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	if q.Conversation > 0 && (q.Page != 0 || scope != "inbox") {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	result, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasConversations, error) {
		if q.Conversation > 0 {
			target, err := url.Parse(fmt.Sprintf("%sconversations/%d", canvasAPI, q.Conversation))
			if err != nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			target.RawQuery = url.Values{"auto_mark_as_read": {"false"}}.Encode()
			body, _, err := c.canvasGet(ctx, token, target)
			if err != nil {
				return nil, err
			}
			var raw rawCanvasConversation
			if json.Unmarshal(body, &raw) != nil || raw.ID != q.Conversation {
				return nil, core.NewFailure(core.ErrResponse)
			}
			participants, names := cleanParticipants(raw.Participants)
			messages := make([]CanvasConversationMessage, 0, len(raw.Messages))
			for _, m := range raw.Messages {
				if m.ID <= 0 {
					continue
				}
				messages = append(messages, CanvasConversationMessage{
					ID:        m.ID,
					AuthorID:  m.AuthorID,
					Author:    names[m.AuthorID],
					CreatedAt: formatCanvasTimestamp(m.CreatedAt),
					Body:      shared.CleanText(m.Body, 8000),
				})
			}
			return &CanvasConversations{
				Items: []CanvasConversation{{
					ID:            raw.ID,
					Subject:       shared.CleanField(raw.Subject),
					WorkflowState: shared.CleanField(raw.WorkflowState),
					Participants:  participants,
					Messages:      messages,
				}},
			}, nil
		}

		page := max(q.Page, 1)
		target, err := url.Parse(canvasAPI + "conversations")
		if err != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		target.RawQuery = url.Values{
			"scope":    {scope},
			"page":     {strconv.Itoa(page)},
			"per_page": {"30"},
		}.Encode()
		body, link, err := c.canvasGet(ctx, token, target)
		if err != nil {
			return nil, err
		}
		var rows []rawCanvasConversation
		if json.Unmarshal(body, &rows) != nil || rows == nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		items := make([]CanvasConversation, 0, len(rows))
		for _, r := range rows {
			if r.ID <= 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			participants, _ := cleanParticipants(r.Participants)
			items = append(items, CanvasConversation{
				ID:            r.ID,
				Subject:       shared.CleanField(r.Subject),
				LastMessage:   shared.CleanText(r.LastMessage, 500),
				WorkflowState: shared.CleanField(r.WorkflowState),
				Participants:  participants,
			})
		}
		var nextPage *int
		if m := nextLinkPattern.FindStringSubmatch(link); len(m) >= 2 {
			nextRef, parseErr := url.Parse(m[1])
			if parseErr != nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			next := target.ResolveReference(nextRef)
			if strings.ToLower(next.Scheme)+"://"+strings.ToLower(next.Host) != canvasOrigin || next.Path != target.Path || next.User != nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			n := page + 1
			nextPage = &n
		}
		return &CanvasConversations{
			Scope:    scope,
			Page:     page,
			NextPage: nextPage,
			Items:    items,
		}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return result, result.format(q.Conversation > 0), nil
}

func (c *CanvasConversations) format(single bool) string {
	var b strings.Builder
	if single {
		if len(c.Items) == 0 {
			return "未找到该会话。"
		}
		conv := c.Items[0]
		subject := conv.Subject
		if subject == "" {
			subject = "（无主题）"
		}
		fmt.Fprintf(&b, "[#%d] %s", conv.ID, subject)
		if label := conversationStateLabel(conv.WorkflowState); label != "" {
			fmt.Fprintf(&b, "  [%s]", label)
		}
		if len(conv.Participants) > 0 {
			names := make([]string, 0, len(conv.Participants))
			for _, p := range conv.Participants {
				if p.Name != "" {
					names = append(names, p.Name)
				} else {
					names = append(names, fmt.Sprintf("#%d", p.ID))
				}
			}
			fmt.Fprintf(&b, "\n参与者：%s", strings.Join(names, "、"))
		}
		if len(conv.Messages) == 0 {
			b.WriteString("\n\n该会话暂无消息。")
		}
		for _, m := range conv.Messages {
			author := m.Author
			if author == "" && m.AuthorID > 0 {
				author = fmt.Sprintf("#%d", m.AuthorID)
			}
			if author == "" {
				author = "未知发件人"
			}
			header := "· " + author
			if m.CreatedAt != "" {
				header += "  " + shared.LocalTime(m.CreatedAt)
			}
			body := m.Body
			if body == "" {
				body = "（无正文）"
			}
			fmt.Fprintf(&b, "\n\n%s\n%s", header, body)
		}
		b.WriteString("\n\n已保留未读状态。")
		return b.String()
	}

	fmt.Fprintf(&b, "Canvas 站内信（%s · 第 %d 页）", conversationScopeLabel(c.Scope), c.Page)
	if len(c.Items) == 0 {
		b.WriteString("\n当前列表没有站内信。")
		return b.String()
	}
	for _, conv := range c.Items {
		subject := conv.Subject
		if subject == "" {
			subject = "（无主题）"
		}
		fmt.Fprintf(&b, "\n[#%d] %s", conv.ID, subject)
		if label := conversationStateLabel(conv.WorkflowState); label != "" {
			fmt.Fprintf(&b, "  [%s]", label)
		}
		if conv.LastMessage != "" {
			fmt.Fprintf(&b, "\n  %s", strings.ReplaceAll(conv.LastMessage, "\n", " "))
		}
	}
	if c.NextPage != nil {
		fmt.Fprintf(&b, "\n下一页  --scope %s --page %d", c.Scope, *c.NextPage)
	}
	return b.String()
}
