package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const (
	canvasVideoToolID = "8329"
	vodOrigin         = "https://v.sjtu.edu.cn"
	vodAPI            = vodOrigin + "/jy-application-resourcemanage"
)

func allowedCanvasVideoOrigin(u *url.URL) bool {
	if u == nil || strings.ToLower(u.Scheme) != "https" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Host)
	return host == "oc.sjtu.edu.cn" || host == "v.sjtu.edu.cn"
}

func extractHTMLAutoForm(body []byte) (action, method string, values url.Values, ok bool) {
	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return "", "", nil, false
	}
	var formNode *html.Node
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "form") {
			formNode = n
			break
		}
	}
	if formNode == nil {
		return "", "", nil, false
	}
	method = http.MethodPost
	for _, a := range formNode.Attr {
		switch strings.ToLower(a.Key) {
		case "action":
			action = strings.TrimSpace(a.Val)
		case "method":
			if m := strings.ToUpper(strings.TrimSpace(a.Val)); m == http.MethodGet || m == http.MethodPost {
				method = m
			}
		}
	}
	if action == "" {
		return "", "", nil, false
	}
	values = url.Values{}
	for n := range formNode.Descendants() {
		if n.Type != html.ElementNode || !strings.EqualFold(n.Data, "input") {
			continue
		}
		var name, val string
		for _, a := range n.Attr {
			switch strings.ToLower(a.Key) {
			case "name":
				name = a.Val
			case "value":
				val = a.Val
			}
		}
		if name != "" {
			values.Add(name, val)
		}
	}
	return action, method, values, true
}

func extractVideoJWT(location string) string {
	_, q, ok := strings.Cut(location, "?")
	if !ok {
		return ""
	}
	params, err := url.ParseQuery(q)
	if err != nil {
		return ""
	}
	token := strings.TrimSpace(params.Get("jwt_token"))
	if token == "" || len(token) > 8192 {
		return ""
	}
	return token
}

