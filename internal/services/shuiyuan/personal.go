package shuiyuan

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type TagsQuery struct {
	Query string `json:"query,omitempty" jsonschema:"在本机按标签名称筛选。"`
	Page  int    `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
	Limit int    `json:"limit,omitempty" jsonschema:"每页 1 至 50 条，默认 30。"`
}

type Tag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type TagsPage struct {
	Page     int   `json:"page"`
	Total    int   `json:"total"`
	NextPage *int  `json:"nextPage,omitempty"`
	Items    []Tag `json:"items"`
}

func (c *Client) ListTags(ctx context.Context, q TagsQuery) (*TagsPage, string, error) {
	page, needle, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	limit, err := shared.ValidateLimit(q.Limit, 30, 50)
	if err != nil {
		return nil, "", err
	}
	body, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) ([]byte, error) {
		return c.shuiyuanGet(ctx, auth, "/tags.json")
	})
	if err != nil {
		return nil, "", err
	}
	var resp struct {
		Tags []struct {
			Name   string `json:"name"`
			Text   string `json:"text"`
			Count  int    `json:"count"`
			PMOnly bool   `json:"pm_only"`
		} `json:"tags"`
	}
	if json.Unmarshal(body, &resp) != nil || resp.Tags == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &TagsPage{Page: page, Items: []Tag{}}
	start := (page - 1) * limit
	seen := map[string]bool{}
	for _, t := range resp.Tags {
		name := t.Name
		if name == "" {
			name = t.Text
		}
		if t.PMOnly || t.Count < 0 || !validSegment(name) || seen[name] || !strings.Contains(shared.NormalizeSearch(name), needle) {
			continue
		}
		seen[name] = true
		if out.Total >= start && len(out.Items) < limit {
			out.Items = append(out.Items, Tag{Name: name, Count: t.Count})
		}
		out.Total++
	}
	if out.Total > start+limit {
		out.NextPage = new(page + 1)
	}
	return out, shared.FormatRows(out.Items, out.NextPage, func(t Tag) string { return fmt.Sprintf("%s（%d）", t.Name, t.Count) }), nil
}

type BookmarksQuery struct {
	Page int `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
}

type Bookmark struct {
	ID         int      `json:"id"`
	TopicID    int      `json:"topicId"`
	PostNumber int      `json:"postNumber,omitempty"`
	Title      string   `json:"title"`
	Name       string   `json:"name,omitempty"`
	Excerpt    string   `json:"excerpt,omitempty"`
	ReminderAt string   `json:"reminderAt,omitempty"`
	UpdatedAt  string   `json:"updatedAt,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	URL        string   `json:"url"`
}

func topicLink(topic, post int) string {
	if topic <= 0 {
		return ""
	}
	link := fmt.Sprintf("%s/t/topic/%d", shuiyuanOrigin, topic)
	if post > 1 {
		return fmt.Sprintf("%s/%d", link, post)
	}
	return link
}

func (c *Client) ListBookmarks(ctx context.Context, q BookmarksQuery) (*ShuiyuanListResult[Bookmark], string, error) {
	page, err := shared.ValidatePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	body, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) ([]byte, error) {
		username, err := c.currentUsername(ctx, auth)
		if err != nil {
			return nil, err
		}
		path := fmt.Sprintf("/u/%s/bookmarks.json?page=%d", url.PathEscape(username), page-1)
		return c.shuiyuanGet(ctx, auth, path)
	})
	if err != nil {
		return nil, "", err
	}
	var resp struct {
		List struct {
			MoreURL   string `json:"more_bookmarks_url"`
			Bookmarks []struct {
				ID         int           `json:"id"`
				TopicID    int           `json:"topic_id"`
				PostNumber int           `json:"linked_post_number"`
				Title      string        `json:"title"`
				Name       string        `json:"name"`
				Excerpt    string        `json:"excerpt"`
				ReminderAt string        `json:"reminder_at"`
				UpdatedAt  string        `json:"updated_at"`
				Archetype  string        `json:"archetype"`
				Deleted    bool          `json:"deleted"`
				Hidden     bool          `json:"hidden"`
				Tags       []shuiyuanTag `json:"tags"`
			} `json:"bookmarks"`
		} `json:"user_bookmark_list"`
	}
	if json.Unmarshal(body, &resp) != nil || resp.List.Bookmarks == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &ShuiyuanListResult[Bookmark]{Items: []Bookmark{}}
	if resp.List.MoreURL != "" {
		out.NextPage = new(page + 1)
	}
	for _, b := range resp.List.Bookmarks {
		if b.ID <= 0 || b.TopicID <= 0 || b.Deleted || b.Hidden || b.Archetype == "private_message" {
			continue
		}
		out.Items = append(out.Items, Bookmark{
			ID: b.ID, TopicID: b.TopicID, PostNumber: b.PostNumber,
			Title: shared.CleanField(b.Title), Name: shared.CleanField(b.Name), Excerpt: shared.PlainTextHTML(b.Excerpt, 400),
			ReminderAt: shared.CleanField(b.ReminderAt), UpdatedAt: shared.CleanField(b.UpdatedAt),
			Tags: tagNames(b.Tags), URL: topicLink(b.TopicID, b.PostNumber),
		})
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(b Bookmark) string {
		line := fmt.Sprintf("[主题 %d] %s", b.TopicID, b.Title)
		if b.PostNumber > 1 {
			line += fmt.Sprintf("（#%d）", b.PostNumber)
		}
		if b.Name != "" {
			line += "  备注：" + b.Name
		}
		if b.ReminderAt != "" {
			line += "  提醒：" + shared.LocalTime(b.ReminderAt)
		}
		if b.Excerpt != "" {
			line += "\n" + b.Excerpt
		}
		return line + "\n" + b.URL
	})
	return out, text, nil
}

type NotificationsQuery struct {
	UnreadOnly bool `json:"unreadOnly,omitempty" jsonschema:"只显示最近一页中的未读通知。"`
	Limit      int  `json:"limit,omitempty" jsonschema:"最多显示 1 至 30 条，默认 15。"`
}

type Notification struct {
	ID         int    `json:"id"`
	Type       string `json:"type"`
	Read       bool   `json:"read"`
	TopicID    int    `json:"topicId,omitempty"`
	PostNumber int    `json:"postNumber,omitempty"`
	Title      string `json:"title,omitempty"`
	Actor      string `json:"actor,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
	URL        string `json:"url,omitempty"`
}

