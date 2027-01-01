package study

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestStudyRoomsList(t *testing.T) {
	const room = `{"name":"东上院201","buildName":"东上院","classRoomType":"自修教室","seatNum":"100","kwNum":"61","realTimeNum":0}`
	list := []string{room}
	for i := 221; i >= 201; i-- {
		list = append(list, fmt.Sprintf(`{"name":"上院%d","buildName":"上院","classRoomType":"自修教室","seatNum":"62","kwNum":"0","realTimeNum":1}`, i))
	}
	c := &Client{Public: shared.Public{Now: func() time.Time { return time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC) }, Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://ids.sjtu.edu.cn/classRoom/getByFreeClassroomInfo" || req.Method != "POST" || req.ParseForm() != nil ||
			len(req.Form) != 1 || req.Form.Get("roomCode") != "LGXQ" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		nested, _ := json.Marshal("[" + strings.Join(list, ",") + "]")
		return servicetest.JSON(200, `{"code":200,"data":{"freeClassRoomList":`+string(nested)+`}}`), nil
	})}}
	q := StudyRoomsQuery{Building: "上院"}
	got, text, err := c.StudyRooms(t.Context(), q)
	if err != nil || got.CheckedAt != "2027-01-01T01:00:00+08:00" || got.Buildings["上院"] != 21 || got.Buildings["东上院"] != 1 || got.Total != 21 ||
		len(got.Items) != 20 || got.NextPage == nil || *got.NextPage != 2 || got.Items[0].Name != "上院201" || got.Items[0].Seats != 62 ||
		!strings.Contains(text, "筛选前各楼教室数") || !strings.Contains(text, "未提供统计时间") {
		t.Fatalf("page %+v %v", got, err)
	}
	q.Page = 2
	if p, _, err := c.StudyRooms(t.Context(), q); err != nil || p.NextPage != nil || len(p.Items) != 1 || p.Items[0].Name != "上院221" {
		t.Fatal(p, err)
	}
	if p, text, err := c.StudyRooms(t.Context(), StudyRoomsQuery{Building: "东上院", Query: "２０１"}); err != nil || len(p.Items) != 1 || p.Items[0].Seats != 100 || !strings.Contains(text, "上报 0 人") {
		t.Fatal(p, err)
	}
	if p, _, err := c.StudyRooms(t.Context(), StudyRoomsQuery{Building: "中院"}); err != nil || p.Total != 0 || p.Items == nil || p.NextPage != nil {
		t.Fatal(p, err)
	}
	list = nil
	if p, _, err := c.StudyRooms(t.Context(), StudyRoomsQuery{}); err != nil || p.Items == nil || p.Buildings == nil || p.Total != 0 {
		t.Fatal(p, err)
	}
	for _, bad := range [][]string{{room, room}, {strings.Replace(room, "Num\":0", "Num\":null", 1)}, {strings.Replace(room, "Num\":0", "Num\":-1", 1)},
		{strings.Replace(room, "自修教室", "其他", 1)}, {`[]`}} {
		list = bad
		if _, _, err := c.StudyRooms(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(bad, err)
		}
	}
}

func TestStudyRoomsInputsAndEnvelope(t *testing.T) {
	var body string
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("invalid input made a request")
		}
		return servicetest.JSON(200, body), nil
	})}}
	for _, q := range []StudyRoomsQuery{{Building: " "}, {Query: "a\nb"}, {Page: 10001}} {
		if _, _, err := c.StudyRooms(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	for _, body = range []string{`{"code":403,"data":{"freeClassRoomList":"[]"}}`, `{"code":200,"data":{"freeClassRoomList":"null"}}`, `{"code":200,"data":{"freeClassRoomList":[]}}`, `<html>login</html>`} {
		if _, _, err := c.StudyRooms(t.Context(), StudyRoomsQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, err)
		}
	}
}