// launchCanvasVideoJWT runs Canvas's sessionless LTI 1.3 handshake for the
// classroom recording tool ("课堂视频新版") using the existing Canvas token.
// All cookies and the resulting short-lived JWT remain in memory for one call.
func (c *Client) launchCanvasVideoJWT(ctx context.Context, token string, courseID int) (string, error) {
	launchAPI, _ := url.Parse(fmt.Sprintf("%scourses/%d/external_tools/sessionless_launch", canvasAPI, courseID))
	launchAPI.RawQuery = url.Values{"id": {canvasVideoToolID}, "launch_type": {"course_navigation"}}.Encode()
	body, _, err := c.canvasGet(ctx, token, launchAPI)
	if err != nil {
		return "", err
	}
	var launch struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(body, &launch) != nil || launch.URL == "" {
		return "", core.NewFailure(core.ErrResponse)
	}
	curURL, err := url.Parse(launch.URL)
	if err != nil || !allowedCanvasVideoOrigin(curURL) {
		return "", core.NewFailure(core.ErrResponse)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return "", core.NewFailure(core.ErrUnexpected)
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.httpClient().Transport
	client.Jar = jar

	method := http.MethodGet
	var formData url.Values
	for step := 0; step < 12; step++ {
		if !allowedCanvasVideoOrigin(curURL) {
			return "", core.NewFailure(core.ErrResponse)
		}
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		var reqBody io.Reader
		if method == http.MethodPost && formData != nil {
			reqBody = strings.NewReader(formData.Encode())
		}
		req, reqErr := http.NewRequestWithContext(reqCtx, method, curURL.String(), reqBody)
		if reqErr != nil {
			cancel()
			return "", core.NewFailure(core.ErrResponse)
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, doErr := client.Do(req)
		if doErr != nil {
			cancel()
			return "", core.NewFailure(core.ErrNetwork)
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			return "", core.NewFailure(core.ErrNetwork)
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := resp.Header.Get("Location")
			if loc == "" {
				return "", core.NewFailure(core.ErrResponse)
			}
			nextRef, parseErr := url.Parse(loc)
			if parseErr != nil {
				return "", core.NewFailure(core.ErrResponse)
			}
			nextURL := curURL.ResolveReference(nextRef)
			if !allowedCanvasVideoOrigin(nextURL) {
				return "", core.NewFailure(core.ErrResponse)
			}
			if strings.EqualFold(nextURL.Host, "v.sjtu.edu.cn") {
				if jwt := extractVideoJWT(nextURL.String()); jwt != "" {
					return jwt, nil
				}
			}
			curURL = nextURL
			method = http.MethodGet
			formData = nil
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return "", core.NewFailure(core.ErrResponse)
		}
		action, formMethod, vals, ok := extractHTMLAutoForm(respBytes)
		if !ok {
			return "", core.NewFailure(core.ErrResponse)
		}
		actRef, parseErr := url.Parse(action)
		if parseErr != nil {
			return "", core.NewFailure(core.ErrResponse)
		}
		nextURL := curURL.ResolveReference(actRef)
		if !allowedCanvasVideoOrigin(nextURL) {
			return "", core.NewFailure(core.ErrResponse)
		}
		curURL = nextURL
		method = formMethod
		if method == http.MethodGet {
			q := curURL.Query()
			for k, vs := range vals {
				for _, v := range vs {
					q.Add(k, v)
				}
			}
			curURL.RawQuery = q.Encode()
			formData = nil
		} else {
			formData = vals
		}
	}
	return "", core.NewFailure(core.ErrResponse)
}

func (c *Client) vodGet(ctx context.Context, jwt, relPath string, params url.Values) ([]byte, error) {
	u, err := url.Parse(vodAPI + relPath)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	if params != nil {
		u.RawQuery = params.Encode()
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.httpClient().Transport
	body, _, err := (&Client{HTTP: client}).GetJSON(ctx, u, map[string]string{
		"jwt-token": jwt,
		"Referer":   vodOrigin + "/jy-application-resourcemanage-ui/",
	})
	return body, err
}

type CanvasVideosQuery struct {
	Course int    `json:"course" jsonschema:"Canvas 课程编号，由 list_canvas_courses 返回。"`
	Date   string `json:"date,omitempty" jsonschema:"可选，按开课日期筛选（YYYY-MM-DD，上海时间）。"`
	Page   int    `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
	Limit  int    `json:"limit,omitempty" jsonschema:"每页条数，1 至 50，默认 20。"`
}

type CanvasVideo struct {
	ID        int    `json:"recordingId"`
	Subject   string `json:"subject,omitempty"`
	BeginTime string `json:"beginTime,omitempty"`
	EndTime   string `json:"endTime,omitempty"`
	Teacher   string `json:"teacher,omitempty"`
	Classroom string `json:"classroom,omitempty"`
	Week      int    `json:"week,omitempty"`
}

type CanvasVideosPage struct {
	CourseID        int           `json:"courseId"`
	CourseName      string        `json:"courseName,omitempty"`
	TeachingClassID int           `json:"teachingClassId,omitempty"`
	Total           int           `json:"total"`
	Page            int           `json:"page"`
	NextPage        *int          `json:"nextPage,omitempty"`
	Note            string        `json:"note,omitempty"`
	Items           []CanvasVideo `json:"items"`
}

type vodStringOrSlice string

func (v *vodStringOrSlice) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*v = ""
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		*v = vodStringOrSlice(CleanField(str))
		return nil
	}
	var list []string
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	clean := make([]string, 0, len(list))
	for _, item := range list {
		if t := CleanField(item); t != "" {
			clean = append(clean, t)
		}
	}
	*v = vodStringOrSlice(strings.Join(clean, "、"))
	return nil
}

// ListCanvasVideos lists classroom video recordings for a Canvas course via LTI 1.3.
func (c *Client) ListCanvasVideos(ctx context.Context, q CanvasVideosQuery) (*CanvasVideosPage, string, error) {
	if q.Course <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, err := ValidatePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	limit, err := ValidateLimit(q.Limit, 20, 50)
	if err != nil {
		return nil, "", err
	}
	dateFilter := strings.TrimSpace(q.Date)
	if dateFilter != "" {
		if _, parseErr := time.Parse(time.DateOnly, dateFilter); parseErr != nil {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	}

	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasVideosPage, error) {
		jwt, err := c.launchCanvasVideoJWT(ctx, token, q.Course)
		if err != nil {
			return nil, err
		}
		ctxBody, err := c.vodGet(ctx, jwt, "/lms/launch-context", nil)
		if err != nil {
			return nil, err
		}
		var lctx struct {
			Status int `json:"status"`
			Data   struct {
				CanvasRecord *struct {
					TeachingClassID int `json:"teachingClassId"`
				} `json:"canvasRecord"`
				Course *struct {
					ExternalCourseName string `json:"externalCourseName"`
				} `json:"course"`
			} `json:"data"`
		}
		if json.Unmarshal(ctxBody, &lctx) != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		res := &CanvasVideosPage{
			CourseID: q.Course,
			Page:     page,
			Items:    []CanvasVideo{},
		}
		if lctx.Data.Course != nil {
			res.CourseName = CleanField(lctx.Data.Course.ExternalCourseName)
		}
		if lctx.Data.CanvasRecord == nil || lctx.Data.CanvasRecord.TeachingClassID <= 0 {
			res.Note = "该课程暂无云录播教学班记录。"
			return res, nil
		}
		teclID := lctx.Data.CanvasRecord.TeachingClassID
		res.TeachingClassID = teclID

		params := url.Values{
			"page.pageIndex":       {"1"},
			"page.pageSize":        {"50"},
			"teclIds":              {strconv.Itoa(teclID)},
			"page.orders[0].asc":   {"false"},
			"page.orders[0].field": {"courBeginTime"},
		}
		listBody, err := c.vodGet(ctx, jwt, "/v1/subject_vod_list_new", params)
		if err != nil {
			return nil, err
		}
		var feed struct {
			OK     *bool `json:"ok"`
			DataOK *bool `json:"dataOk"`
			Status int   `json:"status"`
			Data   struct {
				RowCount  int             `json:"rowCount"`
				PageCount int             `json:"pageCount"`
				Records   json.RawMessage `json:"records"`
				Rows      json.RawMessage `json:"rows"`
				List      json.RawMessage `json:"list"`
			} `json:"data"`
		}
		if json.Unmarshal(listBody, &feed) != nil || (feed.OK != nil && !*feed.OK) || (feed.DataOK != nil && !*feed.DataOK) {
			return nil, core.NewFailure(core.ErrResponse)
		}
		rawList := feed.Data.Records
		if len(rawList) == 0 || string(rawList) == "null" {
			rawList = feed.Data.Rows
		}
		if len(rawList) == 0 || string(rawList) == "null" {
			rawList = feed.Data.List
		}
		var rows []struct {
			ID            int              `json:"id"`
			CourID        int              `json:"courId"`
			CourseID      int              `json:"courseId"`
			SubjName      string           `json:"subjName"`
			CourBeginTime string           `json:"courBeginTime"`
			CourEndTime   string           `json:"courEndTime"`
			TeacNames     vodStringOrSlice `json:"teacNames"`
			TeclTeacNames vodStringOrSlice `json:"teclTeacNames"`
			ClroName      string           `json:"clroName"`
			Week          int              `json:"week"`
			WeekNumber    int              `json:"weekNumber"`
		}
		if len(rawList) == 0 || string(rawList) == "null" {
			if feed.Data.RowCount == 0 && feed.Data.PageCount == 0 {
				return res, nil
			}
			return nil, core.NewFailure(core.ErrResponse)
		}
		if json.Unmarshal(rawList, &rows) != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		matched := make([]CanvasVideo, 0, len(rows))
		for _, r := range rows {
			recID := r.ID
			if recID <= 0 {
				recID = r.CourID
			}
			if recID <= 0 {
				recID = r.CourseID
			}
			if recID <= 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			begin := CleanField(r.CourBeginTime)
			if dateFilter != "" && !strings.HasPrefix(begin, dateFilter) {
				continue
			}
			teacher := string(r.TeacNames)
			if teacher == "" {
				teacher = string(r.TeclTeacNames)
			}
			week := r.Week
			if week <= 0 {
				week = r.WeekNumber
			}
			matched = append(matched, CanvasVideo{
				ID:        recID,
				Subject:   CleanField(r.SubjName),
				BeginTime: begin,
				EndTime:   CleanField(r.CourEndTime),
				Teacher:   teacher,
				Classroom: CleanField(r.ClroName),
				Week:      week,
			})
		}
		res.Total = len(matched)
		start := (page - 1) * limit
		if start < len(matched) {
			res.Items = matched[start:min(len(matched), start+limit)]
		}
		if len(matched) > start+limit {
			res.NextPage = new(page + 1)
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}
	header := fmt.Sprintf("课程 %d 课堂视频（共 %d 节）", out.CourseID, out.Total)
	if out.CourseName != "" {
		header = fmt.Sprintf("%s  [课程 %d · 共 %d 节]", out.CourseName, out.CourseID, out.Total)
	}
	if out.Note != "" {
		return out, header + "\n" + out.Note, nil
	}
	text := FormatRows(out.Items, out.NextPage, func(v CanvasVideo) string {
		parts := []string{fmt.Sprintf("[录播 %d]", v.ID)}
		if v.BeginTime != "" {
			span := v.BeginTime
			if v.EndTime != "" {
				if _, endClock, ok := strings.Cut(v.EndTime, " "); ok {
					span += "~" + endClock
				} else {
					span += "~" + v.EndTime
				}
			}
			parts = append(parts, span)
		}
		if v.Subject != "" {
			parts = append(parts, v.Subject)
		}
		if v.Teacher != "" {
			parts = append(parts, v.Teacher)
		}
		if v.Classroom != "" {
			parts = append(parts, v.Classroom)
		}
		return strings.Join(parts, "  ")
	})
	return out, header + "\n" + text, nil
}

type CanvasVideoSubtitlesQuery struct {
	Course    int    `json:"course" jsonschema:"Canvas 课程编号。"`
	Recording int    `json:"recording" jsonschema:"list_canvas_videos 返回的 recordingId。"`
	Query     string `json:"query,omitempty" jsonschema:"在本机按关键词筛选字幕段落。"`
	StartSec  *int   `json:"startSec,omitempty" jsonschema:"可选，仅返回结束时间不早于该秒数的片段。"`
	EndSec    *int   `json:"endSec,omitempty" jsonschema:"可选，仅返回开始时间不晚于该秒数的片段。"`
	Page      int    `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
	Limit     int    `json:"limit,omitempty" jsonschema:"每页段落数，1 至 100，默认 40。"`
}

type CanvasSubtitleSegment struct {
	StartSec  int    `json:"startSec"`
	EndSec    int    `json:"endSec"`
	TimeLabel string `json:"timeLabel"`
	Text      string `json:"text"`
}

type CanvasVideoSubtitles struct {
	CourseID    int                     `json:"courseId"`
	RecordingID int                     `json:"recordingId"`
	Total       int                     `json:"total"`
	Page        int                     `json:"page"`
	NextPage    *int                    `json:"nextPage,omitempty"`
	Note        string                  `json:"note"`
	Items       []CanvasSubtitleSegment `json:"items"`
}

func formatVideoTimestamp(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// GetCanvasVideoSubtitles reads timestamped AI ASR subtitles for a classroom recording.
func (c *Client) GetCanvasVideoSubtitles(ctx context.Context, q CanvasVideoSubtitlesQuery) (*CanvasVideoSubtitles, string, error) {
	if q.Course <= 0 || q.Recording <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	if q.StartSec != nil && *q.StartSec < 0 || q.EndSec != nil && *q.EndSec < 0 ||
		q.StartSec != nil && q.EndSec != nil && *q.EndSec < *q.StartSec {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, needle, err := pageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	limit, err := ValidateLimit(q.Limit, 40, 100)
	if err != nil {
		return nil, "", err
	}

	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasVideoSubtitles, error) {
		jwt, err := c.launchCanvasVideoJWT(ctx, token, q.Course)
		if err != nil {
			return nil, err
		}
		body, err := c.vodGet(ctx, jwt, fmt.Sprintf("/v1/course/ai/translate/%d", q.Recording), url.Values{"useOriginal": {"false"}})
		if err != nil {
			return nil, err
		}
		type rawCue struct {
			Bg  int64  `json:"bg"`
			Ed  int64  `json:"ed"`
			Res string `json:"res"`
		}
		var resp struct {
			OK     *bool `json:"ok"`
			DataOK *bool `json:"dataOk"`
			Data   struct {
				After  []rawCue `json:"afterAssemblyList"`
				Before []rawCue `json:"beforeAssemblyList"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &resp) != nil || (resp.OK != nil && !*resp.OK) || (resp.DataOK != nil && !*resp.DataOK) {
			return nil, core.NewFailure(core.ErrResponse)
		}
		source := resp.Data.After
		if len(source) == 0 {
			source = resp.Data.Before
		}
		res := &CanvasVideoSubtitles{
			CourseID:    q.Course,
			RecordingID: q.Recording,
			Page:        page,
			Note:        "字幕为交大课堂视频平台机器转写，专业术语与同音字可能存在误差，请结合课件核对。",
			Items:       []CanvasSubtitleSegment{},
		}
		if len(source) == 0 {
			res.Note = "该场录播暂无可用机器转写字幕（可能尚未生成或未开启转写）。"
			return res, nil
		}
		matched := make([]CanvasSubtitleSegment, 0, len(source))
		for _, seg := range source {
			text := CleanText(seg.Res, 2000)
			if text == "" {
				continue
			}
			startSec := max(0, int(seg.Bg/1000))
			endSec := max(startSec, int(seg.Ed/1000))
			if q.StartSec != nil && endSec < *q.StartSec {
				continue
			}
			if q.EndSec != nil && startSec > *q.EndSec {
				continue
			}
			if needle != "" && !strings.Contains(NormalizeSearch(text), needle) {
				continue
			}
			matched = append(matched, CanvasSubtitleSegment{
				StartSec:  startSec,
				EndSec:    endSec,
				TimeLabel: formatVideoTimestamp(startSec) + "-" + formatVideoTimestamp(endSec),
				Text:      text,
			})
		}
		res.Total = len(matched)
		start := (page - 1) * limit
		if start < len(matched) {
			res.Items = matched[start:min(len(matched), start+limit)]
		}
		if len(matched) > start+limit {
			res.NextPage = new(page + 1)
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}
	header := fmt.Sprintf("录播 %d 机器转写字幕（匹配 %d 段）\n%s", out.RecordingID, out.Total, out.Note)
	if len(out.Items) == 0 {
		return out, header, nil
	}
	text := FormatRows(out.Items, out.NextPage, func(seg CanvasSubtitleSegment) string {
		return fmt.Sprintf("[%s] %s", seg.TimeLabel, seg.Text)
	})
	return out, header + "\n" + text, nil
}

type CanvasVideoSummaryQuery struct {
	Course    int `json:"course" jsonschema:"Canvas 课程编号。"`
	Recording int `json:"recording" jsonschema:"list_canvas_videos 返回的 recordingId。"`
}

type CanvasVideoSkim struct {
	StartSec  int    `json:"startSec"`
	EndSec    int    `json:"endSec"`
	TimeLabel string `json:"timeLabel"`
	Overview  string `json:"overview"`
	Content   string `json:"content,omitempty"`
}

type CanvasVideoSummary struct {
	CourseID    int               `json:"courseId"`
	RecordingID int               `json:"recordingId"`
	Segments    []CanvasVideoSkim `json:"segments"`
	Outline     []string          `json:"outline"`
	Note        string            `json:"note"`
}

type rawMindmapNode struct {
	Label      string `json:"label"`
	TimeRanges []struct {
		Start int `json:"start"`
		End   int `json:"end"`
	} `json:"timeRanges"`
	Children []rawMindmapNode `json:"children"`
}

func flattenMindmap(nodes []rawMindmapNode, depth int, out *[]string) {
	if depth > 6 {
		return
	}
	for _, n := range nodes {
		if len(*out) >= 120 {
			return
		}
		label := CleanField(n.Label)
		if label != "" {
			prefix := strings.Repeat("  ", depth) + "- "
			if len(n.TimeRanges) > 0 && n.TimeRanges[0].Start >= 0 {
				prefix += fmt.Sprintf("[%s] ", formatVideoTimestamp(n.TimeRanges[0].Start))
			}
			*out = append(*out, prefix+label)
		}
		if len(n.Children) > 0 {
			flattenMindmap(n.Children, depth+1, out)
		}
	}
}

// GetCanvasVideoSummary fetches platform AI segmented summaries and knowledge outline.
func (c *Client) GetCanvasVideoSummary(ctx context.Context, q CanvasVideoSummaryQuery) (*CanvasVideoSummary, string, error) {
	if q.Course <= 0 || q.Recording <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasVideoSummary, error) {
		jwt, err := c.launchCanvasVideoJWT(ctx, token, q.Course)
		if err != nil {
			return nil, err
		}
		res := &CanvasVideoSummary{
			CourseID:    q.Course,
			RecordingID: q.Recording,
			Segments:    []CanvasVideoSkim{},
			Outline:     []string{},
			Note:        "总结由交大课堂视频平台异步生成，内容仅供参考，请结合原视频和课件核对。",
		}

		// 1. Segmented summary (documentSkims)
		if skimBody, err := c.vodGet(ctx, jwt, fmt.Sprintf("/v1/course/ai/summary/search/%d", q.Recording), nil); err == nil {
			var skimResp struct {
				Data struct {
					Skims []struct {
						Bg       int64  `json:"bg"`
						Ed       int64  `json:"ed"`
						Overview string `json:"overview"`
						Content  string `json:"content"`
					} `json:"documentSkims"`
				} `json:"data"`
			}
			if json.Unmarshal(skimBody, &skimResp) == nil {
				for _, sk := range skimResp.Data.Skims[:min(len(skimResp.Data.Skims), 50)] {
					ov := CleanField(sk.Overview)
					ct := CleanText(sk.Content, 1500)
					if ov == "" && ct == "" {
						continue
					}
					startSec := max(0, int(sk.Bg/1000))
					endSec := max(startSec, int(sk.Ed/1000))
					res.Segments = append(res.Segments, CanvasVideoSkim{
						StartSec:  startSec,
						EndSec:    endSec,
						TimeLabel: formatVideoTimestamp(startSec) + "-" + formatVideoTimestamp(endSec),
						Overview:  ov,
						Content:   ct,
					})
				}
			}
		}

		// 2. Knowledge mindmap (textSummary)
		if sumBody, err := c.vodGet(ctx, jwt, fmt.Sprintf("/v1/course/ai/textSummary/%d", q.Recording), nil); err == nil {
			var sumResp struct {
				Data struct {
					Mindmap *struct {
						Nodes []rawMindmapNode `json:"nodes"`
					} `json:"mindmap"`
				} `json:"data"`
			}
			if json.Unmarshal(sumBody, &sumResp) == nil && sumResp.Data.Mindmap != nil {
				flattenMindmap(sumResp.Data.Mindmap.Nodes, 0, &res.Outline)
			}
		}

		if len(res.Segments) == 0 && len(res.Outline) == 0 {
			res.Note = "该场录播暂无平台生成的 AI 总结或知识点大纲（可能仍在异步生成中）。"
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "录播 %d 平台 AI 总结\n%s\n", out.RecordingID, out.Note)
	if len(out.Segments) > 0 {
		b.WriteString("\n【分段总结】\n")
		for _, seg := range out.Segments {
			fmt.Fprintf(&b, "[%s] %s\n", seg.TimeLabel, seg.Overview)
			if seg.Content != "" {
				fmt.Fprintf(&b, "%s\n", seg.Content)
			}
		}
	}
	if len(out.Outline) > 0 {
		b.WriteString("\n【知识点大纲】\n")
		for _, line := range out.Outline {
			b.WriteString(line + "\n")
		}
	}
	return out, strings.TrimSpace(b.String()), nil
}
