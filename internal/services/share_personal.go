package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// SharePoints holds only the authenticated user's current Share point balance.
// Profile identity fields (id, name, nickname, account, student code, avatar) are intentionally omitted.
type SharePoints struct {
	Points int `json:"points"`
}

// ShareMyRecordsQuery selects one personal Share history list.
type ShareMyRecordsQuery struct {
	Kind      string `json:"kind" jsonschema:"按本人要求指定一类记录：purchases（已兑换资料，每页固定 6 条）、uploads（本人上传资料，每页固定 6 条）、point_logs（积分变动流水）。"`
	PointType string `json:"pointType,omitempty" jsonschema:"仅 kind=point_logs 可用。可选 materials（资料）、redeem（合作兑换）、bonus（奖励）、transfer（转账）。"`
	Page      *int   `json:"page,omitempty" jsonschema:"页码 1 至 10000，默认 1。"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"仅 kind=point_logs 可用，每页 1 至 50 条，默认 10 条。purchases 和 uploads 由站点固定每页 6 条。"`
}

// SharePersonalRecord is a projected material entry from the user's purchase or upload history.
type SharePersonalRecord struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	CourseID   int    `json:"courseId,omitempty"`
	CourseName string `json:"courseName,omitempty"`
	CourseCode string `json:"courseCode,omitempty"`
	ClassID    int    `json:"classId,omitempty"`
	Teacher    string `json:"teacher,omitempty"`
	Type       string `json:"type,omitempty"`
	Extension  string `json:"extension,omitempty"`
	Points     *int   `json:"points,omitempty"`
	Bytes      *int64 `json:"bytes,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
	Restricted bool   `json:"restricted,omitempty"`
	URL        string `json:"url,omitempty"`
}

// SharePointLog is a projected point transaction from user/log/points.
type SharePointLog struct {
	ID           int    `json:"id"`
	Type         string `json:"type,omitempty"`
	Delta        int    `json:"delta"`
	Message      string `json:"message,omitempty"`
	CreatedAt    string `json:"createdAt,omitempty"`
	MaterialID   int    `json:"materialId,omitempty"`
	MaterialName string `json:"materialName,omitempty"`
	MaterialURL  string `json:"materialUrl,omitempty"`
}

// ShareMyRecordsPage is a paginated personal Share history response.
type ShareMyRecordsPage struct {
	Kind      string                `json:"kind"`
	PointType string                `json:"pointType,omitempty"`
	Total     int                   `json:"total"`
	Page      int                   `json:"page"`
	NextPage  *int                  `json:"nextPage,omitempty"`
	Materials []SharePersonalRecord `json:"materials,omitempty"`
	PointLogs []SharePointLog       `json:"pointLogs,omitempty"`
}

type rawShareNestedCourse struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type rawShareNestedClass struct {
	ID       int                   `json:"id"`
	CourseID int                   `json:"course_id"`
	Course   *rawShareNestedCourse `json:"course"`
	Teacher  *struct {
		Name string `json:"name"`
	} `json:"teacher"`
}

type rawSharePersonalMaterial struct {
	rawShareMaterial
	CreatedAt string                `json:"created_at"`
	Course    *rawShareNestedCourse `json:"course"`
	Class     *rawShareNestedClass  `json:"class"`
}

func (m *rawSharePersonalMaterial) resolveCourseAndClass() (courseID int, courseName, courseCode string, classID int, teacher string) {
	courseID = m.CourseID
	classID = m.ClassID
	if m.Course != nil {
		if courseID == 0 {
			courseID = m.Course.ID
		}
		courseName = CleanField(m.Course.Name)
		courseCode = CleanField(m.Course.Code)
	}
	if m.Class != nil {
		if classID == 0 {
			classID = m.Class.ID
		}
		if courseID == 0 {
			courseID = m.Class.CourseID
		}
		if m.Class.Course != nil {
			if courseID == 0 {
				courseID = m.Class.Course.ID
			}
			if courseName == "" {
				courseName = CleanField(m.Class.Course.Name)
			}
			if courseCode == "" {
				courseCode = CleanField(m.Class.Course.Code)
			}
		}
		if m.Class.Teacher != nil {
			teacher = CleanField(m.Class.Teacher.Name)
		}
	}
	return
}

func sharePersonalURL(courseID, classID, materialID int) string {
	if courseID <= 0 || materialID <= 0 {
		return ""
	}
	if classID > 0 {
		return fmt.Sprintf("%s/course/%d/class/%d/material/%d", ShareOrigin, courseID, classID, materialID)
	}
	return fmt.Sprintf("%s/course/%d/material/%d", ShareOrigin, courseID, materialID)
}

func (m *rawSharePersonalMaterial) project(overrideTime string) (SharePersonalRecord, bool) {
	name := CleanField(m.Name)
	if m.ID <= 0 || name == "" || m.CourseID < 0 || m.ClassID < 0 ||
		(m.Points != nil && *m.Points < 0) || (m.Size != nil && *m.Size < 0) {
		return SharePersonalRecord{}, false
	}
	courseID, courseName, courseCode, classID, teacher := m.resolveCourseAndClass()
	if courseID < 0 || classID < 0 {
		return SharePersonalRecord{}, false
	}
	ts := CleanField(overrideTime)
	if ts == "" {
		ts = CleanField(m.CreatedAt)
	}
	return SharePersonalRecord{
		ID:         m.ID,
		Name:       name,
		CourseID:   courseID,
		CourseName: courseName,
		CourseCode: courseCode,
		ClassID:    classID,
		Teacher:    teacher,
		Type:       CleanField(m.Type.Name),
		Extension:  m.downloadableExtension(),
		Points:     m.Points,
		Bytes:      m.Size,
		CreatedAt:  ts,
		Restricted: m.hidden(),
		URL:        sharePersonalURL(courseID, classID, m.ID),
	}, true
}

func parseSharePointsField(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var direct int
	if err := json.Unmarshal(raw, &direct); err == nil {
		return direct, direct >= 0
	}
	var wrapped struct {
		Points *int `json:"points"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil && wrapped.Points != nil && *wrapped.Points >= 0 {
		return *wrapped.Points, true
	}
	return 0, false
}

