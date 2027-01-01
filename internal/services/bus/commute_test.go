package bus

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const commuteSample = `{"success":true,"code":0,"data":{"from":"徐汇","to":"闵行","lines":[
	{"from":"徐汇校区","to":"闵行校区","schedules":[
		{"id":2,"name":"学期中-周一至周五","departures":[{"time":"06:40","count":0},{"time":"07:00","count":2}]},
		{"id":1,"name":"寒暑假-周一至周五","departures":null},
		{"id":3,"name":"节假/双休日","departures":[{"time":"08:30"}]}
	]},
	{"from":"田林","to":"闵行校区","schedules":[{"name":"学期中","departures":[{"time":"06:45","count":1}]}]}
]}}`

func TestCommuteReferenceFollowsSchoolStage(t *testing.T) {
	var stage string
	c := &Client{Public: shared.Public{Now: func() time.Time { return time.Date(2026, 12, 31, 16, 10, 0, 0, time.UTC) }, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Accept-Language") != "zh-CN" {
			t.Fatal(r)
		}
		switch r.URL.String() {
		case "https://campuslife.sjtu.edu.cn/api/v1/commute/timetable/1":
			return servicetest.JSON(200, commuteSample), nil
		case "https://campuslife.sjtu.edu.cn/api/v1/curStage":
			return servicetest.JSON(200, stage), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})}}
	for key, group := range map[int]int{1: 0, 2: 2, 3: 2, 4: 1, 5: 1} {
		stage = fmt.Sprintf(`{"code":0,"success":true,"data":{"date":"2027-01-01","type":%d}}`, key)
		p, text, err := c.CommuteTimetable(t.Context(), CommuteQuery{From: "徐汇校区"})
		if err != nil || p.ReferenceDate != "2027-01-01" || len(p.Schedules) != 3 || p.ReferenceSchedule != p.Schedules[group].Name ||
			len(p.Schedules[0].Departures) != 2 || p.Schedules[0].Departures[1].NeedsCheck || !p.Schedules[2].Departures[0].NeedsCheck ||
			!strings.Contains(text, "06:40（需核对）") || !strings.Contains(text, "未列班次") || strings.Contains(text, "06:45") || !strings.Contains(text, "考试周") {
			t.Fatal(key, p, text, err)
		}
	}
	for _, v := range []string{`{"success":true,"data":{"date":"2026-12-31","type":1}}`, `{"success":true,"data":{"date":"2027-01-01","type":9}}`, `null`, "bad"} {
		stage = v
		p, text, err := c.CommuteTimetable(t.Context(), CommuteQuery{From: "徐汇"})
		if err != nil || p.ReferenceDate != "" || p.ReferenceSchedule != "" || !strings.Contains(text, "未能确认") {
			t.Fatal(p, text, err)
		}
	}
}

func TestCommuteStageAmbiguityAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stop := false
	c := &Client{Public: shared.Public{Now: func() time.Time { return time.Date(2027, 1, 1, 9, 0, 0, 0, shared.Shanghai) }, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/curStage" {
			if stop {
				cancel()
				return nil, ctx.Err()
			}
			return servicetest.JSON(200, `{"success":true,"code":0,"data":{"date":"2027-01-01","type":1}}`), nil
		}
		return servicetest.JSON(200, strings.Replace(commuteSample, "寒暑假", "学期中", 1)), nil
	})}}
	q := CommuteQuery{From: "徐汇"}
	if p, _, err := c.CommuteTimetable(ctx, q); err != nil || p.ReferenceDate != "" || p.ReferenceSchedule != "" {
		t.Fatal(p, err)
	}
	stop = true
	if _, _, err := c.CommuteTimetable(ctx, q); !core.IsFailureCode(err, core.ErrInterrupted) {
		t.Fatal(err)
	}
}

func TestCommuteRejectsWrongEndpointsAndTimes(t *testing.T) {
	var body string
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/api/v1/commute/timetable/2" {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(200, body), nil
	})}}
	for _, from := range []string{"", "田林", "../1"} {
		if _, _, err := c.CommuteTimetable(t.Context(), CommuteQuery{From: from}); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(from, calls, err)
		}
	}
	reverse := strings.NewReplacer("徐汇", "闵行", "闵行", "徐汇").Replace(commuteSample)
	for _, v := range []string{commuteSample, "bad", strings.Replace(reverse, "闵行校区", "田林", 1), strings.Replace(reverse, "06:40", "25:61", 1), strings.Replace(reverse, "true", "false", 1), strings.Replace(reverse, `"count":0`, `"count":-1`, 1)} {
		body = v
		if _, _, err := c.CommuteTimetable(t.Context(), CommuteQuery{From: "闵行"}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(v, err)
		}
	}
}
