package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// Unlike deadlines, browsing course content always requires a course.
type CanvasCourseQuery struct {
	Course int    `json:"course" jsonschema:"Canvas 课程 id，由 list_canvas_courses 返回。"`
	Query  string `json:"query,omitempty" jsonschema:"按名称或标题筛选。"`
	Page   int    `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit  int    `json:"limit,omitempty" jsonschema:"每页 1 至 50 项，默认 15 项。"`
}

type CanvasModuleItemsQuery struct {
	CanvasCourseQuery
	Module int `json:"module" jsonschema:"list_canvas_modules 返回的同一课程的章节 id。"`
}

type CanvasModule struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	State    string `json:"state,omitempty"`
	Count    *int   `json:"itemsCount,omitempty"`
	URL      string `json:"url"`
}

func (c *Client) ListCanvasModules(ctx context.Context, q CanvasCourseQuery) (CanvasPage[CanvasModule], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasModule]{}, "", core.NewFailure(core.ErrUsage)
	}
	type module struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Position int    `json:"position"`
		State    string `json:"state"`
		Count    *int   `json:"items_count"`
	}
	path := fmt.Sprintf("courses/%d/modules", q.Course)
	out, err := canvasFetchPage(ctx, c, path, CanvasListQuery(q), func(r module) (CanvasModule, bool) {
		it := CanvasModule{ID: r.ID, Name: canvasContentText(shared.CleanField(r.Name)), Position: r.Position, State: shared.CleanField(r.State), Count: r.Count,
			URL: fmt.Sprintf("%s/courses/%d/modules#module_%d", canvasOrigin, q.Course, r.ID)}
		return it, it.ID > 0 && it.Name != "" && it.Position >= 0 && (it.Count == nil || *it.Count >= 0)
	}, func(it CanvasModule, needle string) bool { return canvasTextMatches(it.Name, needle) })
	if err != nil {
		return out, "", err
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(it CanvasModule) string {
		line := fmt.Sprintf("%d. %s  [id=%d]", it.Position, it.Name, it.ID)
		if it.Count != nil {
			line += fmt.Sprintf("  %d 项", *it.Count)
		}
		return strings.TrimSpace(line+"  "+it.State) + "\n" + it.URL
	})
	if len(out.Items) == 0 && q.Query == "" && q.Page <= 1 {
		text += "\n课程可能没有使用章节，请另查课程文件和页面。"
	}
	return out, text, nil
}

type CanvasModuleItem struct {
	ID        int    `json:"id"`
	Position  int    `json:"position"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Indent    int    `json:"indent"`
	ContentID int    `json:"contentId,omitempty"`
	Slug      string `json:"slug,omitempty"`
	Completed *bool  `json:"completed,omitempty"`
	URL       string `json:"url,omitempty"`
}

func (c *Client) ListCanvasModuleItems(ctx context.Context, q CanvasModuleItemsQuery) (CanvasPage[CanvasModuleItem], string, error) {
	if q.Course <= 0 || q.Module <= 0 {
		return CanvasPage[CanvasModuleItem]{}, "", core.NewFailure(core.ErrUsage)
	}
	type rawItem struct {
		ID          int    `json:"id"`
		Module      int    `json:"module_id"`
		Position    int    `json:"position"`
		Type        string `json:"type"`
		Title       string `json:"title"`
		Indent      int    `json:"indent"`
		ContentID   int    `json:"content_id"`
		Slug        string `json:"page_url"`
		Requirement struct {
			Completed *bool `json:"completed"`
		} `json:"completion_requirement"`
	}
	path := fmt.Sprintf("courses/%d/modules/%d/items", q.Course, q.Module)
	p, err := canvasFetchPage(ctx, c, path, CanvasListQuery(q.CanvasCourseQuery), func(r rawItem) (CanvasModuleItem, bool) {
		it := CanvasModuleItem{ID: r.ID, Position: r.Position, Type: shared.CleanField(r.Type), Title: canvasContentText(shared.CleanField(r.Title)), Indent: r.Indent, ContentID: r.ContentID, Completed: r.Requirement.Completed}
		if it.ID <= 0 || r.Module != q.Module || it.Position < 0 || it.Indent < 0 || it.Type == "" || it.ContentID < 0 {
			return CanvasModuleItem{}, false
		}
		// External tools and files may have signed links. Link only to Canvas's own item page.
		if it.Type != "SubHeader" {
			it.URL = fmt.Sprintf("%s/courses/%d/modules/items/%d", canvasOrigin, q.Course, it.ID)
		}
		if it.Type == "Page" && validCanvasSlug(r.Slug) {
			it.Slug = r.Slug
		}
		return it, true
	}, func(it CanvasModuleItem, needle string) bool { return canvasTextMatches(it.Title, needle) })
	if err != nil {
		return p, "", err
	}
	text := shared.FormatRows(p.Items, p.NextPage, func(it CanvasModuleItem) string {
		line := strings.Repeat("  ", min(it.Indent, 8)) + fmt.Sprintf("%d. [%s] %s", it.Position, it.Type, it.Title)
		if it.Completed != nil {
			if *it.Completed {
				line += "  已完成"
			} else {
				line += "  未完成"
			}
		}
		if it.ContentID != 0 {
			line += fmt.Sprintf("  [contentId=%d]", it.ContentID)
		}
		if it.Slug != "" {
			line += "  [slug=" + it.Slug + "]"
		}
		if it.URL != "" {
			line += "\n" + it.URL
		}
		return line
	})
	return p, text, nil
}

