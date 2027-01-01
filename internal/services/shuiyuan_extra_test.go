package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestShuiyuanTagsBookmarksAndNotifications(t *testing.T) {
	ctx := t.Context()
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()})
	if err := c.Store.SaveShuiyuan(ctx, core.ShuiyuanCredential{Key: "sy-secret-key", ClientID: "sy-client"}); err != nil {
		t.Fatal(err)
	}
	c.HTTP = &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "shuiyuan.sjtu.edu.cn" || r.Header.Get("User-Api-Key") != "sy-secret-key" {
			t.Fatalf("unexpected shuiyuan request: %s", r.URL.String())
		}
		switch r.URL.Path {
		case "/tags.json":
			return jsonResp(200, `{"tags":[
				{"id":9,"name":"经验分享","count":1322,"pm_only":false},
				{"id":10,"name":"私信标签","count":5,"pm_only":true},
				{"id":42,"name":"历史","count":165,"pm_only":false}
			]}`), nil
		case "/tag/经验分享.json":
			return jsonResp(200, `{"topic_list":{"topics":[
				{"id":546427,"title":"交大生存手册2.0","posts_count":128,"archetype":"regular","tags":[{"name":"经验分享"}]},
				{"id":999,"title":"secret-pm","archetype":"private_message"}
			],"more_topics_url":"/tag/经验分享?page=1"}}`), nil
		case "/session/current.json":
			return jsonResp(200, `{"current_user":{"username":"alice"}}`), nil
		case "/u/alice/bookmarks.json":
			return jsonResp(200, `{"user_bookmark_list":{"bookmarks":[
				{"id":1,"topic_id":546427,"linked_post_number":1,"title":"交大生存手册2.0","name":"稍后细读","excerpt":"<p>精选内容</p>","archetype":"regular","tags":[{"name":"经验分享"}]},
				{"id":2,"topic_id":888,"title":"secret-pm-bookmark","archetype":"private_message"},
				{"id":3,"topic_id":777,"title":"deleted-bookmark","deleted":true}
			]}}`), nil
		case "/notifications.json":
			return jsonResp(200, `{"notifications":[
				{"id":10,"notification_type":2,"read":false,"created_at":"2026-12-30T10:00:00Z","topic_id":546427,"post_number":5,"data":{"topic_title":"交大生存手册2.0","display_username":"bob"}},
				{"id":11,"notification_type":6,"read":false,"created_at":"2026-12-30T10:01:00Z","topic_id":999,"data":{"topic_title":"secret-pm-notif","display_username":"eve"}},
				{"id":12,"notification_type":5,"read":true,"created_at":"2026-12-30T09:00:00Z","topic_id":546427,"post_number":1,"data":{"topic_title":"交大生存手册2.0","display_username":"carol"}}
			]}`), nil
		default:
			t.Fatalf("unexpected shuiyuan route: %s", r.URL.Path)
			return nil, nil
		}
	})}

	// 1. Tags
	tags, tagText, err := c.ListShuiyuanTags(ctx, ShuiyuanTagsQuery{Query: "经验"})
	if err != nil || tags.Total != 1 || len(tags.Items) != 1 || tags.Items[0].Name != "经验分享" || tags.Items[0].Count != 1322 {
		t.Fatalf("tags: %+v err=%v", tags, err)
	}
	if strings.Contains(tagText, "私信标签") {
		t.Fatalf("pm_only tag leaked: %s", tagText)
	}

	// 2. Tag-filtered topics (and mutual exclusion with category)
	if _, _, err := c.ListShuiyuanTopicsByFilter(ctx, 23, "经验分享", 1); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected ErrUsage when both category and tag are set, got %v", err)
	}
	topics, topicText, err := c.ListShuiyuanTopicsByFilter(ctx, 0, "经验分享", 1)
	if err != nil || len(topics.Items) != 1 || topics.Items[0].ID != 546427 || topics.NextPage == nil || *topics.NextPage != 2 {
		t.Fatalf("tag topics: %+v err=%v", topics, err)
	}
	if strings.Contains(topicText, "secret-pm") {
		t.Fatalf("pm topic leaked")
	}

	// 3. Bookmarks
	bms, bmText, err := c.ListShuiyuanBookmarks(ctx, ShuiyuanBookmarksQuery{Page: 1})
	if err != nil || len(bms.Items) != 1 || bms.Items[0].TopicID != 546427 || bms.Items[0].Name != "稍后细读" {
		t.Fatalf("bookmarks: %+v err=%v", bms, err)
	}
	if strings.Contains(bmText, "secret-pm-bookmark") || strings.Contains(bmText, "deleted-bookmark") {
		t.Fatalf("private/deleted bookmark leaked: %s", bmText)
	}

	// 4. Notifications
	notifs, notifText, err := c.ListShuiyuanNotifications(ctx, ShuiyuanNotificationsQuery{UnreadOnly: true})
	if err != nil || len(notifs.Items) != 1 || notifs.Items[0].ID != 10 || notifs.Items[0].Type != "回复" {
		t.Fatalf("notifications: %+v err=%v", notifs, err)
	}
	raw, _ := json.Marshal([]any{tags, topics, bms, notifs})
	for _, secret := range []string{"sy-secret-key", "secret-pm-notif", "secret-pm-bookmark"} {
		if strings.Contains(string(raw)+tagText+topicText+bmText+notifText, secret) {
			t.Fatalf("secret leaked: %s", secret)
		}
	}
}
