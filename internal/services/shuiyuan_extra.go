package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func (c *Client) fetchShuiyuanUsername(ctx context.Context, auth core.ShuiyuanCredential) (string, error) {
	body, err := c.shuiyuanGet(ctx, auth, "/session/current.json")
	if err != nil {
		if core.IsFailureCode(err, core.ErrDenied) {
			return "", core.NewFailure(core.ErrExpired, core.ServiceShuiyuan)
		}
		return "", err
	}
	var resp struct {
		CurrentUser *struct {
			Username string `json:"username"`
		} `json:"current_user"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.CurrentUser == nil {
		return "", core.NewFailure(core.ErrResponse)
	}
	name := CleanField(resp.CurrentUser.Username)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\?#`) {
		return "", core.NewFailure(core.ErrResponse)
	}
	return name, nil
}

type ShuiyuanTagsQuery struct {
	Query string `json:"query,omitempty" jsonschema:"在本机按标签名筛选，留空按社区常用度列出。"`
	Page  int    `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
	Limit int    `json:"limit,omitempty" jsonschema:"每页条数，1 至 50，默认 30。"`
}

type ShuiyuanTag struct {
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

type ShuiyuanTagsPage struct {
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	NextPage *int          `json:"nextPage,omitempty"`
	Items    []ShuiyuanTag `json:"items"`
}

// ListShuiyuanTags lists public tags from /tags.json, omitting PM-only tags.
func (c *Client) ListShuiyuanTags(ctx context.Context, q ShuiyuanTagsQuery) (*ShuiyuanTagsPage, string, error) {
	page, needle, err := pageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	limit, err := ValidateLimit(q.Limit, 30, 50)
	if err != nil {
		return nil, "", err
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (*ShuiyuanTagsPage, error) {
		body, err := c.shuiyuanGet(ctx, auth, "/tags.json")
		if err != nil {
			return nil, err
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
			return nil, core.NewFailure(core.ErrResponse)
		}
		seen := map[string]bool{}
		matched := make([]ShuiyuanTag, 0, len(resp.Tags))
		for _, t := range resp.Tags {
			if t.PMOnly || t.Count < 0 {
				continue
			}
			name := CleanField(t.Name)
			if name == "" {
				name = CleanField(t.Text)
			}
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			if needle != "" && !strings.Contains(NormalizeSearch(name), needle) {
				continue
			}
			matched = append(matched, ShuiyuanTag{Name: name, Count: t.Count})
		}
		res := &ShuiyuanTagsPage{Total: len(matched), Page: page, Items: []ShuiyuanTag{}}
		start := (page - 1) * limit
		if start < len(matched) {
			res.Items = matched[start:min(len(matched), start+limit)]
		}
		if len(matched) > start+limit {
			res.NextPage = new(page + 1)
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := FormatRows(out.Items, out.NextPage, func(t ShuiyuanTag) string {
		if t.Count > 0 {
			return fmt.Sprintf("%s（%d）", t.Name, t.Count)
		}
		return t.Name
	})
	return out, text, nil
}

// ListShuiyuanTopicsByFilter lists latest topics filtered by either category ID or tag name (mutually exclusive).
func (c *Client) ListShuiyuanTopicsByFilter(ctx context.Context, categoryID int, tag string, pageNum int) (ShuiyuanListResult[ShuiyuanTopicSummary], string, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return c.ListShuiyuanTopics(ctx, categoryID, pageNum)
	}
	if categoryID != 0 {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", core.NewFailure(core.ErrUsage)
	}
	kw, err := ValidateKeyword(tag)
	if err != nil {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", err
	}
	if kw == "." || kw == ".." || strings.ContainsAny(kw, `/\?#`) {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", core.NewFailure(core.ErrUsage)
	}
	page, err := ValidatePage(pageNum)
	if err != nil {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", err
	}
	type pair struct {
		res  ShuiyuanListResult[ShuiyuanTopicSummary]
		text string
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (pair, error) {
		path := fmt.Sprintf("/tag/%s.json?page=%d", url.PathEscape(kw), page-1)
		body, err := c.shuiyuanGet(ctx, auth, path)
		if err != nil {
			return pair{}, err
		}
		var feed struct {
			TopicList *struct {
				Topics        []rawShuiyuanTopic `json:"topics"`
				MoreTopicsURL string             `json:"more_topics_url"`
			} `json:"topic_list"`
		}
		if err := json.Unmarshal(body, &feed); err != nil || feed.TopicList == nil {
			return pair{}, core.NewFailure(core.ErrResponse)
		}
		var next *int
		if feed.TopicList.MoreTopicsURL != "" {
			n := page + 1
			next = &n
		}
		res, text := formatShuiyuanTopics(feed.TopicList.Topics, next, nil)
		return pair{res, text}, nil
	})
	return out.res, out.text, err
}