type CanvasReadPageQuery struct {
	Course      int    `json:"course" jsonschema:"Canvas 课程 id，由 list_canvas_courses 返回。"`
	Slug        string `json:"slug" jsonschema:"list_canvas_pages 或章节中 Page 条目的 slug，填写页面短名，不要填网址。"`
	ConfirmView bool   `json:"confirmView" jsonschema:"仅当用户明确确认本次读取可能记为已查看并更新章节进度时传 true。"`
}

type CanvasWikiPage struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Locked    bool   `json:"lockedForUser"`
	URL       string `json:"url"`
	Body      string `json:"body,omitempty"`
}

type rawCanvasPage struct {
	ID      int    `json:"page_id"`
	Title   string `json:"title"`
	Slug    string `json:"url"`
	Updated string `json:"updated_at"`
	Locked  bool   `json:"locked_for_user"`
	Body    string `json:"body"`
}

var canvasSlug = regexp.MustCompile(`^[\pL\pM\pN._-]{1,255}$`)

// A signed URL can also be the visible label of a link, not just its href.
var canvasLinkWithQuery = regexp.MustCompile(`(?i)(?:https?://|/)[^\s<>"']*\?[^\s<>"']*`)
var canvasChineseSuffix = regexp.MustCompile(`[，。；！？]\p{Han}[\p{Han}\p{N}％%。，、；：！？（）]*$`)

func canvasContentText(s string) string {
	return canvasLinkWithQuery.ReplaceAllStringFunc(s, func(link string) string {
		// Keep trailing Chinese prose such as “，期末占60%。” without
		// reinstating query fields after a punctuation mark.
		_, query, _ := strings.Cut(link, "?")
		return "[含参数的链接已省略]" + canvasChineseSuffix.FindString(query)
	})
}

func canvasPlainText(raw string, limit int) string {
	// The replacement for a short relative URL can be longer than
	// the original. Apply the same text cap and truncation marker again.
	return shared.CleanText(canvasContentText(shared.PlainTextHTML(raw, limit)), limit)
}

func validCanvasSlug(value string) bool {
	return value != "." && value != ".." && canvasSlug.MatchString(value)
}

func (r rawCanvasPage) summary(course int) (CanvasWikiPage, bool) {
	it := CanvasWikiPage{ID: r.ID, Title: canvasContentText(shared.CleanField(r.Title)), Slug: r.Slug, UpdatedAt: shared.CleanField(r.Updated), Locked: r.Locked,
		URL: fmt.Sprintf("%s/courses/%d/pages/%s", canvasOrigin, course, url.PathEscape(r.Slug))}
	return it, it.ID > 0 && it.Title != "" && validCanvasSlug(it.Slug)
}

func (it CanvasWikiPage) text() string {
	line := it.Title + "  [slug=" + it.Slug + "]"
	if it.Locked {
		line += "  暂未解锁"
	}
	if it.UpdatedAt != "" {
		line += "  更新 " + shared.LocalTime(it.UpdatedAt)
	}
	return line + "\n" + it.URL
}

func (c *Client) ListCanvasPages(ctx context.Context, q CanvasCourseQuery) (CanvasPage[CanvasWikiPage], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasWikiPage]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := fmt.Sprintf("courses/%d/pages", q.Course)
	p, err := canvasFetchPage(ctx, c, path, CanvasListQuery(q), func(r rawCanvasPage) (CanvasWikiPage, bool) {
		return r.summary(q.Course)
	}, func(it CanvasWikiPage, needle string) bool { return canvasTextMatches(it.Title, needle) })
	if err != nil {
		return p, "", err
	}
	return p, shared.FormatRows(p.Items, p.NextPage, CanvasWikiPage.text), nil
}

func (c *Client) ReadCanvasPage(ctx context.Context, q CanvasReadPageQuery) (CanvasWikiPage, string, error) {
	if q.Course <= 0 || !validCanvasSlug(q.Slug) {
		return CanvasWikiPage{}, "", core.NewFailure(core.ErrUsage)
	}
	if !q.ConfirmView {
		return CanvasWikiPage{}, "", &core.Failure{Code: core.ErrUsage, Message: "读取正文可能被 Canvas 记为已查看并更新章节进度。请先征得用户确认，再传 confirmView=true（命令行加 --confirm-view）。"}
	}
	it, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (CanvasWikiPage, error) {
		target, _ := url.Parse(fmt.Sprintf("%scourses/%d/pages/%s", canvasAPI, q.Course, url.PathEscape(q.Slug)))
		body, _, err := c.canvasGet(ctx, token, target)
		if err != nil {
			return CanvasWikiPage{}, err
		}
		var raw rawCanvasPage
		if json.Unmarshal(body, &raw) != nil || raw.Slug != q.Slug {
			return CanvasWikiPage{}, core.NewFailure(core.ErrResponse)
		}
		if raw.Locked {
			return CanvasWikiPage{}, core.NewFailure(core.ErrDenied)
		}
		page, ok := raw.summary(q.Course)
		if !ok {
			return CanvasWikiPage{}, core.NewFailure(core.ErrResponse)
		}
		page.Body = canvasPlainText(raw.Body, 12000)
		if page.Body == "" {
			page.Body = "没有可提取的正文，请打开 Canvas 原页面查看。"
		}
		return page, nil
	})
	if err != nil {
		return CanvasWikiPage{}, "", err
	}
	return it, it.text() + "\n" + it.Body, nil
}
