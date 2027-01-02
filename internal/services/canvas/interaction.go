package canvas

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

func canvasResult[T any](ctx context.Context, c *Client, run func(string, string) (*T, error)) (*T, string, error) {
	return account.Result(core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, run))
}

type MessageQuery struct {
	Scope        string `json:"scope,omitempty" jsonschema:"inbox、unread、sent 或 archived。"`
	Conversation int    `json:"conversation,omitempty" jsonschema:"指定编号时读取整条会话。"`
	Page         int    `json:"page,omitempty"`
}

type Letter struct {
	ID        int    `json:"id"`
	Author    int    `json:"author_id"`
	CreatedAt string `json:"created_at"`
	Body      string `json:"body"`
}

type Person struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Conversation struct {
	ID           int      `json:"id"`
	Subject      string   `json:"subject"`
	LastMessage  string   `json:"last_message,omitempty"`
	State        string   `json:"workflow_state"`
	Participants []Person `json:"participants,omitempty"`
	Messages     []Letter `json:"messages,omitempty"`
}

type Inbox struct {
	Items []Conversation `json:"items"`
}

func (c *Client) Messages(ctx context.Context, q MessageQuery) (*Inbox, string, error) {
	if q.Scope == "" {
		q.Scope = "inbox"
	}
	if q.Conversation > 0 && (q.Page != 0 || q.Scope != "inbox") || q.Conversation < 0 || q.Page < 0 || !slices.Contains([]string{"inbox", "unread", "sent", "archived"}, q.Scope) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(token, _ string) (*Inbox, error) {
		out := &Inbox{}
		if q.Conversation > 0 {
			var item Conversation
			e := c.Request(ctx, "GET", fmt.Sprintf("%sconversations/%d?auto_mark_as_read=false", canvasAPI, q.Conversation), canvasAuth(token), nil, &item)
			if e != nil {
				return nil, e
			}
			if item.ID != q.Conversation {
				return nil, core.NewFailure(core.ErrResponse)
			}
			out.Items = []Conversation{item}
		} else {
			e := c.Request(ctx, "GET", fmt.Sprintf("%sconversations?scope=%s&page=%d&per_page=30", canvasAPI, q.Scope, max(q.Page, 1)), canvasAuth(token), nil, &out.Items)
			if e != nil {
				return nil, e
			}
		}
		return out, nil
	})
}

type TopicQuery struct {
	Course int `json:"course"`
	Topic  int `json:"topic"`
}

type Reply struct {
	ID        int    `json:"id"`
	Parent    int    `json:"parent,omitempty"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

type Discussion struct {
	Title   string  `json:"title"`
	Text    string  `json:"text"`
	Entries []Reply `json:"entries"`
}

type rawReply struct {
	ID        int
	Author    int    `json:"user_id"`
	CreatedAt string `json:"created_at"`
	Message   string
	Replies   []rawReply
}

func (c *Client) Discussion(ctx context.Context, q TopicQuery) (*Discussion, string, error) {
	if q.Course <= 0 || q.Topic <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(token, _ string) (*Discussion, error) {
		target := fmt.Sprintf("%scourses/%d/discussion_topics/%d", canvasAPI, q.Course, q.Topic)
		var topic struct {
			ID             int
			Title, Message string
		}
		var view struct {
			Participants []struct {
				ID   int
				Name string `json:"display_name"`
			}
			View []rawReply
		}
		if e := c.Request(ctx, "GET", target, canvasAuth(token), nil, &topic); e != nil {
			return nil, e
		}
		if topic.ID != q.Topic {
			return nil, core.NewFailure(core.ErrResponse)
		}
		if e := c.Request(ctx, "GET", target+"/view", canvasAuth(token), nil, &view); e != nil {
			return nil, e
		}
		names := map[int]string{}
		for _, p := range view.Participants {
			names[p.ID] = p.Name
		}
		out := &Discussion{topic.Title, canvasPlainText(topic.Message, 40000), []Reply{}}
		var visit func([]rawReply, int)
		visit = func(items []rawReply, parent int) {
			for _, r := range items {
				out.Entries = append(out.Entries, Reply{r.ID, parent, names[r.Author], canvasPlainText(r.Message, 40000), r.CreatedAt})
				visit(r.Replies, r.ID)
			}
		}
		visit(view.View, 0)
		return out, nil
	})
}

type Todo struct {
	Type       string `json:"type"`
	Course     int    `json:"course_id"`
	Context    string `json:"context_name"`
	Title      string `json:"title,omitempty"`
	Assignment *struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		Due  string `json:"due_at,omitempty"`
	} `json:"assignment,omitempty"`
}

type Tasks struct {
	Items []Todo `json:"items"`
}

func (c *Client) Todo(ctx context.Context, _ struct{}) (*Tasks, string, error) {
	return canvasResult(ctx, c, func(token, _ string) (*Tasks, error) {
		out := &Tasks{[]Todo{}}
		e := walkCanvas(ctx, c, token, "users/self/todo", func(x Todo) (bool, error) { out.Items = append(out.Items, x); return true, nil })
		return out, e
	})
}

type CourseID struct {
	Course int `json:"course"`
}

type Total struct {
	Current      *float64 `json:"current_score"`
	Final        *float64 `json:"final_score"`
	CurrentGrade string   `json:"current_grade,omitempty"`
	FinalGrade   string   `json:"final_grade,omitempty"`
}

func (c *Client) Total(ctx context.Context, q CourseID) (*Total, string, error) {
	if q.Course <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(token, _ string) (*Total, error) {
		var results []struct{ Grades *Total }
		e := c.Request(ctx, "GET", canvasAPI+"courses/"+strconv.Itoa(q.Course)+"/enrollments?user_id=self&type[]=StudentEnrollment", canvasAuth(token), nil, &results)
		if e != nil {
			return nil, e
		}
		for _, it := range results {
			if it.Grades != nil {
				return it.Grades, nil
			}
		}
		return nil, core.NewFailure(core.ErrNotFound)
	})
}
