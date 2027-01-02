package services

import (
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/bus"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/canvas"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/career"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/curriculum"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/dining"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/directory"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/gates"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/graduate"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/guides"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/hpc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/it"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jcourse"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwb"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/lectures"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/library"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/logistics"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/mail"
	campusmap "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/map"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/mirrors"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/news"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/notices"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/share"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shuiyuan"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/software"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/sports"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/study"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/teaching"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/templates"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/wj"
)

// SelectServices validates a comma-separated selection. Only nil selects all services.
func SelectServices(filter *string) ([]shared.ServiceMeta, error) {
	public := append(PublicServices(), DirectoryService())
	all := append(public, AccountServices()...)
	if filter == nil {
		return all, nil
	}
	wanted := map[string]bool{}
	for part := range strings.SplitSeq(*filter, ",") {
		id := strings.TrimSpace(part)
		if id == "" || wanted[id] {
			return nil, core.NewFailure(core.ErrUsage)
		}
		wanted[id] = true
	}
	includePublic := wanted["public"]
	delete(wanted, "public")
	var out []shared.ServiceMeta
	for i, svc := range all {
		id := string(svc.ID)
		if wanted[id] || includePublic && i < len(public) {
			out = append(out, svc)
			delete(wanted, id)
		}
	}
	if len(wanted) > 0 || len(out) == 0 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	return out, nil
}

// ScopedServerCommand validates the same launch options for printed and imported configurations.
func (c *Client) ScopedServerCommand(raw string) (core.ServerSpec, error) {
	if _, err := SelectServices(&raw); err != nil {
		return core.ServerSpec{}, err
	}
	if c.Store.UpdateBlocked {
		return core.ServerSpec{}, &core.Failure{Code: core.ErrStorage, Message: "本机更新未完成，暂时无法生成按服务启用的配置。请关闭可能占用旧版程序的客户端，再启动新版重试。"}
	}
	spec := c.Store.ServerCommand()
	spec.Args = append(spec.Args, "--services", raw)
	return spec, nil
}

// DirectoryService describes the standalone directory tab.
func DirectoryService() shared.ServiceMeta { return directory.Meta() }

func PublicServices() []shared.ServiceMeta {
	return []shared.ServiceMeta{
		jwc.Meta(),
		curriculum.Meta(),
		graduate.Meta(),
		templates.Meta(),
		lectures.Meta(),
		notices.Meta(),
		news.Meta(),
		career.Meta(),
		library.Meta(),
		study.Meta(),
		dining.Meta(),
		sports.Meta(),
		bus.Meta(),
		logistics.Meta(),
		gates.Meta(),
		campusmap.Meta(),
		software.Meta(),
		mirrors.Meta(),
		it.Meta(),
		hpc.Meta(),
		guides.Meta(),
	}
}

func AccountServices() []shared.ServiceMeta {
	return []shared.ServiceMeta{
		teaching.Meta(),
		canvas.Meta(),
		jcourse.Meta(),
		shuiyuan.Meta(),
		mail.Meta(),
		activity.Meta(),
		share.Meta(),
		wj.Meta(),
		pan.Meta(),
		jwb.Meta(),
	}
}
