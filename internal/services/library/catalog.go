package library

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const (
	catalogOrigin = "https://dainizhaoshu.lib.sjtu.edu.cn"
	catalogAPI    = catalogOrigin + "/opac/instance/"
	// Identifier of the public web catalogue. No reader account or search history.
	catalogApp   = "638d13d3-292c-452d-95f7-6919de5aea9c"
	booksPerPage = 10
)

var catalogID = regexp.MustCompile(`^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$`)

type BooksQuery struct {
	Query string `json:"query" jsonschema:"输入书名、作者或 ISBN。关键词会发给图书馆公开馆藏检索系统。"`
	Page  int    `json:"page,omitempty" jsonschema:"从 1 开始，每页 10 条。"`
}
type HoldingsQuery struct {
	ID   string `json:"id" jsonschema:"search_sjtu_library_books 返回的书目编号。"`
	Page int    `json:"page,omitempty" jsonschema:"副本页码，从 1 开始，每页 20 条。"`
}
type Book struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Author    string `json:"author,omitempty"`
	ISBN      string `json:"isbn,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Year      string `json:"pubdate,omitempty"`
	CallNo    string `json:"callNo,omitempty"`
	URL       string `json:"url"`
}
type BooksPage struct {
	Items    []Book `json:"items"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	NextPage *int   `json:"nextPage,omitempty"`
}
type Holding struct {
	Library  string `json:"libraryName"`
	Location string `json:"locationName"`
	CallNo   string `json:"callNo,omitempty"`
	Shelf    string `json:"shelfDescribe,omitempty"`
	Status   string `json:"bookStatus,omitempty"`
	Borrowed *bool  `json:"borrowed,omitempty"`
}
type BookHoldings struct {
	Book     Book      `json:"book"`
	Items    []Holding `json:"items"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	NextPage *int      `json:"nextPage,omitempty"`
	Note     string    `json:"note"`
}

// A query uses a JSON POST. Only the detail GET accepts a single validated
// catalogue UUID. Do not follow redirects or call any of the reader endpoints.
func (c *Client) catalog(ctx context.Context, id string, search []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var req *http.Request
	var err error
	if id == "" && search != nil {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, catalogAPI+"getInstanceList", bytes.NewReader(search))
	} else if catalogID.MatchString(id) && search == nil {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, catalogAPI+"getInstanceDetail?id="+id, nil)
	} else {
		return core.NewFailure(core.ErrUsage)
	}
	if err != nil {
		return core.NewFailure(core.ErrUsage)
	}
	req.Header.Set("Appid", catalogApp)
	req.Header.Set("Accept", "application/json")
	if search != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.Transport
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return core.NewFailure(core.ErrInterrupted)
		}
		return core.NewFailure(core.ErrNetwork)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return core.NewFailure(core.ErrRateLimit)
	case http.StatusNotFound:
		return core.NewFailure(core.ErrNotFound)
	default:
		return core.NewFailure(core.ErrNetwork)
	}
	body, err := core.ReadBodyLimit(resp.Body, 2<<20, core.ErrResponse)
	if err != nil {
		return err
	}
	var envelope struct {
		OK   bool            `json:"result"`
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &envelope) != nil || !envelope.OK || envelope.Code != 200 || json.Unmarshal(envelope.Data, out) != nil {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

func (b *Book) normalize() bool {
	b.Title = shared.CleanField(b.Title)
	if !catalogID.MatchString(b.ID) || b.Title == "" {
		return false
	}
	b.Author = shared.CleanField(b.Author)
	b.ISBN = shared.CleanField(b.ISBN)
	b.Publisher = shared.CleanField(b.Publisher)
	b.Year = shared.CleanField(b.Year)
	b.CallNo = shared.CleanField(b.CallNo)
	b.URL = catalogOrigin + "/opac-mobile/#/book_detail?id=" + b.ID
	return true
}

func bookText(b Book) string {
	return strings.TrimSpace(strings.Join([]string{b.Title, b.Author, b.Publisher, b.Year, b.ISBN, b.CallNo}, "  ")) + "\n" + b.URL
}

func (c *Client) SearchLibraryBooks(ctx context.Context, q BooksQuery) (*BooksPage, string, error) {
	keyword, err := shared.ValidateKeyword(q.Query)
	page, pageErr := shared.ValidatePage(q.Page)
	if err != nil || pageErr != nil {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	search, _ := json.Marshal(map[string]any{
		"searchType": "simple", "wordType1": "any", "keyword1": keyword, "pageIndex": page, "pageCounts": booksPerPage,
		"searchSorts":   []map[string]string{{"sortField": "_score", "sortOrder": "desc"}},
		"searchFilters": map[string][]string{"author": {}, "publisher": {}, "pubdate": {}, "library": {}, "language": {}, "doctype": {}},
	})
	var raw struct {
		List  []Book `json:"list"`
		Total *int   `json:"totalCount"`
		Pages *int   `json:"totalPage"`
	}
	if err := c.catalog(ctx, "", search, &raw); err != nil {
		return nil, "", err
	}
	if raw.Total == nil || raw.Pages == nil || *raw.Total < len(raw.List) || *raw.Pages < 0 || raw.List == nil || len(raw.List) > booksPerPage {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &BooksPage{Items: raw.List, Page: page, Total: *raw.Total}
	if page < *raw.Pages && page < 10000 {
		out.NextPage = new(page + 1)
	}
	for i := range out.Items {
		if !out.Items[i].normalize() {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
	}
	return out, fmt.Sprintf("馆藏检索共 %d 条。请按版本选择书目，再查馆藏位置与借出状态。\n", out.Total) + shared.FormatRows(out.Items, out.NextPage, bookText), nil
}

func (c *Client) GetLibraryHoldings(ctx context.Context, q HoldingsQuery) (*BookHoldings, string, error) {
	page, err := shared.ValidatePage(q.Page)
	if err != nil || !catalogID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	var raw struct {
		Book
		Instance string    `json:"instanceId"`
		Holdings []Holding `json:"holdingItemVOList"`
	}
	if err := c.catalog(ctx, q.ID, nil, &raw); err != nil {
		return nil, "", err
	}
	if raw.Instance != q.ID || raw.Holdings == nil || raw.ID != "" && raw.ID != q.ID {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	raw.ID = raw.Instance
	if !raw.Book.normalize() {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &BookHoldings{Book: raw.Book, Total: len(raw.Holdings), Page: page, Note: "借出状态和流通规则分别列出。未标借出也可能仅供阅览或暂时不在架，请以馆方现场为准。"}
	if out.Total == 0 {
		out.Note = "馆方暂未列出这条书目的副本。请核对其他版本或馆方目录。"
	}
	start := min(20*(page-1), out.Total)
	end := min(start+20, out.Total)
	if end < out.Total {
		out.NextPage = new(page + 1)
	}
	out.Items = raw.Holdings[start:end]
	for i := range out.Items {
		h := &out.Items[i]
		h.Library = shared.CleanField(h.Library)
		h.Location = shared.CleanField(h.Location)
		h.CallNo = shared.CleanField(h.CallNo)
		h.Status = shared.CleanField(h.Status)
		h.Shelf = shared.CleanField(h.Shelf)
		if h.Library == "" && h.Location == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(h Holding) string {
		state := "借出情况未知"
		if h.Borrowed != nil {
			if *h.Borrowed {
				state = "已借出"
			} else {
				state = "未标借出"
			}
		}
		return strings.Join([]string{h.Library, h.Location, h.CallNo, h.Shelf, h.Status, state}, "  ")
	})
	return out, bookText(out.Book) + fmt.Sprintf("\n共列出 %d 件副本。%s\n", out.Total, out.Note) + text, nil
}