type NotificationsResult struct {
	Items []Notification `json:"items"`
	Note  string         `json:"note"`
}

// Discourse Notification.types. Omit private messages, chats and unknown types.
var notificationLabels = map[int]string{
	1: "提及", 2: "回复", 3: "引用", 4: "编辑", 5: "点赞", 8: "接受邀请", 9: "话题回复",
	10: "移动帖子", 11: "链接", 12: "徽章", 13: "邀请", 15: "群组提及", 17: "关注新主题",
	18: "主题提醒", 19: "点赞汇总", 20: "审帖通过", 24: "书签提醒", 25: "回应", 36: "关注分类或标签",
}

func (c *Client) ListNotifications(ctx context.Context, q NotificationsQuery) (*NotificationsResult, string, error) {
	limit, err := shared.ValidateLimit(q.Limit, 15, 30)
	if err != nil {
		return nil, "", err
	}
	body, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) ([]byte, error) {
		// Discourse normally bumps last_seen_notification on a recent GET.
		// Ask for one fixed page before applying private and unread filters.
		return c.shuiyuanGet(ctx, auth, "/notifications.json?recent=true&silent=true&limit=30")
	})
	if err != nil {
		return nil, "", err
	}
	var resp struct {
		Notifications []struct {
			ID         int    `json:"id"`
			Type       int    `json:"notification_type"`
			Read       bool   `json:"read"`
			CreatedAt  string `json:"created_at"`
			TopicID    int    `json:"topic_id"`
			PostNumber int    `json:"post_number"`
			FancyTitle string `json:"fancy_title"`
			Archetype  string `json:"archetype"`
			Data       struct {
				TopicTitle      string `json:"topic_title"`
				DisplayUsername string `json:"display_username"`
				Archetype       string `json:"archetype"`
				Private         bool   `json:"is_private_message"`
			} `json:"data"`
		} `json:"notifications"`
	}
	if json.Unmarshal(body, &resp) != nil || resp.Notifications == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &NotificationsResult{Items: []Notification{}, Note: "只查最近一页，不标记已读。已过滤私信、聊天和未知类型，未列出不代表已读。"}
	for _, n := range resp.Notifications {
		label := notificationLabels[n.Type]
		if n.ID <= 0 || label == "" || n.Data.Private || n.Archetype == "private_message" || n.Data.Archetype == "private_message" || q.UnreadOnly && n.Read {
			continue
		}
		title := shared.CleanField(n.Data.TopicTitle)
		if title == "" {
			title = shared.PlainTextHTML(n.FancyTitle, 500)
		}
		out.Items = append(out.Items, Notification{
			ID: n.ID, Type: label, Read: n.Read, Title: title, Actor: shared.CleanField(n.Data.DisplayUsername),
			CreatedAt: shared.CleanField(n.CreatedAt), TopicID: n.TopicID, PostNumber: n.PostNumber, URL: topicLink(n.TopicID, n.PostNumber),
		})
		if len(out.Items) == limit {
			break
		}
	}
	text := shared.FormatRows(out.Items, nil, func(n Notification) string {
		state := "未读"
		if n.Read {
			state = "已读"
		}
		line := strings.TrimSpace(fmt.Sprintf("[%s·%s]  %s  %s  %s", state, n.Type, n.Actor, n.Title, shared.LocalTime(n.CreatedAt)))
		if n.URL != "" {
			line += "\n" + n.URL
		}
		return line
	})
	return out, out.Note + "\n" + text, nil
}