// GetSharePoints reads the authenticated user's current point balance from user/profile,
// discarding personal identity fields.
func (c *Client) GetSharePoints(ctx context.Context, _ struct{}) (*SharePoints, string, error) {
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*SharePoints, error) {
		var raw struct {
			Points json.RawMessage `json:"points"`
		}
		if err := c.shareGet(ctx, token, "user/profile", nil, &raw); err != nil {
			return nil, err
		}
		pts, ok := parseSharePointsField(raw.Points)
		if !ok {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &SharePoints{Points: pts}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("传承交大当前积分余额：%d 积分。", out.Points), nil
}

func sharePointTypeLabel(kind string) string {
	switch kind {
	case "materials":
		return "资料"
	case "redeem":
		return "合作兑换"
	case "bonus":
		return "奖励"
	case "transfer":
		return "转账"
	default:
		return kind
	}
}

// ListShareMyRecords reads one personal Share history list: purchases, uploads, or point_logs.
func (c *Client) ListShareMyRecords(ctx context.Context, q ShareMyRecordsQuery) (*ShareMyRecordsPage, string, error) {
	const shareMaterialHistoryPageSize = 6
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if page < 1 || page > 10000 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	limit := 10
	switch q.Kind {
	case "purchases", "uploads":
		if q.PointType != "" || q.Limit != nil {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
		limit = shareMaterialHistoryPageSize
	case "point_logs":
		if q.Limit != nil {
			limit = *q.Limit
		}
		if limit < 1 || limit > 50 {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
		switch q.PointType {
		case "", "materials", "redeem", "bonus", "transfer":
		default:
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}

	params := url.Values{
		"page":      {strconv.Itoa(page)},
		"page_size": {strconv.Itoa(limit)},
	}
	if q.PointType != "" {
		params.Set("type", q.PointType)
	}

	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*ShareMyRecordsPage, error) {
		switch q.Kind {
		case "purchases", "uploads":
			endpoint := "user/materials/purchase"
			if q.Kind == "uploads" {
				endpoint = "user/materials/upload"
			}
			var data struct {
				Count   *int `json:"count"`
				Records []struct {
					rawSharePersonalMaterial
					MaterialID int                       `json:"material_id"`
					RecordTime string                    `json:"created_at"`
					Material   *rawSharePersonalMaterial `json:"material"`
				} `json:"records"`
			}
			if err := c.shareGet(ctx, token, endpoint, params, &data); err != nil {
				return nil, err
			}
			if data.Count == nil || *data.Count < 0 || len(data.Records) > limit || len(data.Records) > *data.Count {
				return nil, core.NewFailure(core.ErrResponse)
			}
			items := make([]SharePersonalRecord, 0, len(data.Records))
			for _, rec := range data.Records {
				mat := rec.rawSharePersonalMaterial
				overrideTime := ""
				if rec.Material != nil && rec.Material.ID > 0 {
					mat = *rec.Material
					overrideTime = rec.RecordTime
				} else if mat.ID == 0 && rec.MaterialID > 0 {
					mat.ID = rec.MaterialID
				}
				if q.Kind == "purchases" && mat.hidden() {
					continue
				}
				item, ok := mat.project(overrideTime)
				if !ok {
					return nil, core.NewFailure(core.ErrResponse)
				}
				items = append(items, item)
			}
			res := &ShareMyRecordsPage{
				Kind:      q.Kind,
				Total:     *data.Count,
				Page:      page,
				Materials: items,
			}
			if res.Total > page*limit {
				res.NextPage = new(page + 1)
			}
			return res, nil

		default: // point_logs
			var data struct {
				Count   *int `json:"count"`
				Records []struct {
					ID         int                       `json:"id"`
					Type       string                    `json:"type"`
					Delta      *int                      `json:"delta"`
					Message    string                    `json:"message"`
					Date       string                    `json:"date"`
					CreatedAt  string                    `json:"created_at"`
					MaterialID int                       `json:"material_id"`
					Material   *rawSharePersonalMaterial `json:"material"`
				} `json:"records"`
			}
			if err := c.shareGet(ctx, token, "user/log/points", params, &data); err != nil {
				return nil, err
			}
			if data.Count == nil || *data.Count < 0 || len(data.Records) > limit || len(data.Records) > *data.Count {
				return nil, core.NewFailure(core.ErrResponse)
			}
			logs := make([]SharePointLog, 0, len(data.Records))
			for _, r := range data.Records {
				if r.ID <= 0 || r.Delta == nil || r.MaterialID < 0 {
					return nil, core.NewFailure(core.ErrResponse)
				}
				ts := CleanField(r.CreatedAt)
				if ts == "" {
					ts = CleanField(r.Date)
				}
				item := SharePointLog{
					ID:         r.ID,
					Type:       CleanField(r.Type),
					Delta:      *r.Delta,
					Message:    CleanField(r.Message),
					CreatedAt:  ts,
					MaterialID: r.MaterialID,
				}
				if r.Material != nil && !r.Material.hidden() && r.Material.ID > 0 {
					if item.MaterialID == 0 {
						item.MaterialID = r.Material.ID
					}
					item.MaterialName = CleanField(r.Material.Name)
					courseID, _, _, classID, _ := r.Material.resolveCourseAndClass()
					item.MaterialURL = sharePersonalURL(courseID, classID, r.Material.ID)
				}
				logs = append(logs, item)
			}
			res := &ShareMyRecordsPage{
				Kind:      q.Kind,
				PointType: q.PointType,
				Total:     *data.Count,
				Page:      page,
				PointLogs: logs,
			}
			if res.Total > page*limit {
				res.NextPage = new(page + 1)
			}
			return res, nil
		}
	})
	if err != nil {
		return nil, "", err
	}

	switch out.Kind {
	case "purchases", "uploads":
		label := "本人已兑换资料"
		if out.Kind == "uploads" {
			label = "本人上传资料"
		}
		text := FormatRows(out.Materials, out.NextPage, func(item SharePersonalRecord) string {
			var parts []string
			parts = append(parts, fmt.Sprintf("#%d %s", item.ID, item.Name))
			if kind := strings.TrimSpace(item.Type + " " + item.Extension); kind != "" {
				parts = append(parts, kind)
			}
			if course := strings.TrimSpace(item.CourseCode + " " + item.CourseName); course != "" {
				parts = append(parts, course)
			}
			if item.Teacher != "" {
				parts = append(parts, item.Teacher)
			}
			if item.Points != nil {
				parts = append(parts, fmt.Sprintf("%d 积分", *item.Points))
			}
			if item.Restricted {
				parts = append(parts, "站点限制")
			}
			if item.CreatedAt != "" {
				parts = append(parts, LocalTime(item.CreatedAt))
			}
			line := strings.Join(parts, "  ")
			if item.URL != "" {
				line += "\n" + item.URL
			}
			return line
		})
		return out, fmt.Sprintf("传承交大 · %s（共 %d 条 · 第 %d 页）\n%s", label, out.Total, out.Page, text), nil
	default:
		text := FormatRows(out.PointLogs, out.NextPage, func(item SharePointLog) string {
			sign := strconv.Itoa(item.Delta)
			if item.Delta > 0 {
				sign = "+" + sign
			}
			var parts []string
			parts = append(parts, fmt.Sprintf("#%d  %s", item.ID, sign))
			if item.Type != "" {
				parts = append(parts, sharePointTypeLabel(item.Type))
			}
			if item.Message != "" {
				parts = append(parts, item.Message)
			}
			if item.MaterialName != "" {
				parts = append(parts, fmt.Sprintf("资料 #%d《%s》", item.MaterialID, item.MaterialName))
			} else if item.MaterialID > 0 {
				parts = append(parts, fmt.Sprintf("资料 #%d", item.MaterialID))
			}
			if item.CreatedAt != "" {
				parts = append(parts, LocalTime(item.CreatedAt))
			}
			line := strings.Join(parts, "  ")
			if item.MaterialURL != "" {
				line += "\n" + item.MaterialURL
			}
			return line
		})
		return out, fmt.Sprintf("传承交大 · 积分变动流水（共 %d 条 · 第 %d 页）\n%s", out.Total, out.Page, text), nil
	}
}
