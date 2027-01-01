package share

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type SharePoints struct {
	Points int `json:"points"`
}

// ShareMyRecordsQuery selects one personal Share history list.
type ShareMyRecordsQuery struct {
	Kind      string `json:"kind" jsonschema:"指定一类记录，purchases（已兑换资料，每页固定 6 条）、uploads（本人上传资料，每页固定 6 条）、point_logs（积分变动流水）。"`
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

// GetSharePoints decodes only the balance from the private profile.
func (c *Client) GetSharePoints(ctx context.Context, _ struct{}) (*SharePoints, string, error) {
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*SharePoints, error) {
		var profile struct {
			Points json.RawMessage `json:"points"`
		}
		if err := c.shareGet(ctx, token, "user/profile", nil, &profile); err != nil {
			return nil, err
		}
		var value *int
		if json.Unmarshal(profile.Points, &value) != nil {
			var nested struct {
				Points *int `json:"points"`
			}
			if json.Unmarshal(profile.Points, &nested) != nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			value = nested.Points
		}
		if value == nil || *value < 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &SharePoints{Points: *value}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("传承交大余额 %d 积分。", out.Points), nil
}

type historyCourse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

type historyMaterial struct {
	rawShareMaterial
	CreatedAt string        `json:"created_at"`
	Course    historyCourse `json:"course"`
	Class     struct {
		ID       int           `json:"id"`
		CourseID int           `json:"course_id"`
		Course   historyCourse `json:"course"`
		Teacher  struct {
			Name string `json:"name"`
		} `json:"teacher"`
	} `json:"class"`
}

// Uploads are flat. Purchases and some transactions include a nested material.
type historyRow struct {
	historyMaterial
	MaterialID int              `json:"material_id"`
	Material   *historyMaterial `json:"material"`
	PointType  string           `json:"type"`
	Delta      *int             `json:"delta"`
	Message    string           `json:"message"`
	Date       string           `json:"date"`
}

func (m historyMaterial) location() (int, int) {
	return cmp.Or(m.CourseID, m.Course.ID, m.Class.CourseID, m.Class.Course.ID), cmp.Or(m.ClassID, m.Class.ID)
}

func (out *ShareMyRecordsPage) appendRecord(r historyRow) error {
	if r.MaterialID < 0 || r.Material != nil && r.MaterialID > 0 && r.Material.ID != 0 && r.MaterialID != r.Material.ID {
		return core.NewFailure(core.ErrResponse)
	}
	if out.Kind == "point_logs" {
		if r.ID <= 0 || r.Delta == nil {
			return core.NewFailure(core.ErrResponse)
		}
		log := SharePointLog{ID: r.ID, Type: shared.CleanField(r.PointType), Delta: *r.Delta,
			Message: shared.CleanField(r.Message), CreatedAt: shared.CleanField(cmp.Or(r.CreatedAt, r.Date)), MaterialID: r.MaterialID}
		if m := r.Material; m != nil && !m.hidden() && m.ID > 0 {
			course, class := m.location()
			log.MaterialID = m.ID
			log.MaterialName = shared.CleanField(m.Name)
			log.MaterialURL = materialURL(course, class, m.ID)
		}
		out.PointLogs = append(out.PointLogs, log)
		return nil
	}
	m := r.historyMaterial
	if r.Material != nil {
		m = *r.Material
	}
	if out.Kind == "purchases" && m.hidden() {
		return nil
	}
	id := cmp.Or(r.MaterialID, m.ID)
	course, class := m.location()
	name := shared.CleanField(m.Name)
	if id <= 0 || course < 0 || class < 0 || name == "" || m.Points != nil && *m.Points < 0 || m.Size != nil && *m.Size < 0 {
		return core.NewFailure(core.ErrResponse)
	}
	item := SharePersonalRecord{ID: id, Name: name, CourseID: course, ClassID: class,
		CourseName: shared.CleanField(cmp.Or(m.Course.Name, m.Class.Course.Name)),
		CourseCode: shared.CleanField(cmp.Or(m.Course.Code, m.Class.Course.Code)),
		Teacher:    shared.CleanField(m.Class.Teacher.Name), Type: shared.CleanField(m.Type.Name),
		Extension: m.downloadableExtension(), Points: m.Points, Bytes: m.Size,
		CreatedAt: shared.CleanField(cmp.Or(r.CreatedAt, m.CreatedAt)), Restricted: m.hidden()}
	if !item.Restricted {
		item.URL = materialURL(course, class, id)
	}
	out.Materials = append(out.Materials, item)
	return nil
}

var pointTypes = map[string]string{"materials": "资料", "redeem": "合作兑换", "bonus": "奖励", "transfer": "转账"}

func (c *Client) ListShareMyRecords(ctx context.Context, q ShareMyRecordsQuery) (*ShareMyRecordsPage, string, error) {
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if page < 1 || page > 10000 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	path, label, limit := "", "", 6
	switch q.Kind {
	case "purchases", "uploads":
		if q.PointType != "" || q.Limit != nil {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
		path, label = "user/materials/purchase", "本人已兑换资料"
		if q.Kind == "uploads" {
			path, label = "user/materials/upload", "本人上传资料"
		}
	case "point_logs":
		path, label, limit = "user/log/points", "积分变动流水", 10
		if q.Limit != nil {
			limit = *q.Limit
		}
		if limit < 1 || limit > 50 || q.PointType != "" && pointTypes[q.PointType] == "" {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	params := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(limit)}}
	if q.PointType != "" {
		params.Set("type", q.PointType)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*ShareMyRecordsPage, error) {
		var data struct {
			Count   *int         `json:"count"`
			Records []historyRow `json:"records"`
		}
		if err := c.shareGet(ctx, token, path, params, &data); err != nil {
			return nil, err
		}
		if data.Count == nil || len(data.Records) > *data.Count || len(data.Records) > limit {
			return nil, core.NewFailure(core.ErrResponse)
		}
		res := &ShareMyRecordsPage{Kind: q.Kind, PointType: q.PointType, Total: *data.Count, Page: page}
		if res.Total > page*limit {
			res.NextPage = new(page + 1)
		}
		for _, r := range data.Records {
			if err := res.appendRecord(r); err != nil {
				return nil, err
			}
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}
	header := fmt.Sprintf("传承交大 · %s（共 %d 条 · 第 %d 页）\n", label, out.Total, page)
	if out.Kind == "point_logs" {
		return out, header + shared.FormatRows(out.PointLogs, out.NextPage, func(l SharePointLog) string {
			line := fmt.Sprintf("#%d  %+d  %s  %s", l.ID, l.Delta, cmp.Or(pointTypes[l.Type], l.Type), l.Message)
			if l.MaterialID > 0 {
				line += fmt.Sprintf("  资料 #%d %s", l.MaterialID, l.MaterialName)
			}
			return strings.TrimSpace(line + "  " + shared.LocalTime(l.CreatedAt) + "\n" + l.MaterialURL)
		}), nil
	}
	return out, header + shared.FormatRows(out.Materials, out.NextPage, func(m SharePersonalRecord) string {
		line := fmt.Sprintf("#%d %s  %s", m.ID, m.Name, strings.Join(strings.Fields(m.Type+" "+m.Extension+" "+m.CourseCode+" "+m.CourseName+" "+m.Teacher), " "))
		if m.Points != nil {
			line += fmt.Sprintf("  %d 积分", *m.Points)
		}
		if m.Restricted {
			line += "  站点限制"
		}
		return strings.TrimSpace(line + "  " + shared.LocalTime(m.CreatedAt) + "\n" + m.URL)
	}), nil
}
