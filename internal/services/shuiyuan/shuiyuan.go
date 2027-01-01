package shuiyuan

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const shuiyuanOrigin = "https://shuiyuan.sjtu.edu.cn"

func shuiyuanHeaders(auth core.ShuiyuanCredential) map[string]string {
	return map[string]string{
		"User-Api-Key":       auth.Key,
		"User-Api-Client-Id": auth.ClientID,
	}
}

// ShuiyuanChallenge represents one single-use RSA-2048 OAEP authorization session.
type ShuiyuanChallenge struct {
	URL        string
	privateKey *rsa.PrivateKey
	clientID   string
	nonce      string
}

// NewShuiyuanAuthorization generates a fresh RSA-2048 OAEP read-only authorization challenge.
func NewShuiyuanAuthorization() (*ShuiyuanChallenge, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, core.NewFailure(core.ErrUnexpected)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, core.NewFailure(core.ErrUnexpected)
	}
	pubPEM := strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubDER,
	})))
	cidBytes := make([]byte, 16)
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(cidBytes); err != nil {
		return nil, core.NewFailure(core.ErrUnexpected)
	}
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, core.NewFailure(core.ErrUnexpected)
	}
	clientID := hex.EncodeToString(cidBytes)
	nonce := hex.EncodeToString(nonceBytes)

	u, _ := url.Parse(shuiyuanOrigin + "/user-api-key/new")
	q := url.Values{
		"application_name": {core.DisplayName},
		"scopes":           {"read"},
		"padding":          {"oaep"},
		"client_id":        {clientID},
		"nonce":            {nonce},
		"public_key":       {pubPEM},
	}
	u.RawQuery = q.Encode()
	return &ShuiyuanChallenge{
		URL:        u.String(),
		privateKey: priv,
		clientID:   clientID,
		nonce:      nonce,
	}, nil
}

// Decode decrypts and validates the base64 OAEP payload pasted from Shuiyuan.
func (ch *ShuiyuanChallenge) Decode(ciphertext string) (core.ShuiyuanCredential, error) {
	if ch == nil || ch.privateKey == nil {
		return core.ShuiyuanCredential{}, core.NewFailure(core.ErrAuthorization)
	}
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, ciphertext)
	raw, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return core.ShuiyuanCredential{}, core.NewFailure(core.ErrAuthorization)
	}
	// Discourse User API Key uses RSA-OAEP with SHA-1.
	plain, err := rsa.DecryptOAEP(sha1.New(), rand.Reader, ch.privateKey, raw, nil)
	if err != nil {
		return core.ShuiyuanCredential{}, core.NewFailure(core.ErrAuthorization)
	}
	var payload struct {
		Key   string `json:"key"`
		Nonce string `json:"nonce"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil || payload.Nonce != ch.nonce || payload.Key == "" {
		return core.ShuiyuanCredential{}, core.NewFailure(core.ErrAuthorization)
	}
	cred, err := core.ValidateShuiyuan(core.ShuiyuanCredential{Key: payload.Key, ClientID: ch.clientID})
	if err != nil {
		return core.ShuiyuanCredential{}, core.NewFailure(core.ErrAuthorization)
	}
	return cred, nil
}

func (c *Client) shuiyuanGet(ctx context.Context, auth core.ShuiyuanCredential, relPath string) ([]byte, error) {
	base, _ := url.Parse(shuiyuanOrigin)
	ref, err := url.Parse(relPath)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	target := base.ResolveReference(ref)
	origin := strings.ToLower(target.Scheme) + "://" + strings.ToLower(target.Host)
	if origin != shuiyuanOrigin || target.User != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	body, _, err := c.GetJSON(ctx, target, shuiyuanHeaders(auth))
	return body, err
}

// CheckShuiyuan verifies a Shuiyuan User API Key online.
func (c *Client) CheckShuiyuan(ctx context.Context, auth core.ShuiyuanCredential) error {
	_, err := c.currentUsername(ctx, auth)
	return err
}

func (c *Client) currentUsername(ctx context.Context, auth core.ShuiyuanCredential) (string, error) {
	body, err := c.shuiyuanGet(ctx, auth, "/session/current.json")
	if err != nil {
		if core.IsFailureCode(err, core.ErrDenied) {
			return "", core.NewFailure(core.ErrExpired, core.ServiceShuiyuan)
		}
		return "", err
	}
	var resp struct {
		CurrentUser struct {
			Username string `json:"username"`
		} `json:"current_user"`
	}
	if json.Unmarshal(body, &resp) != nil || !validSegment(resp.CurrentUser.Username) {
		return "", core.NewFailure(core.ErrResponse)
	}
	return resp.CurrentUser.Username, nil
}

func validSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\?#") && shared.CleanField(value) == value
}

// RevokeShuiyuan revokes the remote Discourse User API Key.
func (c *Client) RevokeShuiyuan(ctx context.Context, auth core.ShuiyuanCredential) error {
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, shuiyuanOrigin+"/user-api-key/revoke", nil)
	if err != nil {
		return core.NewFailure(core.ErrRevoke)
	}
	for k, v := range shuiyuanHeaders(auth) {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTPClient().Do(req)
	if err != nil {
		return core.NewFailure(core.ErrRevoke)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return core.NewFailure(core.ErrRevoke)
	}
	return nil
}

// ShuiyuanCategory is a Discourse forum category.
type ShuiyuanCategory struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	Slug             string `json:"slug"`
	ParentCategoryID *int   `json:"parent_category_id,omitempty"`
}

func (c *Client) fetchShuiyuanCategories(ctx context.Context, auth core.ShuiyuanCredential) ([]ShuiyuanCategory, error) {
	body, err := c.shuiyuanGet(ctx, auth, "/site.json")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Categories []ShuiyuanCategory `json:"categories"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	out := make([]ShuiyuanCategory, 0, len(resp.Categories))
	for _, cat := range resp.Categories {
		if cat.ID <= 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		cat.Name = shared.CleanField(cat.Name)
		cat.Slug = shared.CleanField(cat.Slug)
		out = append(out, cat)
	}
	return out, nil
}