type ShuiyuanBookmarksQuery struct {
	Page int `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
}

type ShuiyuanBookmark struct {
	ID         int      `json:"id"`
	TopicID    int      `json:"topicId,omitempty"`
	PostNumber int      `json:"postNumber,omitempty"`
	Title      string   `json:"title"`
	Name       string   `json:"name,omitempty"`
	Excerpt    string   `json:"excerpt,omitempty"`
	ReminderAt string   `json:"reminderAt,omitempty"`
	UpdatedAt  string   `json:"updatedAt,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	URL        string   `json:"url"`
}

// ListShuiyuanBookmarks reads the current user's public topic bookmarks, omitting private messages.
func (c *Client) ListShuiyuanBookmarks(ctx context.Context, q ShuiyuanBookmarksQuery) (ShuiyuanListResult[ShuiyuanBookmark], string, error) {
	page, err := ValidatePage(q.Page)
	if err != nil {
		return ShuiyuanListResult[ShuiyuanBookmark]{}, "", err
	}
	res, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (ShuiyuanListResult[ShuiyuanBookmark], error) {
		username, err := c.fetchShuiyuanUsername(ctx, auth)
		if err != nil {
			return ShuiyuanListResult[ShuiyuanBookmark]{}, err
		}
		path := fmt.Sprintf("/u/%s/bookmarks.json?page=%d", url.PathEscape(username), page-1)
		body, err := c.shuiyuanGet(ctx, auth, path)
		if err != nil {
			return ShuiyuanListResult[ShuiyuanBookmark]{}, err
		}
		var resp struct {
			List *struct {
				MoreURL   string `json:"more_bookmarks_url"`
				Bookmarks []struct {
					ID               int           `json:"id"`
					TopicID          int           `json:"topic_id"`
					LinkedPostNumber int           `json:"linked_post_number"`
					Title            string        `json:"title"`
					Name             string        `json:"name"`
					Excerpt          string        `json:"excerpt"`
					ReminderAt       string        `json:"reminder_at"`
					UpdatedAt        string        `json:"updated_at"`
					Archetype        string        `json:"archetype"`
					Deleted          bool          `json:"deleted"`
					Hidden           bool          `json:"hidden"`
					Tags             []shuiyuanTag `json:"tags"`
				} `json:"bookmarks"`
			} `json:"user_bookmark_list"`
		}
		if json.Unmarshal(body, &resp) != nil || resp.List == nil {
			return ShuiyuanListResult[ShuiyuanBookmark]{}, core.NewFailure(core.ErrResponse)
		}
		items := make([]ShuiyuanBookmark, 0, len(resp.List.Bookmarks))
		for _, b := range resp.List.Bookmarks {
			if b.ID <= 0 || b.Deleted || b.Hidden || b.Archetype == "private_message" || b.TopicID <= 0 {
				continue
			}
			var tags []string
			for _, t := range b.Tags {
				if s := string(t); s != "" {
					tags = append(tags, s)
				}
			}
			link := fmt.Sprintf("%s/t/topic/%d", shuiyuanOrigin, b.TopicID)
			if b.LinkedPostNumber > 1 {
				link = fmt.Sprintf("%s/t/topic/%d/%d", shuiyuanOrigin, b.TopicID, b.LinkedPostNumber)
			}
			items = append(items, ShuiyuanBookmark{
				ID:         b.ID,
				TopicID:    b.TopicID,
				PostNumber: b.LinkedPostNumber,
				Title:      CleanField(b.Title),
				Name:       CleanField(b.Name),
				Excerpt:    PlainTextHTML(b.Excerpt, 400),
				ReminderAt: CleanField(b.ReminderAt),
				UpdatedAt:  CleanField(b.UpdatedAt),
				Tags:       tags,
				URL:        link,
			})
		}
		var next *int
		if resp.List.MoreURL != "" {
			n := page + 1
			next = &n
		}
		return ShuiyuanListResult[ShuiyuanBookmark]{Items: items, NextPage: next}, nil
	})
	if err != nil {
		return ShuiyuanListResult[ShuiyuanBookmark]{}, "", err
	}
	text := FormatRows(res.Items, res.NextPage, func(b ShuiyuanBookmark) string {
		line := fmt.Sprintf("[主题 %d] %s", b.TopicID, b.Title)
		if b.PostNumber > 1 {
			line += fmt.Sprintf("（#%d）", b.PostNumber)
		}
		if b.Name != "" {
			line += "  备注：" + b.Name
		}
		if b.ReminderAt != "" {
			line += "  提醒：" + LocalTime(b.ReminderAt)
		}
		if b.Excerpt != "" {
			line += "\n" + b.Excerpt
		}
		return line + "\n" + b.URL
	})
	return res, text, nil
}

