package sports

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestSportsPublishedDirectories(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(sportsSite)
	jar.SetCookies(u, []*http.Cookie{{Name: "private", Value: "secret", Path: "/"}})
	calls := 0
	expectedCampus, expectedFlag, expectedSport := "3", "0", "羽毛球（主馆）"
	c := &Client{Public: shared.NewPublic(&http.Client{Jar: jar, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" || r.URL.Scheme != "https" || r.URL.Host != "sports.sjtu.edu.cn" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil {
			t.Fatalf("unexpected public request: %s", r.URL)
		}
		switch r.URL.Path {
		case "/manage/campus/list":
			if len(r.PostForm) != 0 {
				t.Fatal(r.PostForm)
			}
			return servicetest.JSON(200, `{"code":0,"total":2,"rows":[{"id":3,"campusName":"徐汇校区"},{"id":1,"campusName":"闵行校区"}]}`), nil
		case "/manage/motionType/typeListByCampus":
			if len(r.PostForm) != 1 || r.PostForm.Get("campusId") != expectedCampus {
				t.Fatal(r.PostForm)
			}
			return servicetest.JSON(200, `[{"venueType":"网球","img":"secret"},{"venueType":"羽毛球（主馆）"}]`), nil
		case "/manage/venue/list":
			want := url.Values{"pageNum": {"1"}, "pageSize": {"50"}, "flag": {expectedFlag}, "venueName": {""}}
			if expectedSport != "" {
				want.Set("typeIds[0]", expectedSport)
			}
			if r.PostForm.Encode() != want.Encode() {
				t.Fatal(r.PostForm)
			}
			return servicetest.JSON(200, `{"total":3,"code":0,"rows":[{"campusName":"徐汇校区","venueName":"徐汇体育馆","images":"secret","openTime":"09:00-22:00"},{"campusName":"徐汇校区","venueName":"网球场"},{"campusName":"闵行校区","venueName":"南区体育馆"}]}`), nil
		default:
			t.Fatalf("unexpected endpoint: %s", r.URL)
			return nil, nil
		}
	})}, nil)}
	types, text, err := c.SportsTypes(t.Context(), SportsTypesQuery{Campus: "徐汇校区"})
	if err != nil || len(types.Items) != 2 || calls != 2 || strings.Contains(text, "secret") || !strings.Contains(text, "羽毛球") {
		t.Fatal(types, text, err)
	}
	expectedCampus = ""
	r, text, err := c.SportsVenues(t.Context(), SportsVenuesQuery{Campus: "徐汇", Sport: "羽毛球(主馆)", Query: "体育馆"})
	raw, _ := json.Marshal(r)
	if err != nil || calls != 4 || len(r.Items) != 1 || r.Mode != "individual" || r.Sport != expectedSport || !strings.HasSuffix(r.URL, "/Venue/1") || r.Items[0].Hours != "09:00-22:00" || !strings.Contains(text, "余场") || strings.Contains(text+string(raw), "secret") {
		t.Fatal(r, text, calls, err)
	}
	expectedFlag, expectedSport = "1", ""
	r, text, err = c.SportsVenues(t.Context(), SportsVenuesQuery{Mode: "event"})
	if err != nil || calls != 5 || len(r.Items) != 3 || !strings.HasSuffix(r.URL, "/Venue/0") || !strings.Contains(text, "未注明时段") {
		t.Fatal(r, text, err)
	}
	if _, _, err := c.SportsVenues(t.Context(), SportsVenuesQuery{Sport: "secret"}); !core.IsFailureCode(err, core.ErrUsage) || calls != 6 {
		t.Fatal(calls, err)
	}
}

func TestSportsValidationAndEmptyResponses(t *testing.T) {
	var data string
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path == "/manage/motionType/typeListByCampus" {
			return servicetest.JSON(200, `[{"venueType":"游泳"}]`), nil
		}
		return servicetest.JSON(200, data), nil
	})}}
	for _, q := range []SportsVenuesQuery{{Campus: "校区"}, {Query: "  "}, {Mode: "register"}, {Sport: " "}} {
		if _, _, err := c.SportsVenues(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err)
		}
	}
	for _, data = range []string{`{}`, `{"code":0,"total":0,"rows":null}`, `{"code":0,"total":1,"rows":[]}`, `{"code":200,"rows":[],"total":0}`, `{"code":0,"total":1,"rows":[{"venueName":"体育馆"}]}`} {
		if got, text, err := c.SportsVenues(t.Context(), SportsVenuesQuery{}); !core.IsFailureCode(err, core.ErrResponse) || got != nil || text != "" {
			t.Fatal(got, text, err)
		}
	}
	data = `{"code":0,"rows":[],"total":0}`
	if out, text, err := c.SportsVenues(t.Context(), SportsVenuesQuery{Campus: "徐会"}); err != nil || len(out.Items) != 0 || !strings.Contains(text, "核对校区") {
		t.Fatal(out, text, err)
	}
	out, text, err := c.SportsVenues(t.Context(), SportsVenuesQuery{Sport: "游泳"})
	if err != nil || out.Items == nil || len(out.Items) != 0 || !strings.Contains(text, "场馆名称") {
		t.Fatal(out, text, err)
	}
}
