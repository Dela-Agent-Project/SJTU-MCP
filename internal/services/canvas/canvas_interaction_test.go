package canvas

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasDiscussionThreadAndPagination(t *testing.T) {
	calls := 0
	topicPayload := `{
		"id": 77,
		"title": "  期中复习\u202e讨论  ",
		"message": "<p>请看 <b>重点</b></p><script>alert(1)</script><a href=\"https://oc.sjtu.edu.cn/?token=secret-link\">https://oc.sjtu.edu.cn/?token=secret-link</a>"
	}`
	viewPayload := `{
		"participants": [
			{"id": 10, "display_name": "张三\u001b[31m", "email": "secret-email@sjtu.edu.cn", "login_id": "secret-stu-id", "avatar_image_url": "https://oc.sjtu.edu.cn/secret-avatar.png"},
			{"id": 20, "display_name": "助教李四", "sis_user_id": "secret-sis"}
		],
		"view": [
			{
				"id": 101, "user_id": 10, "created_at": "2026-12-28T22:00:00Z",
				"message": "<p>第一条</p>",
				"replies": [
					{
						"id": 102, "user_id": 20, "created_at": "2026-12-29T01:30:00Z",
						"message": "<p>嵌套回复</p><script>bad()</script>"
					}
				]
			},
			{
				"id": 103, "user_id": 10, "created_at": "not-rfc3339\u001b[0m",
				"message": "<p>第三条</p>"
			}
		]
	}`
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.RequestURI() {
		case "/api/v1/courses/93095/discussion_topics/77":
			return servicetest.JSON(200, topicPayload), nil
		case "/api/v1/courses/93095/discussion_topics/77/view":
			return servicetest.JSON(200, viewPayload), nil
		default:
			t.Fatalf("unexpected request: %s", r.URL.RequestURI())
			return nil, nil
		}
	})

	for _, bad := range []CanvasDiscussionQuery{
		{Course: 0, Topic: 77},
		{Course: 93095, Topic: 0},
		{Course: -1, Topic: 77},
		{Course: 93095, Topic: 77, Page: -1},
		{Course: 93095, Topic: 77, Page: 10001},
		{Course: 93095, Topic: 77, Limit: -1},
		{Course: 93095, Topic: 77, Limit: 101},
	} {
		if _, _, err := c.GetCanvasDiscussion(t.Context(), bad); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatalf("bad query %+v: err=%v calls=%d", bad, err, calls)
		}
	}

	got, text, err := c.GetCanvasDiscussion(t.Context(), CanvasDiscussionQuery{Course: 93095, Topic: 77, Page: 1, Limit: 2})
	if err != nil {
		t.Fatalf("GetCanvasDiscussion page 1: %v", err)
	}
	if calls != 2 || got.Title != "期中复习讨论" || got.TotalReplies != 3 || got.Page != 1 || got.NextPage == nil || *got.NextPage != 2 || len(got.Replies) != 2 {
		t.Fatalf("unexpected page 1: %+v", got)
	}
	if got.Replies[0].ID != 101 || got.Replies[0].ParentID != 0 || got.Replies[0].Author != "张三" || got.Replies[0].CreatedAt != "2026-12-29T06:00:00+08:00" {
		t.Fatalf("unexpected reply 0: %+v", got.Replies[0])
	}
	if got.Replies[1].ID != 102 || got.Replies[1].ParentID != 101 || got.Replies[1].Author != "助教李四" || got.Replies[1].Text != "嵌套回复" {
		t.Fatalf("unexpected reply 1: %+v", got.Replies[1])
	}
	if strings.Contains(got.Text, "alert(1)") || strings.Contains(got.Text, "secret-link") {
		t.Fatalf("unsanitized topic text: %s", got.Text)
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{"secret-email", "secret-stu-id", "secret-avatar", "secret-sis", "\x1b[", "\u202e"} {
		if strings.Contains(text+string(raw), secret) {
			t.Fatalf("leaked %q in output: %s %s", secret, text, raw)
		}
	}
	for _, want := range []string{"期中复习讨论", "[#101]", "[#102] 回复 #101", "回复共 3 条", "--page 2"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in text:\n%s", want, text)
		}
	}

	got2, text2, err := c.GetCanvasDiscussion(t.Context(), CanvasDiscussionQuery{Course: 93095, Topic: 77, Page: 2, Limit: 2})
	if err != nil || got2.NextPage != nil || len(got2.Replies) != 1 || got2.Replies[0].CreatedAt != "not-rfc3339" {
		t.Fatalf("unexpected page 2: %+v err=%v", got2, err)
	}
	if !strings.Contains(text2, "[#103]") || strings.Contains(text2, "--page ") {
		t.Fatalf("unexpected page 2 text:\n%s", text2)
	}

	// Empty discussion gives friendly text.
	viewPayload = `{"participants":[],"view":[]}`
	empty, emptyText, err := c.GetCanvasDiscussion(t.Context(), CanvasDiscussionQuery{Course: 93095, Topic: 77})
	if err != nil || empty.TotalReplies != 0 || empty.NextPage != nil || len(empty.Replies) != 0 || !strings.Contains(emptyText, "暂无回复") {
		t.Fatalf("unexpected empty discussion: %+v %q err=%v", empty, emptyText, err)
	}

	// Topic ID mismatch fails closed.
	topicPayload = `{"id": 999, "title": "other", "message": ""}`
	if _, _, err := c.GetCanvasDiscussion(t.Context(), CanvasDiscussionQuery{Course: 93095, Topic: 77}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatalf("expected ErrResponse for mismatched topic ID, got %v", err)
	}
}

