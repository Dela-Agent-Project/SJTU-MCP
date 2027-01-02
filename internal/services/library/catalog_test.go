package library

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const fixtureBookID = "11111111-aaaa-4bbb-8ccc-222222222222"

func TestLibraryCatalog(t *testing.T) {
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Appid") != catalogApp || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected request headers")
		}
		switch r.URL.String() {
		case catalogAPI + "getInstanceList":
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal(r.Method)
			}
			var request map[string]any
			if json.NewDecoder(r.Body).Decode(&request) != nil || request["keyword1"] != "算法" || request["pageIndex"] != float64(2) || request["pageCounts"] != float64(10) || request["accountId"] != nil {
				t.Fatal(request)
			}
			return servicetest.JSON(200, `{"result":true,"code":200,"data":{"totalCount":22,"totalPage":3,"list":[{"title":"算法","id":"`+fixtureBookID+`","url":"https://example.org/secret-marker","coverImgUrl":"secret-marker","callNo":"TP1"}]}}`), nil
		case catalogAPI + "getInstanceDetail?id=" + fixtureBookID:
			if r.Method != "GET" {
				t.Fatal(r.Method)
			}
			return servicetest.JSON(200, `{"result":true,"code":200,"data":{"title":"算法","instanceId":"`+fixtureBookID+`","holdingItemVOList":[
                {"libraryName":"主馆","locationName":"一楼","shelfDescribe":"东区","bookStatus":"仅供阅览","borrowed":false,"barcode":"secret-marker"},
                {"libraryName":"主馆","borrowed":true,"itemId":"secret-marker"},
                {"locationName":"储备书库"}]}}`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})}}
	page, text, err := c.SearchLibraryBooks(t.Context(), BooksQuery{Query: "算法", Page: 2})
	if err != nil || page.Total != 22 || *page.NextPage != 3 || len(page.Items) != 1 || page.Items[0].ID != fixtureBookID || !strings.Contains(text, "TP1") || strings.Contains(text, "secret-marker") {
		t.Fatal(page, text, err)
	}
	out, text, err := c.GetLibraryHoldings(t.Context(), HoldingsQuery{ID: page.Items[0].ID})
	if err != nil || out.Total != 3 || out.NextPage != nil || len(out.Items) != 3 || *out.Items[0].Borrowed || !*out.Items[1].Borrowed || out.Items[2].Borrowed != nil {
		t.Fatal(out, err)
	}
	b, _ := json.Marshal(out)
	if strings.Contains(string(b)+text, "secret-marker") || !strings.Contains(text, "仅供阅览") || !strings.Contains(text, "未知") {
		t.Fatal(text)
	}
}

func TestLibraryHoldingsBoundaries(t *testing.T) {
	var body string
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if body == "redirect" {
			resp := servicetest.JSON(302, "")
			resp.Header.Set("Location", "https://example.org/secret-marker")
			return resp, nil
		}
		return servicetest.JSON(200, body), nil
	})}}
	if _, _, err := c.GetLibraryHoldings(t.Context(), HoldingsQuery{ID: fixtureBookID + "&x=1"}); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
		t.Fatal(err)
	}
	q := HoldingsQuery{ID: fixtureBookID}
	prefix := `{"result":true,"code":200,"data":{"title":"算法","instanceId":"` + fixtureBookID + `","holdingItemVOList":`
	for _, bad := range []string{`{"code":200,"result":true,"data":null}`, prefix + `null}}`, strings.Replace(prefix, "11111111", "22222222", 1) + `[]}}`, "redirect"} {
		body = bad
		before := calls
		if _, _, err := c.GetLibraryHoldings(t.Context(), q); err == nil || calls != before+1 {
			t.Fatal(body, err)
		}
	}
	body = prefix + `[]}}`
	out, text, err := c.GetLibraryHoldings(t.Context(), q)
	if err != nil || out.Total != 0 || !strings.Contains(text, "暂未列出") {
		t.Fatal(out, text, err)
	}
	body = prefix + `[` + strings.Repeat(`{"libraryName":"主馆"},`, 20) + `{"libraryName":"别馆"}]}}`
	out, _, err = c.GetLibraryHoldings(t.Context(), q)
	if err != nil || out.Total != 21 || len(out.Items) != 20 || *out.NextPage != 2 {
		t.Fatal(out, err)
	}
	q.Page = 2
	out, _, err = c.GetLibraryHoldings(t.Context(), q)
	if err != nil || len(out.Items) != 1 || out.Items[0].Library != "别馆" || out.NextPage != nil {
		t.Fatal(out, err)
	}
}
