package account

import (
	"bytes"
	"context"
	"fmt"

	ics "github.com/arran4/golang-ical"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type CalendarExport struct {
	Path   string `json:"path"`
	Events int    `json:"events"`
	Note   string `json:"note"`
}

func (c *Session) SaveCalendar(ctx context.Context, cal *ics.Calendar, name, note string) (*CalendarExport, string, error) {
	n := len(cal.Events())
	if n == 0 {
		return nil, "", &core.Failure{Code: core.ErrNotFound, Message: "范围内没有可导出的日程，未创建文件。" + note}
	}
	cal.SetProductId("-//SJTU-MCP//Local Calendar//ZH")
	var buf bytes.Buffer
	if err := cal.SerializeTo(&buf, ics.WithNewLine("\r\n")); err != nil || buf.Len() > 8<<20 {
		return nil, "", core.NewFailure(core.ErrInvalidData)
	}
	path, err := c.SaveDownload(ctx, LocalAttachmentFilename(name+".ics"), buf.Bytes())
	if err != nil {
		return nil, "", err
	}
	out := &CalendarExport{Path: path, Events: n, Note: note + " 文件含个人日程，请保存在私密位置。导入后不会自动更新。"}
	return out, fmt.Sprintf("已导出 %d 条日程到 %s\n%s", n, path, out.Note), nil
}