func TestCanvasDiscussionDepthLimit(t *testing.T) {
	// Build a tree deeper than maxDiscussionDepth (40 levels).
	var node map[string]any
	for i := 40; i >= 1; i-- {
		r := map[string]any{"id": i, "user_id": 1, "message": "deep"}
		if node != nil {
			r["replies"] = []map[string]any{node}
		}
		node = r
	}
	viewBytes, _ := json.Marshal(map[string]any{
		"participants": []map[string]any{{"id": 1, "display_name": "学生"}},
		"view":         []map[string]any{node},
	})
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/view") {
			return servicetest.JSON(200, string(viewBytes)), nil
		}
		return servicetest.JSON(200, `{"id": 5, "title": "深层讨论", "message": "root"}`), nil
	})

	got, text, err := c.GetCanvasDiscussion(t.Context(), CanvasDiscussionQuery{Course: 93095, Topic: 5, Limit: 100})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Truncated || got.TotalReplies != maxDiscussionDepth || !strings.Contains(text, "截断") {
		t.Fatalf("expected truncation at depth %d, got total=%d truncated=%v text=%s", maxDiscussionDepth, got.TotalReplies, got.Truncated, text)
	}
}

func TestCanvasConversationsListAndSingle(t *testing.T) {
	calls := 0
	longBody := strings.Repeat("正", 8100)
	longSummary := strings.Repeat("摘", 600)
	linkHeader := `<https://oc.sjtu.edu.cn/api/v1/conversations?scope=unread&page=2&per_page=30>; rel="next"`
	listPayload := `[{
		"id": 501,
		"subject": "课程通知\u001b[32m",
		"last_message": "` + longSummary + `",
		"workflow_state": "unread",
		"participants": [{"id": 1, "name": "王老师", "email": "secret-teacher@sjtu.edu.cn", "avatar_url": "https://oc.sjtu.edu.cn/secret-av.png"}]
	}]`
	singlePayload := `{
		"id": 501,
		"subject": "课程通知",
		"workflow_state": "unread",
		"participants": [
			{"id": 1, "name": "王老师", "email": "secret-teacher@sjtu.edu.cn", "avatar_url": "https://oc.sjtu.edu.cn/secret-av.png"},
			{"id": 2, "name": "我"}
		],
		"messages": [
			{"id": 9001, "author_id": 1, "created_at": "2026-12-28T22:00:00Z", "body": "` + longBody + `"}
		]
	}`
	var seenAutoMark string
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.Path {
		case "/api/v1/conversations":
			if r.URL.Query().Get("per_page") != "30" {
				t.Fatalf("unexpected per_page: %s", r.URL.RawQuery)
			}
			resp := servicetest.JSON(200, listPayload)
			if linkHeader != "" {
				resp.Header.Set("Link", linkHeader)
			}
			return resp, nil
		case "/api/v1/conversations/501":
			seenAutoMark = r.URL.Query().Get("auto_mark_as_read")
			return servicetest.JSON(200, singlePayload), nil
		default:
			t.Fatalf("unexpected request: %s", r.URL.String())
			return nil, nil
		}
	})

	for _, bad := range []CanvasConversationsQuery{
		{Scope: "invalid"},
		{Conversation: -1},
		{Page: -1},
		{Page: 10001},
		{Conversation: 501, Scope: "unread"},
		{Conversation: 501, Scope: "sent"},
		{Conversation: 501, Scope: "archived"},
		{Conversation: 501, Page: 1},
	} {
		if _, _, err := c.GetCanvasConversations(t.Context(), bad); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatalf("bad query %+v: err=%v calls=%d", bad, err, calls)
		}
	}

	// List mode with Link nextPage.
	list, listText, err := c.GetCanvasConversations(t.Context(), CanvasConversationsQuery{Scope: "unread"})
	if err != nil {
		t.Fatalf("list conversations: %v", err)
	}
	if list.Scope != "unread" || list.Page != 1 || list.NextPage == nil || *list.NextPage != 2 || len(list.Items) != 1 {
		t.Fatalf("unexpected list result: %+v", list)
	}
	if utf8.RuneCountInString(list.Items[0].LastMessage) != 501 { // 500 runes + ellipsis
		t.Fatalf("expected last_message capped at 500 runes + ellipsis, got %d", utf8.RuneCountInString(list.Items[0].LastMessage))
	}
	if !strings.Contains(listText, "[未读]") || !strings.Contains(listText, "--scope unread --page 2") {
		t.Fatalf("unexpected list text:\n%s", listText)
	}
	rawList, _ := json.Marshal(list)
	for _, secret := range []string{"secret-teacher", "secret-av", "\x1b["} {
		if strings.Contains(listText+string(rawList), secret) {
			t.Fatalf("leaked %q in list output", secret)
		}
	}

	// Foreign Link header is rejected.
	linkHeader = `<https://evil.example/api/v1/conversations?page=2>; rel="next"`
	if _, _, err := c.GetCanvasConversations(t.Context(), CanvasConversationsQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatalf("expected ErrResponse on foreign Link, got %v", err)
	}

	// Empty list gives friendly message.
	linkHeader = ""
	listPayload = `[]`
	empty, emptyText, err := c.GetCanvasConversations(t.Context(), CanvasConversationsQuery{Scope: "archived", Page: 2})
	if err != nil || empty.NextPage != nil || len(empty.Items) != 0 || !strings.Contains(emptyText, "没有站内信") {
		t.Fatalf("unexpected empty list: %+v %q err=%v", empty, emptyText, err)
	}

	// Single conversation mode allows omitted or explicit "inbox" scope and sends auto_mark_as_read=false.
	for _, scope := range []string{"", "inbox"} {
		seenAutoMark = ""
		conv, convText, err := c.GetCanvasConversations(t.Context(), CanvasConversationsQuery{Scope: scope, Conversation: 501})
		if err != nil {
			t.Fatalf("single conversation (scope=%q): %v", scope, err)
		}
		if seenAutoMark != "false" {
			t.Fatalf("expected auto_mark_as_read=false, got %q", seenAutoMark)
		}
		if len(conv.Items) != 1 || conv.Items[0].ID != 501 || len(conv.Items[0].Messages) != 1 {
			t.Fatalf("unexpected conversation: %+v", conv)
		}
		msg := conv.Items[0].Messages[0]
		if msg.Author != "王老师" || msg.CreatedAt != "2026-12-29T06:00:00+08:00" || utf8.RuneCountInString(msg.Body) != 8001 {
			t.Fatalf("unexpected message: author=%q created=%q len=%d", msg.Author, msg.CreatedAt, utf8.RuneCountInString(msg.Body))
		}
		if !strings.Contains(convText, "王老师") || !strings.Contains(convText, "保留未读状态") {
			t.Fatalf("unexpected single text:\n%s", convText)
		}
		rawConv, _ := json.Marshal(conv)
		for _, secret := range []string{"secret-teacher", "secret-av"} {
			if strings.Contains(convText+string(rawConv), secret) {
				t.Fatalf("leaked %q in conversation output", secret)
			}
		}
	}

	// Empty messages inside a conversation.
	singlePayload = `{"id": 501, "subject": "", "workflow_state": "read", "participants": [], "messages": []}`
	emptyConv, emptyConvText, err := c.GetCanvasConversations(t.Context(), CanvasConversationsQuery{Conversation: 501})
	if err != nil || len(emptyConv.Items[0].Messages) != 0 || !strings.Contains(emptyConvText, "暂无消息") {
		t.Fatalf("unexpected empty conversation: %+v %q err=%v", emptyConv, emptyConvText, err)
	}

	// Mismatched conversation ID fails closed.
	singlePayload = `{"id": 999, "subject": "other"}`
	if _, _, err := c.GetCanvasConversations(t.Context(), CanvasConversationsQuery{Conversation: 501}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatalf("expected ErrResponse on conversation ID mismatch, got %v", err)
	}
}
