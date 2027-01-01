package campusmap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestMapLookupAndTabs(t *testing.T) {
	const marker = `"name":"第一餐饮大楼","campus":"闵行校区","layer_catalog_name":"食堂","layer_catalog_inner_code":"00130014","create_username":"secret"`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.Scheme != "https" || req.URL.Host != "map.sjtu.edu.cn" || req.URL.RawQuery != "" ||
			req.Header.Get("X-Requested-With") != "XMLHttpRequest" || !strings.Contains(req.Header.Get("Content-Type"), "charset=UTF-8") ||
			req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" || req.ParseForm() != nil || req.Form.Get("language") != "zh" {
			t.Fatalf("request %v", req)
		}
		switch req.URL.Path {
		case "/jmap/getMarkers":
			if req.Form.Get("campus") != "闵行校区" || req.Form.Get("name") != "食堂&体验" || req.Form.Get("dtype") != "2d" || len(req.Form) != 4 {
				t.Fatalf("form %v", req.Form)
			}
			items := []string{`{"id":5,"name":"第一餐饮大楼","campus":"闵行校区","layer_catalog_name":"停车场","layer_catalog_inner_code":"00190068"}`}
			for i := 1; i <= 21; i++ {
				items = append(items, fmt.Sprintf(`{"id":%d,%s}`, i+100, marker))
			}
			return servicetest.JSON(200, `{"status":0,"list":[`+strings.Join(items, ",")+`]}`), nil
		case "/jmap/getMarkerInfo":
			if req.Form.Get("markerId") != "101" || len(req.Form) != 2 {
				t.Fatal(req.Form)
			}
			return servicetest.JSON(200, `{"status":0,"list":[
			{"id":101,`+marker+`,"tab_index":"0","json":"{\"location\":\"校内\",\"contact_number\":\"secret\",\"business_hours\":\"中餐 11:00<br>晚餐 17:00\"}"},
			{"id":101,`+marker+`,"tab_index":"1","json":"[{\"floor\":\"一层\",\"title\":\"淮扬餐厅\",\"business_hours\":\"11:30-13:00\"},{\"floor\":\"二层\",\"title\":\"餐厅二\"}]"}]}`), nil
		default:
			t.Fatalf("unexpected path %s", req.URL.Path)
			return nil, nil
		}
	})}}
	q := PlacesQuery{Query: "食堂&体验", Category: "食堂"}
	page, text, err := c.SearchPlaces(t.Context(), q)
	if err != nil || page.Total != 21 || len(page.Items) != 20 || page.NextPage == nil || *page.NextPage != 2 || !strings.Contains(text, "layerMarkerId=101") || strings.Contains(text, "secret") {
		t.Fatalf("search: %+v %v", page, err)
	}
	q.Page = 2
	p, _, err := c.SearchPlaces(t.Context(), q)
	if err != nil || p.NextPage != nil || len(p.Items) != 1 || p.Items[0].ID != 121 {
		t.Fatalf("page: %+v %v", p, err)
	}
	detail, text, err := c.GetPlace(t.Context(), PlaceQuery{ID: page.Items[0].ID})
	if err != nil || detail.Address != "校内" || !strings.Contains(detail.Hours, "晚餐") || len(detail.Sections) != 2 ||
		detail.Sections[0].Floor != "一层" || !strings.Contains(text, "淮扬餐厅") {
		t.Fatalf("detail %+v %v", detail, err)
	}
	raw, _ := json.Marshal(detail)
	if strings.Contains(string(raw)+text, "secret") {
		t.Fatal("unrelated metadata leaked")
	}
}

func TestMapInvalidResponses(t *testing.T) {
	body := `{"status":0,"list":[]}`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) { return servicetest.JSON(200, body), nil })}}
	if _, _, err := c.GetPlace(t.Context(), PlaceQuery{ID: 1}); !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatal(err)
	}
	if p, _, err := c.SearchPlaces(t.Context(), PlacesQuery{Query: "无匹配"}); err != nil || p.Total != 0 || p.Items == nil {
		t.Fatal(p, err)
	}
	for _, bad := range []string{`{}`, `{"status":1,"list":[]}`, `{"status":0,"list":null}`,
		`{"status":0,"list":[{"id":1,"campus":"闵行校区","name":"地点","layer_catalog_name":"类别","layer_catalog_inner_code":"123&unexpected=true"}]}`,
		`{"status":0,"list":[{"id":2,"campus":"闵行校区","name":"地点","layer_catalog_name":"类别","layer_catalog_inner_code":"00130014"}]}`} {
		body = bad
		if _, _, err := c.GetPlace(t.Context(), PlaceQuery{ID: 1}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(bad, err)
		}
	}
	for _, q := range []PlacesQuery{{}, {Query: "a", Campus: "校区"}, {Query: "a", Page: -1}, {Query: "a\nx"}} {
		if _, _, err := c.SearchPlaces(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
}