type ShuiyuanNotificationsQuery struct {
	UnreadOnly bool `json:"unreadOnly,omitempty" jsonschema:"设为 true 仅列出未读通知，默认返回最近一页全部公开通知。"`
	Limit      int  `json:"limit,omitempty" jsonschema:"最多返回条数，1 至 30，默认 15。"`
}

type ShuiyuanNotification struct {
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

type ShuiyuanNotificationsResult struct {
	Items []ShuiyuanNotification `json:"items"`
	Note  string                 `json:"note"`
}

func shuiyuanNotificationLabel(kind int) string {
	switch kind {
	case 1:
		return "提及"
	case 2:
		return "回复"
	case 3:
		return "引用"
	case 4:
		return "编辑"
	case 5:
		return "点赞"
	case 9:
		return "话题回复"
	case 12:
		return "徽章"
	case 13:
		return "邀请"
	case 14:
		return "通知"
	case 19:
		return "反应/点赞"
	case 20:
		return "书签提醒"
	default:
		return "动态"
	}
}

// ListShuiyuanNotifications reads recent notifications without altering read state.
// Private message notification types (6, 7) are omitted.
func (c *Client) ListShuiyuanNotifications(ctx context.Context, q ShuiyuanNotificationsQuery) (*ShuiyuanNotificationsResult, string, error) {
	limit, err := ValidateLimit(q.Limit, 15, 30)
	if err != nil {
		return nil, "", err
	}
	res, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (*ShuiyuanNotificationsResult, error) {
		body, err := c.shuiyuanGet(ctx, auth, "/notifications.json?recent=true")
		if err != nil {
			return nil, err
		}
		var resp struct {
			Notifications []struct {
				ID         int    `json:"id"`
				Type       int    `json:"notification_type"`
				Read       bool   `json:"read"`
				CreatedAt  string `json:"created_at"`
				TopicID    *int   `json:"topic_id"`
				PostNumber *int   `json:"post_number"`
				FancyTitle string `json:"fancy_title"`
				Data       struct {
					TopicTitle      string `json:"topic_title"`
					DisplayUsername string `json:"display_username"`
				} `json:"data"`
			} `json:"notifications"`
		}
		if json.Unmarshal(body, &resp) != nil || resp.Notifications == nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		out := &ShuiyuanNotificationsResult{
			Items: []ShuiyuanNotification{},
			Note:  "仅返回水源最近一页通知且不修改已读状态，已略去私信类通知。未出现在列表不代表已读。",
		}
		for _, n := range resp.Notifications {
			// Skip private message notifications (6 = private_message, 7 = invited_to_private_message).
			if n.ID <= 0 || n.Type == 6 || n.Type == 7 {
				continue
			}
			if q.UnreadOnly && n.Read {
				continue
			}
			title := CleanField(n.Data.TopicTitle)
			if title == "" {
				title = CleanField(n.FancyTitle)
			}
			item := ShuiyuanNotification{
				ID:        n.ID,
				Type:      shuiyuanNotificationLabel(n.Type),
				Read:      n.Read,
				Title:     title,
				Actor:     CleanField(n.Data.DisplayUsername),
				CreatedAt: CleanField(n.CreatedAt),
			}
			if n.TopicID != nil && *n.TopicID > 0 {
				item.TopicID = *n.TopicID
				if n.PostNumber != nil && *n.PostNumber > 0 {
					item.PostNumber = *n.PostNumber
				}
				if item.PostNumber > 1 {
					item.URL = fmt.Sprintf("%s/t/topic/%d/%d", shuiyuanOrigin, item.TopicID, item.PostNumber)
				} else {
					item.URL = fmt.Sprintf("%s/t/topic/%d", shuiyuanOrigin, item.TopicID)
				}
			}
			out.Items = append(out.Items, item)
			if len(out.Items) >= limit {
				break
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := FormatRows(res.Items, nil, func(n ShuiyuanNotification) string {
		state := "已读"
		if !n.Read {
			state = "未读"
		}
		parts := []string{"[" + state + "·" + n.Type + "]"}
		if n.Actor != "" {
			parts = append(parts, n.Actor)
		}
		if n.Title != "" {
			parts = append(parts, n.Title)
		}
		if n.CreatedAt != "" {
			parts = append(parts, LocalTime(n.CreatedAt))
		}
		line := strings.Join(parts, "  ")
		if n.URL != "" {
			line += "\n" + n.URL
		}
		return line
	})
	return res, res.Note + "\n" + text, nil
}