type shuiyuanTag string

func (t *shuiyuanTag) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		*t = shuiyuanTag(shared.CleanField(str))
		return nil
	}
	var obj struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	*t = shuiyuanTag(shared.CleanField(obj.Name))
	return nil
}

type rawShuiyuanTopic struct {
	ID           int           `json:"id"`
	Title        string        `json:"title"`
	CategoryID   *int          `json:"category_id"`
	PostsCount   *int          `json:"posts_count"`
	LastPostedAt string        `json:"last_posted_at"`
	Archetype    string        `json:"archetype"`
	Tags         []shuiyuanTag `json:"tags"`
}

// ShuiyuanTopicSummary is a projected Shuiyuan forum topic.
type ShuiyuanTopicSummary struct {
	ID        int      `json:"id"`
	Title     string   `json:"title"`
	Category  *int     `json:"category,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	Posts     *int     `json:"posts,omitempty"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
	Excerpt   string   `json:"excerpt,omitempty"`
	URL       string   `json:"url"`
}

// ShuiyuanListResult wraps paginated topic or category items.
type ShuiyuanListResult[T any] struct {
	Items    []T  `json:"items"`
	NextPage *int `json:"nextPage,omitempty"`
}

func tagNames(tags []shuiyuanTag) []string {
	var names []string
	for _, tag := range tags {
		if tag != "" {
			names = append(names, string(tag))
		}
	}
	return names
}

func formatShuiyuanTopics(rows []rawShuiyuanTopic, nextPage *int, blurbs map[int]string) (ShuiyuanListResult[ShuiyuanTopicSummary], string) {
	items := make([]ShuiyuanTopicSummary, 0, len(rows))
	for _, r := range rows {
		if r.ID <= 0 || r.Archetype == "private_message" {
			continue
		}
		items = append(items, ShuiyuanTopicSummary{
			ID:        r.ID,
			Title:     shared.CleanField(r.Title),
			Category:  r.CategoryID,
			Tags:      tagNames(r.Tags),
			Posts:     r.PostsCount,
			UpdatedAt: shared.CleanField(r.LastPostedAt),
			Excerpt:   blurbs[r.ID],
			URL:       fmt.Sprintf("%s/t/topic/%d", shuiyuanOrigin, r.ID),
		})
	}
	res := ShuiyuanListResult[ShuiyuanTopicSummary]{Items: items, NextPage: nextPage}
	text := shared.FormatRows(res.Items, res.NextPage, func(t ShuiyuanTopicSummary) string {
		posts := ""
		if t.Posts != nil {
			posts = fmt.Sprintf("（%d 楼）", *t.Posts)
		}
		excerpt := ""
		if t.Excerpt != "" {
			excerpt = "\n" + t.Excerpt
		}
		return fmt.Sprintf("%d  %s%s%s", t.ID, t.Title, posts, excerpt)
	})
	return res, text
}

// ListShuiyuanCategories lists readable categories on Shuiyuan.
func (c *Client) ListShuiyuanCategories(ctx context.Context) (ShuiyuanListResult[ShuiyuanCategory], string, error) {
	items, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) ([]ShuiyuanCategory, error) {
		return c.fetchShuiyuanCategories(ctx, auth)
	})
	if err != nil {
		return ShuiyuanListResult[ShuiyuanCategory]{}, "", err
	}
	res := ShuiyuanListResult[ShuiyuanCategory]{Items: items}
	text := shared.FormatRows(res.Items, nil, func(cat ShuiyuanCategory) string {
		return fmt.Sprintf("%d  %s", cat.ID, cat.Name)
	})
	return res, text, nil
}

type TopicsQuery struct {
	Category int    `json:"category,omitempty" jsonschema:"水源分类编号，与 tag 互斥"`
	Tag      string `json:"tag,omitempty" jsonschema:"来自 list_shuiyuan_tags 的标签名，与 category 互斥"`
	Page     int    `json:"page,omitempty" jsonschema:"从 1 开始的页码"`
}

func (c *Client) ListShuiyuanTopics(ctx context.Context, q TopicsQuery) (ShuiyuanListResult[ShuiyuanTopicSummary], string, error) {
	if q.Category < 0 || q.Category != 0 && q.Tag != "" {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", core.NewFailure(core.ErrUsage)
	}
	if q.Tag != "" {
		tag, err := shared.ValidateKeyword(q.Tag)
		if err != nil || !validSegment(tag) {
			return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", core.NewFailure(core.ErrUsage)
		}
		q.Tag = tag
	}
	page, err := shared.ValidatePage(q.Page)
	if err != nil {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", err
	}
	type pair struct {
		res  ShuiyuanListResult[ShuiyuanTopicSummary]
		text string
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (pair, error) {
		path := "/latest.json"
		if q.Tag != "" {
			path = "/tag/" + url.PathEscape(q.Tag) + ".json"
		} else if q.Category > 0 {
			cats, err := c.fetchShuiyuanCategories(ctx, auth)
			if err != nil {
				return pair{}, err
			}
			slug := ""
			for _, cat := range cats {
				if cat.ID == q.Category {
					slug = cat.Slug
					break
				}
			}
			if slug == "" || slug == "." || slug == ".." {
				return pair{}, core.NewFailure(core.ErrNotFound)
			}
			path = fmt.Sprintf("/c/%s/%d.json", url.PathEscape(slug), q.Category)
		}
		body, err := c.shuiyuanGet(ctx, auth, fmt.Sprintf("%s?page=%d", path, page-1))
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

// SearchShuiyuanTopics searches Shuiyuan topics and post blurbs.
func (c *Client) SearchShuiyuanTopics(ctx context.Context, queryText string, pageNum int) (ShuiyuanListResult[ShuiyuanTopicSummary], string, error) {
	kw, err := shared.ValidateKeyword(queryText)
	if err != nil {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", err
	}
	page, err := shared.ValidatePage(pageNum)
	if err != nil {
		return ShuiyuanListResult[ShuiyuanTopicSummary]{}, "", err
	}
	type pair struct {
		res  ShuiyuanListResult[ShuiyuanTopicSummary]
		text string
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (pair, error) {
		params := url.Values{"q": {kw}, "page": {strconv.Itoa(page)}}
		body, err := c.shuiyuanGet(ctx, auth, "/search.json?"+params.Encode())
		if err != nil {
			return pair{}, err
		}
		var resp struct {
			Topics []rawShuiyuanTopic `json:"topics"`
			Posts  []struct {
				TopicID int    `json:"topic_id"`
				Blurb   string `json:"blurb"`
			} `json:"posts"`
			Grouped *struct {
				MoreFullPageResults bool `json:"more_full_page_results"`
			} `json:"grouped_search_result"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return pair{}, core.NewFailure(core.ErrResponse)
		}
		blurbs := map[int]string{}
		for _, p := range resp.Posts {
			if p.TopicID > 0 && p.Blurb != "" && blurbs[p.TopicID] == "" {
				blurbs[p.TopicID] = shared.PlainTextHTML(p.Blurb, 400)
			}
		}
		var next *int
		if resp.Grouped != nil && resp.Grouped.MoreFullPageResults {
			n := page + 1
			next = &n
		}
		res, text := formatShuiyuanTopics(resp.Topics, next, blurbs)
		return pair{res, text}, nil
	})
	return out.res, out.text, err
}

// ShuiyuanPost is a single visible post within a topic.
type ShuiyuanPost struct {
	Number    int    `json:"number"`
	Author    string `json:"author,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	Text      string `json:"text"`
}

// ShuiyuanTopicResult is the paginated content of a topic.
type ShuiyuanTopicResult struct {
	Title    string         `json:"title"`
	URL      string         `json:"url"`
	Items    []ShuiyuanPost `json:"items"`
	NextPage *int           `json:"nextPage"`
}

type rawShuiyuanPost struct {
	ID         int     `json:"id"`
	PostNumber int     `json:"post_number"`
	Username   string  `json:"username"`
	CreatedAt  string  `json:"created_at"`
	Cooked     string  `json:"cooked"`
	DeletedAt  *string `json:"deleted_at"`
	Hidden     bool    `json:"hidden"`
}

// ReadShuiyuanTopic reads paginated posts from a public Shuiyuan topic.
func (c *Client) ReadShuiyuanTopic(ctx context.Context, topicID, pageNum, limitNum int) (ShuiyuanTopicResult, string, error) {
	if topicID <= 0 {
		return ShuiyuanTopicResult{}, "", core.NewFailure(core.ErrUsage)
	}
	page, err := shared.ValidatePage(pageNum)
	if err != nil {
		return ShuiyuanTopicResult{}, "", err
	}
	limit, err := shared.ValidateLimit(limitNum, 10, 20)
	if err != nil {
		return ShuiyuanTopicResult{}, "", err
	}
	res, err := core.WithCredential(ctx, c.Store, core.ServiceShuiyuan, core.ValidateShuiyuan, func(auth core.ShuiyuanCredential, _ string) (ShuiyuanTopicResult, error) {
		body, err := c.shuiyuanGet(ctx, auth, fmt.Sprintf("/t/%d.json", topicID))
		if err != nil {
			return ShuiyuanTopicResult{}, err
		}
		var raw struct {
			rawShuiyuanTopic
			PostStream *struct {
				Stream []int             `json:"stream"`
				Posts  []rawShuiyuanPost `json:"posts"`
			} `json:"post_stream"`
		}
		if err := json.Unmarshal(body, &raw); err != nil || raw.PostStream == nil {
			return ShuiyuanTopicResult{}, core.NewFailure(core.ErrResponse)
		}
		if raw.ID != topicID || raw.Archetype == "private_message" {
			return ShuiyuanTopicResult{}, core.NewFailure(core.ErrDenied)
		}
		stream := raw.PostStream.Stream
		start := (page - 1) * limit
		var ids []int
		if start < len(stream) {
			ids = stream[start:min(len(stream), start+limit)]
		}
		byID := make(map[int]rawShuiyuanPost, len(raw.PostStream.Posts))
		for _, p := range raw.PostStream.Posts {
			byID[p.ID] = p
		}
		var missing []int
		for _, pid := range ids {
			if _, ok := byID[pid]; !ok {
				missing = append(missing, pid)
			}
		}
		if len(missing) > 0 {
			params := url.Values{}
			for _, pid := range missing {
				params.Add("post_ids[]", strconv.Itoa(pid))
			}
			moreBody, err := c.shuiyuanGet(ctx, auth, fmt.Sprintf("/t/%d/posts.json?%s", topicID, params.Encode()))
			if err != nil {
				return ShuiyuanTopicResult{}, err
			}
			var more struct {
				PostStream *struct {
					Posts []rawShuiyuanPost `json:"posts"`
				} `json:"post_stream"`
			}
			if err := json.Unmarshal(moreBody, &more); err != nil || more.PostStream == nil {
				return ShuiyuanTopicResult{}, core.NewFailure(core.ErrResponse)
			}
			for _, p := range more.PostStream.Posts {
				byID[p.ID] = p
			}
		}
		items := make([]ShuiyuanPost, 0, len(ids))
		for _, pid := range ids {
			p, ok := byID[pid]
			if !ok || p.DeletedAt != nil || p.Hidden {
				continue
			}
			items = append(items, ShuiyuanPost{
				Number:    p.PostNumber,
				Author:    shared.CleanField(p.Username),
				CreatedAt: shared.CleanField(p.CreatedAt),
				Text:      shared.PlainTextHTML(p.Cooked, 4000),
			})
		}
		var next *int
		if len(stream) > page*limit {
			n := page + 1
			next = &n
		}
		return ShuiyuanTopicResult{
			Title:    shared.CleanField(raw.Title),
			URL:      fmt.Sprintf("%s/t/topic/%d", shuiyuanOrigin, topicID),
			Items:    items,
			NextPage: next,
		}, nil
	})
	if err != nil {
		return res, "", err
	}
	bodyText := shared.FormatRows(res.Items, res.NextPage, func(p ShuiyuanPost) string {
		return fmt.Sprintf("#%d  %s\n%s", p.Number, p.Author, p.Text)
	})
	return res, fmt.Sprintf("%s\n%s\n%s", res.Title, res.URL, bodyText), nil
}
