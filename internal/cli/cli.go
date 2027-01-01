package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/webview"
)

// IO configures input/output streams and optional hooks for testing CLI behavior.
type IO struct {
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	IsTTY         func() bool
	JAccountLogin func(ctx context.Context, svc *services.Client, target core.Service, role string, onStep func(string, bool)) error
}

func (ioCfg *IO) defaults() IO {
	out := IO{
		Stdin:         os.Stdin,
		Stdout:        os.Stdout,
		Stderr:        os.Stderr,
		JAccountLogin: webview.LoginStandalone,
	}
	if ioCfg != nil {
		if ioCfg.Stdin != nil {
			out.Stdin = ioCfg.Stdin
		}
		if ioCfg.Stdout != nil {
			out.Stdout = ioCfg.Stdout
		}
		if ioCfg.Stderr != nil {
			out.Stderr = ioCfg.Stderr
		}
		if ioCfg.IsTTY != nil {
			out.IsTTY = ioCfg.IsTTY
		}
		if ioCfg.JAccountLogin != nil {
			out.JAccountLogin = ioCfg.JAccountLogin
		}
	}
	if out.IsTTY == nil {
		out.IsTTY = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
	}
	return out
}

// HelpText returns top-level CLI usage documentation.
func HelpText() string {
	return fmt.Sprintf(`%s %s  上海交通大学校园服务 · GUI + CLI + stdio MCP（非官方）

  sjtu-mcp           直接运行打开桌面引导界面；管道连接时自动提供 stdio MCP 服务
  gui                打开桌面引导界面
  install            打开桌面界面并直达「接入 Agent」页
  tools              按类别列出服务标识与工具数量，用 --services bus,dining 展开
  mcp                启动本地 MCP 服务，默认启用全部，可加 --services public
  search [关键词]    本地按分类、站名或用途搜校园网址，留空分组列出全部
  news               查交大新闻、学校通告与后勤通知（无需登录）
  jwc                查教务处通知、办事指南与校历（无需登录）
  curriculum         按年级或专业查学校公开培养计划（无需登录）
  graduate           查研究生院公告、附件与办事表格（无需登录）
  templates          找交大 PPT、Word 和毕业论文模板（无需登录）
  lectures           查学术讲座时间、地点与主讲人（无需登录）
  career             查就业网招聘、实习、宣讲会与双选会（无需登录）
  map                查校园地点、设施与开放时段（无需登录）
  library            查图书馆数据库、开放时间、通告和在馆人数（无需登录）
  study              按教学楼和教室号查自习教室（无需登录）
  bus                查校园巴士站点、通勤时刻和校区班车指南（无需登录）
  dining             查餐厅、档口、供餐餐次和就餐指数（无需登录）
  sports             查运动项目、场馆和常规时段（无需登录）
  gates              查校门时段、临时关闭与通行限制（无需登录）
  software           查校园正版软件、系统支持和授权说明（无需登录）
  mirrors            查交大开源镜像同步状态和使用帮助（无需登录）
  it                 查交大信息服务指南和常见问题（无需登录）
  hpc                检索交我算超算平台用户手册（无需登录）
  guides             搜索课程笔记、SJTU Wiki 和交大生存手册的目录（无需登录）
  login [服务]        默认登录教务网。教务网、第二课堂、传承交大使用 jAccount 窗口
  status [服务]       在线检查指定服务或全部服务
  timetable          查询本人本科或研究生课表、每日空档和上课时间表
  exams              查本人考试安排，支持明文日历导出
  activity           按类型、名额查活动和本人报名状态，仅在原页报名。
  share              查询传承交大资料、赞踩和评论，兑换或下载单份资料
  canvas             查课程、作业、测验安排、章节、公告和文件
  jcourse            查课程、点评和教师
  shuiyuan           查看分类、主题、楼层和搜索
  mail               在线查询邮件、阅读和下载附件
  logout [服务]       清除指定服务的本机凭据，省略时退出全部
  doctor             检查本地目录、系统钥匙串和系统 WebView
  config             输出 MCP 客户端配置。用 --services jwc,canvas 限定启用的服务

需登录的服务   teaching / share / activity / canvas / jcourse / shuiyuan / mail
  sjtu-mcp login --role teacher   教师登录教务网，默认 student（学生），重新登录成功会替换原连接
  sjtu-mcp login canvas
  sjtu-mcp canvas courses --query 数学
  sjtu-mcp jcourse courses --query 数据结构
  sjtu-mcp shuiyuan search --query 图书馆
  sjtu-mcp mail search --unread --limit 5
  sjtu-mcp mail --help        查看某个服务的子命令与参数
  login <服务> --stdin        从管道读入凭据（教务网除外）
  logout shuiyuan --revoke    同时撤销水源的远端授权

查课示例
  sjtu-mcp timetable --periods      常规上课时间（无需登录）
  sjtu-mcp timetable --free --tomorrow   查明天未排课的连续节次，省略日期默认今天
  sjtu-mcp timetable --week current --export-ics   导出本周明文日历，支持 1 至 30、next、all
  sjtu-mcp timetable --today
  sjtu-mcp timetable --graduate --today   研究生课表，也支持 --free 和 --export-ics
  sjtu-mcp timetable --week next
  sjtu-mcp timetable --date 2026-09-20  按日查课时另列已知调课参考
  sjtu-mcp timetable --week 3 --weekday 2
  sjtu-mcp timetable --semester 2026-2027-1
  sjtu-mcp exams [--semester 学期] [--page 页码]  默认当前学期，每页 30 条
  sjtu-mcp exams --export-ics [--semester 学期]   将课名、考试时间和考场明文保存到本机

通用参数
  --json                 输出结构化 JSON
  -h, --help             查看用法
  -v, --version          查看版本

官网与下载  https://sjtumcp.changyo.me
请仅在学校官方页面或本机登录提示中输入凭据，勿将密码、密钥或 Cookie 发给助手。`, core.DisplayName, core.Version)
}

var (
	digitsOnly   = regexp.MustCompile(`^\d+$`)
	creditNumber = regexp.MustCompile(`^\d+(\.\d+)?$`)
	oneTwoDigits = regexp.MustCompile(`^\d{1,2}$`)
)

type parsedFlags struct {
	positionals []string
	values      map[string]string
	bools       map[string]bool
}

func parseStrictFlags(args []string, valueFlags, boolFlags map[string]bool) (parsedFlags, error) {
	res := parsedFlags{
		values: map[string]string{},
		bools:  map[string]bool{},
	}
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-h" {
			arg = "--help"
		} else if arg == "-v" {
			arg = "--version"
		}
		if strings.HasPrefix(arg, "--") {
			name := arg[2:]
			var inlineVal string
			hasInline := false
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				inlineVal = name[eq+1:]
				name = name[:eq]
				hasInline = true
			}
			if seen[name] {
				return res, core.NewFailure(core.ErrUsage)
			}
			if boolFlags[name] {
				if hasInline {
					return res, core.NewFailure(core.ErrUsage)
				}
				seen[name] = true
				res.bools[name] = true
				continue
			}
			if valueFlags[name] {
				val := inlineVal
				if !hasInline {
					if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") || args[i+1] == "-h" || args[i+1] == "-v" {
						return res, core.NewFailure(core.ErrUsage)
					}
					i++
					val = args[i]
				}
				seen[name] = true
				res.values[name] = val
				continue
			}
			return res, core.NewFailure(core.ErrUsage)
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			return res, core.NewFailure(core.ErrUsage)
		}
		res.positionals = append(res.positionals, arg)
	}
	return res, nil
}

func writeOut(w io.Writer, asJSON bool, data any, text string) error {
	if asJSON {
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(w, string(b))
		return err
	}
	_, err := fmt.Fprintln(w, text)
	return err
}

const MCPHelp = `sjtu-mcp tools [--services 服务列表] [--query 关键词] [--json]
  离线查看服务标识。按服务展开工具，或按工具名、用途检索。多个词用空格分隔，须全部匹配，例如 sjtu-mcp tools --query "Canvas 截止"。
sjtu-mcp config [--services 服务列表]
  打印相应的 MCP 客户端配置，不改动已有配置文件。
sjtu-mcp mcp [--services 服务列表]
  省略时启用全部工具。用英文逗号分隔服务标识，例如 jwc,library,bus。
  public 表示所有无需登录的服务，含校园网址。public,canvas 还会启用 Canvas。
  选择服务会启用该服务下的全部工具。范围只对按此参数启动的进程生效。`

func selectedServices(pf parsedFlags) ([]services.ServiceMeta, error) {
	if raw, ok := pf.values["services"]; ok {
		return services.SelectServices(&raw)
	}
	return services.SelectServices(nil)
}

// MCPToolNames uses nil only for the legacy invocation with no options.
func MCPToolNames(args []string) (map[string]bool, error) {
	if len(args) == 0 {
		return nil, nil
	}
	pf, err := parseStrictFlags(args, map[string]bool{"services": true}, nil)
	if err != nil || len(pf.positionals) > 0 || pf.values["services"] == "" {
		return nil, core.NewFailure(core.ErrUsage)
	}
	selected, err := selectedServices(pf)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, svc := range selected {
		for _, tool := range svc.Tools {
			names[tool.Name] = true
		}
	}
	return names, nil
}

func listTools(w io.Writer, pf parsedFlags) error {
	selected, err := selectedServices(pf)
	if err != nil {
		return err
	}
	var terms []string
	if raw, ok := pf.values["query"]; ok {
		s, err := services.ValidateKeyword(raw)
		if err != nil {
			return err
		}
		terms = strings.Fields(services.NormalizeSearch(s))
	}
	details := pf.values["services"] != "" || len(terms) > 0
	group := ""
	total := 0
	var lines []string
	matches := []services.ServiceMeta{}
	for _, svc := range selected {
		if len(terms) > 0 {
			label := svc.Group + " " + string(svc.ID) + " " + svc.Name + " "
			found := []services.ToolMeta{}
		tools:
			for _, tool := range svc.Tools {
				text := services.NormalizeSearch(label + tool.Name + " " + tool.Description)
				for _, term := range terms {
					if !strings.Contains(text, term) {
						continue tools
					}
				}
				found = append(found, tool)
			}
			if len(found) == 0 {
				continue
			}
			svc.Tools = found
		}
		if group != svc.Group {
			group = svc.Group
			lines = append(lines, "", "【"+group+"】")
		}
		total += len(svc.Tools)
		lines = append(lines, fmt.Sprintf("%s  %s（%d）", svc.ID, svc.Name, len(svc.Tools)))
		if details {
			for _, tool := range svc.Tools {
				if tool.StudentOnly {
					tool.Description = "仅限学生 · " + tool.Description
				}
				lines = append(lines, "  "+tool.Name+"  "+tool.Description)
			}
		}
		matches = append(matches, svc)
	}
	header := fmt.Sprintf("%d 个服务，共 %d 个工具", len(matches), total)
	if !details {
		header += "。用 tools --services bus,dining 展开，或用 tools --query 课表 查找。"
	}
	return writeOut(w, pf.bools["json"], map[string]any{"services": matches, "total": total}, header+"\n"+strings.Join(lines, "\n"))
}

// Run executes a non-GUI, non-MCP CLI command and returns an exit code (0 or 1).
func Run(ctx context.Context, svc *services.Client, args []string, ioCfg *IO) int {
	streams := ioCfg.defaults()
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
			break
		}
	}
	code, err := dispatch(ctx, svc, args, streams)
	if err != nil {
		f := core.SafeFailure(err)
		if asJSON {
			b, _ := json.Marshal(map[string]any{"error": f})
			_, _ = fmt.Fprintln(streams.Stdout, string(b))
		} else {
			_, _ = fmt.Fprintln(streams.Stderr, f.Message)
		}
		return 1
	}
	return code
}

func dispatch(ctx context.Context, svc *services.Client, args []string, streams IO) (int, error) {
	if len(args) == 0 {
		return 0, writeOut(streams.Stdout, false, nil, HelpText())
	}
	cmd := args[0]
	switch cmd {
	case "-h", "--help", "help":
		pf, err := parseStrictFlags(args[1:], nil, map[string]bool{"json": true, "help": true})
		if err != nil || len(pf.positionals) > 0 {
			return 1, core.NewFailure(core.ErrUsage)
		}
		h := HelpText()
		return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	case "-v", "--version":
		pf, err := parseStrictFlags(args[1:], nil, map[string]bool{"json": true, "version": true})
		if err != nil || len(pf.positionals) > 0 {
			return 1, core.NewFailure(core.ErrUsage)
		}
		return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]string{"name": core.AppName, "version": core.Version}, core.Version)
	case "activity", "share", "canvas", "jcourse", "shuiyuan", "mail", "news", "jwc", "curriculum", "graduate", "templates", "lectures", "career", "map", "library", "study", "bus", "dining", "sports", "gates", "software", "mirrors", "it", "hpc", "guides":
		return 0, runServiceSubcommand(ctx, svc, args, streams)
	case "search":
		pf, err := parseStrictFlags(args[1:], nil, map[string]bool{"json": true, "help": true})
		if err != nil {
			return 1, err
		}
		if pf.bools["help"] {
			h := HelpText()
			return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
		}
		found := services.SearchDirectory(strings.Join(pf.positionals, " "))
		return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]any{"services": found}, services.FormatDirectory(found))
	case "config", "tools":
		pf, err := parseStrictFlags(args[1:], map[string]bool{"services": true, "query": cmd == "tools"}, map[string]bool{"json": true, "local": cmd == "config", "help": true})
		if err != nil || len(pf.positionals) > 0 {
			return 1, core.NewFailure(core.ErrUsage)
		}
		if pf.bools["help"] {
			return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": MCPHelp}, MCPHelp)
		}
		if cmd == "tools" {
			return 0, listTools(streams.Stdout, pf)
		}
		spec := svc.Store.ServerCommand()
		if raw, ok := pf.values["services"]; ok {
			spec, err = svc.ScopedServerCommand(raw)
			if err != nil {
				return 1, err
			}
		}
		if spec.Command == "" {
			return 1, core.NewFailure(core.ErrStorage)
		}
		cfg := map[string]any{
			"mcpServers": map[string]any{
				"sjtu": spec,
			},
		}
		pretty, _ := json.MarshalIndent(cfg, "", "  ")
		return 0, writeOut(streams.Stdout, pf.bools["json"], cfg, string(pretty))
	case "doctor":
		pf, err := parseStrictFlags(args[1:], nil, map[string]bool{"json": true, "help": true})
		if err != nil || len(pf.positionals) > 0 {
			return 1, core.NewFailure(core.ErrUsage)
		}
		report := webview.RunDoctor(svc.Store)
		lines := make([]string, 0, len(report.Checks))
		for _, c := range report.Checks {
			mark := "[失败]"
			if c.OK {
				mark = "[通过]"
			}
			lines = append(lines, fmt.Sprintf("%s %s  %s", mark, c.Label, c.Message))
		}
		exitCode := 0
		if !report.OK {
			exitCode = 1
		}
		return exitCode, writeOut(streams.Stdout, pf.bools["json"], report, strings.Join(lines, "\n"))
	case "status":
		pf, err := parseStrictFlags(args[1:], nil, map[string]bool{"json": true, "help": true})
		if err != nil || len(pf.positionals) > 1 {
			return 1, core.NewFailure(core.ErrUsage)
		}
		if len(pf.positionals) == 1 {
			id, ok := core.ParseService(pf.positionals[0])
			if !ok {
				return 1, core.NewFailure(core.ErrUsage)
			}
			st := svc.CheckService(ctx, id)
			exitCode := 0
			if st.State == "expired" || st.State == "unavailable" {
				exitCode = 1
			}
			return exitCode, writeOut(streams.Stdout, pf.bools["json"], st, services.FormatStatusLines([]services.ServiceState{st}))
		}
		summary := svc.CheckAllServices(ctx)
		exitCode := 0
		for _, item := range summary.Services {
			if item.State == "expired" || item.State == "unavailable" {
				exitCode = 1
				break
			}
		}
		return exitCode, writeOut(streams.Stdout, pf.bools["json"], summary, services.FormatStatusLines(summary.Services))
	case "logout":
		pf, err := parseStrictFlags(args[1:], nil, map[string]bool{"json": true, "revoke": true, "help": true})
		if err != nil || len(pf.positionals) > 1 {
			return 1, core.NewFailure(core.ErrUsage)
		}
		var target core.Service
		if len(pf.positionals) == 1 {
			var ok bool
			target, ok = core.ParseService(pf.positionals[0])
			if !ok {
				return 1, core.NewFailure(core.ErrUsage)
			}
		}
		if pf.bools["revoke"] && target != core.ServiceShuiyuan {
			return 1, core.NewFailure(core.ErrUsage)
		}
		if pf.bools["revoke"] {
			if err := svc.RevokeAndLogoutShuiyuan(ctx); err != nil {
				return 1, err
			}
			return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]string{"state": "signed_out"}, "已撤销水源授权并清除本机登录状态。")
		}
		if err := svc.Store.Logout(ctx, target, ""); err != nil {
			return 1, err
		}
		scope := "全部服务"
		if target != "" {
			scope = core.ServiceNames[target]
		}
		return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]string{"state": "signed_out"},
			fmt.Sprintf("已清除%s的本机登录状态。学校和其他应用的会话保持不变。", scope))
	case "login":
		return 0, runLoginCommand(ctx, svc, args[1:], streams)
	case "timetable":
		return 0, runTimetableCommand(ctx, svc, args[1:], streams)
	case "exams":
		return 0, runExamsCommand(ctx, svc, args[1:], streams)
	default:
		return 1, core.NewFailure(core.ErrUsage)
	}
}

func runLoginCommand(ctx context.Context, svc *services.Client, args []string, streams IO) error {
	pf, err := parseStrictFlags(args, map[string]bool{"role": true}, map[string]bool{"json": true, "stdin": true, "help": true})
	if err != nil || len(pf.positionals) > 1 {
		return core.NewFailure(core.ErrUsage)
	}
	target := core.ServiceTeaching
	if len(pf.positionals) == 1 {
		var ok bool
		target, ok = core.ParseService(pf.positionals[0])
		if !ok {
			return core.NewFailure(core.ErrUsage)
		}
	}
	role, specified := pf.values["role"]
	if specified && (target != core.ServiceTeaching || !core.ValidTeachingRole(role)) {
		return &core.Failure{Code: core.ErrUsage, Message: "只有教学信息服务网支持 --role，请选择 student（学生）或 teacher（教师）。"}
	}
	if target == core.ServiceTeaching && !specified {
		role = core.RoleStudent
	}
	if pf.bools["help"] {
		h := HelpText()
		if target == core.ServiceActivity || target == core.ServiceShare {
			h = serviceHelpText(string(target))
		}
		return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}
	useStdin := pf.bools["stdin"]
	if useStdin && target == core.ServiceTeaching {
		return core.NewFailure(core.ErrUsage)
	}
	connected := func() error {
		if target == core.ServiceTeaching {
			message := "已连接教学信息服务网（学生）。\n试试 sjtu-mcp timetable --today"
			if role == core.RoleTeacher {
				message = "已连接教学信息服务网（教师）。可让助手查询开课信息、教学大纲和培养方案，具体以学校授权为准。"
			}
			return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"state": "connected", "role": role}, message)
		}
		return writeOut(streams.Stdout, pf.bools["json"], map[string]any{"state": "connected", "service": target},
			fmt.Sprintf("已连接%s。运行 sjtu-mcp %s --help 查看命令。", core.ServiceNames[target], target))
	}
	if !useStdin && webview.SupportsJAccount(target) {
		if !pf.bools["json"] {
			_, _ = fmt.Fprintln(streams.Stderr, "正在打开系统原生 WebView 窗口。请仅在学校官方页面输入 jAccount 凭据。")
		}
		if err := streams.JAccountLogin(ctx, svc, target, role, func(step string, _ bool) {
			if !pf.bools["json"] {
				_, _ = fmt.Fprintln(streams.Stderr, step)
			}
		}); err != nil {
			return err
		}
		return connected()
	}

	isTTY := streams.IsTTY()
	if isTTY == useStdin {
		return core.NewFailure(core.ErrTerminal)
	}
	if err := svc.Store.CheckDirectory(); err != nil {
		return err
	}
	if err := svc.Store.CheckKeychain(); err != nil {
		return err
	}

	var ch *services.ShuiyuanChallenge
	if target == core.ServiceShuiyuan {
		ch, err = services.NewShuiyuanAuthorization()
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(streams.Stderr, "水源要求非官方客户端取得社区书面许可。请阅读 https://shuiyuan.sjtu.edu.cn/tos ，仅在已获许可时打开下方链接，核对 sjtu-mcp 只申请读取权限。")
		_, _ = fmt.Fprintln(streams.Stderr, "如需撤销远端授权，请在本机退出或换号前运行 sjtu-mcp logout shuiyuan --revoke。")
		_, _ = fmt.Fprintln(streams.Stderr, ch.URL)
	} else if !useStdin {
		switch target {
		case core.ServiceCanvas:
			_, _ = fmt.Fprintln(streams.Stderr, "仅供本人在本机使用。打开 https://oc.sjtu.edu.cn/profile/settings 获取自己的访问令牌。")
		case core.ServiceJCourse:
			_, _ = fmt.Fprintln(streams.Stderr, "请在 https://course.sjtu.plus/api-key 创建个人 API Key。")
		case core.ServiceMail:
			_, _ = fmt.Fprintln(streams.Stderr, "连接 mail.sjtu.edu.cn 的加密收信服务。若学校要求专用密码，请使用邮件客户端专用密码。")
		}
	}

	expectedLines := 1
	if target == core.ServiceMail {
		expectedLines = 2
	}
	var inputs []string
	if useStdin {
		inputs, err = readExactLines(streams.Stdin, expectedLines)
		if err != nil {
			return err
		}
	} else {
		switch target {
		case core.ServiceMail:
			addr, err := readHiddenPrompt(streams.Stderr, "交大邮箱地址")
			if err != nil {
				return err
			}
			pass, err := readHiddenPrompt(streams.Stderr, "邮箱密码")
			if err != nil {
				return err
			}
			inputs = []string{addr, pass}
		case core.ServiceShuiyuan:
			val, err := readHiddenPrompt(streams.Stderr, "授权页面显示的密文")
			if err != nil {
				return err
			}
			inputs = []string{val}
		default:
			if !target.UsesToken() {
				return core.NewFailure(core.ErrUsage)
			}
			label := core.ServiceNames[target] + " 访问令牌"
			if target == core.ServiceJCourse {
				label = "选课社区 API Key"
			}
			val, err := readHiddenPrompt(streams.Stderr, label)
			if err != nil {
				return err
			}
			inputs = []string{val}
		}
	}

	switch target {
	default:
		err = svc.LoginToken(ctx, target, inputs[0])
	case core.ServiceShuiyuan:
		err = svc.LoginShuiyuan(ctx, ch, inputs[0])
	case core.ServiceMail:
		err = svc.LoginMail(ctx, inputs[0], inputs[1])
	}
	if err != nil {
		return err
	}
	return connected()
}

func readExactLines(r io.Reader, expected int) ([]string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 16385))
	if err != nil || len(raw) > 16384 {
		return nil, core.NewFailure(core.ErrInvalidCredential)
	}
	text := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) != expected {
		return nil, core.NewFailure(core.ErrInvalidCredential)
	}
	return lines, nil
}

func readHiddenPrompt(stderr io.Writer, label string) (string, error) {
	_, _ = fmt.Fprintf(stderr, "%s（输入不显示）  ", label)
	raw, err := term.ReadPassword(int(os.Stdin.Fd()))
	_, _ = fmt.Fprintln(stderr)
	if err != nil {
		return "", core.NewFailure(core.ErrCancelled)
	}
	return string(raw), nil
}

func runExamsCommand(ctx context.Context, svc *services.Client, args []string, streams IO) error {
	pf, err := parseStrictFlags(args, map[string]bool{"semester": true, "page": true}, map[string]bool{"export-ics": true, "json": true, "help": true})
	if err != nil || len(pf.positionals) > 0 {
		return core.NewFailure(core.ErrUsage)
	}
	if pf.bools["help"] {
		h := HelpText()
		return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}
	term, provided := pf.values["semester"]
	if provided && term == "" {
		return core.NewFailure(core.ErrUsage)
	}
	q := services.TeachingTermQuery{Semester: term}
	if raw, ok := pf.values["page"]; ok {
		page, err := parsePosInt(raw)
		if err != nil || page > 10000 || pf.bools["export-ics"] {
			return core.NewFailure(core.ErrUsage)
		}
		q.Page = &page
	}
	if pf.bools["export-ics"] {
		data, text, err := svc.ExportExamCalendar(ctx, services.ExamCalendarQuery{Semester: term, ConfirmSave: true})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	data, err := svc.ExamSchedule(ctx, q)
	if err != nil {
		return err
	}
	items, ok := data["items"].([]map[string]any)
	if !ok {
		return core.NewFailure(core.ErrInvalidData)
	}
	var next *int
	if n, ok := data["nextPage"].(int); ok {
		next = &n
	}
	text := services.FormatRows(items, next, func(item map[string]any) string {
		var parts []string
		for _, key := range []string{"courseName", "exam", "time", "campus", "room", "format", "assessment"} {
			if value := item[key]; value != nil && value != "" {
				parts = append(parts, fmt.Sprint(value))
			} else if key == "time" {
				parts = append(parts, "时间待定")
			}
		}
		return strings.Join(parts, "  ")
	})
	return writeOut(streams.Stdout, pf.bools["json"], data, fmt.Sprintf("%v 学期考试安排（上海时间）\n%s", data["semester"], text))
}

func runTimetableCommand(ctx context.Context, svc *services.Client, args []string, streams IO) error {
	pf, err := parseStrictFlags(
		args,
		map[string]bool{"semester": true, "week": true, "weekday": true, "date": true},
		map[string]bool{"json": true, "today": true, "tomorrow": true, "help": true, "periods": true, "free": true, "export-ics": true, "graduate": true},
	)
	if err != nil || len(pf.positionals) > 0 {
		return core.NewFailure(core.ErrUsage)
	}
	if pf.bools["help"] {
		h := HelpText()
		return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}
	for _, value := range pf.values {
		if value == "" {
			return core.NewFailure(core.ErrUsage)
		}
	}
	dateCount := 0
	if pf.values["date"] != "" {
		dateCount++
	}
	if pf.bools["today"] {
		dateCount++
	}
	if pf.bools["tomorrow"] {
		dateCount++
	}
	if dateCount > 1 {
		return core.NewFailure(core.ErrUsage)
	}

	var q services.TimetableQuery
	q.Graduate = pf.bools["graduate"]
	q.Semester = pf.values["semester"]
	if w, ok := pf.values["week"]; ok {
		if w == "current" || w == "next" || w == "all" && pf.bools["export-ics"] {
			q.Week = w
		} else {
			if !oneTwoDigits.MatchString(w) {
				return core.NewFailure(core.ErrUsage)
			}
			n, _ := strconv.Atoi(w)
			q.Week = n
		}
	}
	if wd, ok := pf.values["weekday"]; ok {
		if !oneTwoDigits.MatchString(wd) {
			return core.NewFailure(core.ErrUsage)
		}
		q.Weekday, _ = strconv.Atoi(wd)
	}
	if pf.bools["today"] {
		q.Date = "today"
	} else if pf.bools["tomorrow"] {
		q.Date = "tomorrow"
	} else {
		q.Date = pf.values["date"]
	}

	if pf.bools["export-ics"] {
		if pf.bools["free"] || pf.bools["periods"] || dateCount > 0 || pf.values["weekday"] != "" {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.ExportTimetableCalendar(ctx, services.TimetableCalendarQuery{Semester: q.Semester, Week: q.Week, Graduate: q.Graduate, ConfirmSave: true})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	if pf.bools["periods"] {
		if len(pf.values) != 0 || dateCount > 0 || pf.bools["free"] {
			return core.NewFailure(core.ErrUsage)
		}
		data, text := services.ClassTimes()
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	if pf.bools["free"] {
		if q.Week != nil || pf.values["weekday"] != "" {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.FreePeriods(ctx, services.FreePeriodsQuery{Date: q.Date, Semester: q.Semester, Graduate: q.Graduate})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	data, err := svc.FetchTimetable(ctx, q)
	if err != nil {
		return err
	}
	return writeOut(streams.Stdout, pf.bools["json"], data, services.FormatTimetable(data))
}

func parsePosInt(v string) (int, error) {
	if !digitsOnly.MatchString(v) {
		return 0, core.NewFailure(core.ErrUsage)
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, core.NewFailure(core.ErrUsage)
	}
	return n, nil
}

func serviceHelpText(svcName string) string {
	switch svcName {
	case "share":
		return `sjtu-mcp login share  在独立窗口使用 jAccount 登录传承交大
  share courses --query 课名或课号
    关键词会发往传承交大。课程编号与其他站点不同。
  share materials --course 课程编号 [--query 关键词] [--class 班级编号 | --unarchived] [--page 页码]
    查看资料编号、标价、赞踩、评论数和本人兑换状态。
  share feedback --id 资料编号 [--comment-id 主评论编号] [--page 页码]
    查看资料赞踩和评论，传入主评论编号可查看该条下的回复。
  share purchase --id 资料编号 [--points 清单标价]
    直接兑换一份资料并扣除积分，通常不可退。可用 --points 指定接受的标价。
  share download --id 资料编号 [--output 本机目录或文件路径]
    直接下载已拥有的资料。默认保存在 SJTU-MCP 下载目录，不会自动兑换或扣分。
  --json  输出结构化数据`
	case "activity":
		return `sjtu-mcp login activity  在独立窗口使用 jAccount 登录第二课堂
  activity types
  activity list [--type 类型编号] [--page 页码] [--available] [--query 关键词]
  activity list --hot [--type 类型编号] [--query 关键词]
    默认类型 1。只在返回页中筛选名称、地点、主办方或主讲人。
  activity detail --id 活动编号
    查看本人报名状态。报名、取消和录取情况请在活动平台核对。
  --json  输出结构化数据`
	case "templates":
		return `sjtu-mcp templates  交大模板与写作资料（无需登录）
  templates search [--category all|campus|undergraduate|graduate|community] [--query 关键词] [--page 页码]
    依次为全部、校园通用、本科毕设、研究生论文、SJTUG 社区示例。只提供链接
  --json  输出结构化数据`
	case "hpc":
		return `sjtu-mcp hpc  交我算手册（无需登录）
  hpc search [--topic 栏目] [--query 关键词] [--page 页码]
    start 入门、accounts 账号、login 登录、system 计算与存储、job 作业与队列
    transport 数据传输、studio 可视化平台、app 软件、container 容器、faq 常见问题
    在本机搜栏目、篇名和小节标题，如 --query "Slurm 环境变量"。省略关键词按篇浏览
  --json  输出结构化数据`
	case "guides":
		return `sjtu-mcp guides  学生社区经验目录（无需登录）
  guides notes [--category all|math|cs|ai|ee|physics|general] [--query 课程号或名称] [--page 页码]
    本机检索学生公开分享的往年课程笔记，返回 GitHub 来源链接。试试 guides notes --query 高数
  guides search [--query 关键词] [--source wiki|manual] [--page 页码]
    例如 guides search --query "本科生 选课" --source wiki
    默认搜索两份目录，返回标题、上级栏目和原文链接。政策请核对校方最新通知
  --json  输出结构化数据`
	case "it":
		return `sjtu-mcp it  网络信息中心（无需登录）
  it list [--service 服务标识] [--query 关键词]
    不指定服务时列出服务目录。指定后在该项使用说明和常见问题中按标题筛选
    例如 it list --service wifi --query eduroam
  it read --id 文章编号
    阅读站内指南正文与更新时间，图片、附件和操作步骤请核对原页
  --json  输出结构化数据`
	case "mirrors":
		return `sjtu-mcp mirrors  交大开源镜像（无需登录）
  mirrors list [--query 项目名] [--page 页码]
    例如 mirrors list --query pip
    列出同步状态、上次成功时间和配置帮助链接，不修改软件源
  --json  输出结构化数据`
	case "software":
		return `sjtu-mcp software  正版软件（无需登录）
  software list [--query 名称或类别]
    例如 software list --query 科学计算
  software detail --id 目录返回的编号
    查校方标注的版本、支持系统、授权关键词和帮助栏目
  --json  输出结构化数据`
	case "gates":
		return `sjtu-mcp gates  校门通行（无需登录）
  gates list [--campus 校区] [--query 门名或地址]
    查看交大生活公布的关闭标记、分时段安排、车辆限制和进出方向
    例如 gates list --campus 闵行 --query 校医院
  --json  输出结构化数据`
	case "sports":
		return `sjtu-mcp sports  体育场馆（无需登录）
  sports types [--campus 校区]
    查平台项目名，如羽毛球
  sports list [--campus 校区] [--sport 项目全名] [--query 场馆关键词] [--mode individual|event]
    查个人预约目录（默认）或专场活动目录。项目名会发给场馆平台，馆名在本机筛选
    显示常规时段，余场和临时闭馆需在平台核对。只读目录，不预约
  --json  输出结构化数据`
	case "dining":
		return `sjtu-mcp dining  校园餐饮（无需登录）
  dining list [--campus 校区] [--query 餐厅名]
    交大生活就餐指数覆盖的餐厅，如 --campus 闵行 --query 二餐
  dining index --id 餐厅编号
    查看分区、供餐餐次和校方指数。非供餐时段、缺失或过期时不推算
  dining compare --ids 200,700
    比较 2 至 4 家餐厅的分区指数和统计时间。编号用英文逗号分隔
  dining guide [--campus 闵行|徐汇] [--query 关键词]
    读后勤就餐指南。按餐厅查档口与常规时段，楼层词用空格隔开，如 --query "二餐 二楼 陈香贵"
  --json  输出结构化数据`
	case "bus":
		return `sjtu-mcp bus  校园交通（无需登录）
  bus stops [--direction 顺时针|逆时针] [--query 站名]
    查闵行校园巴士沿线站点和对应编号，起点与终点可能同名
  bus route --from 上车站 --to 下车站
    按校内站序查方向和途经站，可用包图、四餐等简称。不跨菁菁堂终点，不含地铁站短驳
  bus timetable --direction 顺时针|逆时针 --id 编号
    查指定方向和站点的计划时刻。请核对执行日期，非实时到站
  bus commute --from 徐汇|闵行
    查校区间通勤计划，核对交大生活当天参考表和后勤特殊安排
  bus guide
    阅读后勤班车指南，查看校区间乘车要求和时刻表原图链接
  --json  输出结构化数据`
	case "study":
		return `sjtu-mcp study  自习教室（无需登录）
  study rooms [--building 教学楼全名] [--query 教室名或编号] [--page 页码]
    例如 --building 上院 只查上院，不含东上院。每页 20 间
    数据源未注明统计时间，上报人数不能用来推算空座或开门状态
  --json  输出结构化数据`
	case "library":
		return `sjtu-mcp library  图书馆（无需登录）
  library hours
    各分馆常规开放时段。考试季、节假日或指定日期以最新通告为准
  library notices [--query 关键词] [--page 页码]
    在图书馆新闻通告栏搜索，每篇最多返回前 1000 字
  library counts
    在馆人数和馆方统计时间，过期数据只供历史参考
  library databases [--query 关键词] [--page 页码]
    在本机按名称、学科、文献类型和语种筛选。示例 --query "工学 会议文献"
  --json  输出结构化数据`
	case "map":
		return `sjtu-mcp map  交大电子地图（无需登录）
  map search --query 地点 [--campus 校区] [--category 类别] [--page 页码]
    校区可选闵行（默认）、徐汇、黄浦、长宁或张江。地点关键词会发给学校，请勿包含个人信息。
  map place --id 地点编号
    按编号查地址、常规时段或简介。字段因地点而异，临时调整请核对官方通知。
  --json  输出结构化数据`
	case "career":
		return `sjtu-mcp career  就业网（无需登录）
  career jobs [--kind jobs|internship] [--query 单位或主题] [--role 岗位名] [--major 专业名] [--page 页码]
    搜索条件会发往就业网，默认查招聘信息，实习信息用 internship。结果含往期公告。
  career job --id 公告编号 [--page 页码]
    每页最多 10 个岗位，工作地点、学历和专业要求以原文为准。
  career events [--kind talk|online|fair] [--when upcoming|all|today|tomorrow|YYYY-MM-DD] [--query 关键词] [--page 页码]
    默认查即将举办的专场宣讲会。关键词会发往就业网。空中宣讲会用 online，双选会用 fair。
    双选会只支持 upcoming 或 all。按日期查询宣讲会时包含当天已结束和已取消的场次。
  --json  输出结构化数据`
	case "lectures":
		return `sjtu-mcp lectures  学术讲座（无需登录）
  lectures list [--query 关键词] [--since today|YYYY-MM-DD] [--before YYYY-MM-DD] [--page 页码]
    筛选当前页的标题、系列、主讲人、地点和开讲日期（含起日，不含止日）。省略日期包括往期讲座。
  lectures read --id <列表中的完整编号>
    查看讲座介绍、主办单位和原文链接
  --json  输出结构化数据`
	case "graduate":
		return `sjtu-mcp graduate  研究生院（无需登录）
  graduate list [--category all|training|degree|exchange|career|work] [--query 关键词] [--page 页码]
    通知公告、培养信息、学位学科、国际交流、学术就业、工作信息。只在当前页筛选站内文章标题
  graduate read --id <列表中的完整编号>
    读取公告正文及附件链接。复杂表格和图片需核对原文，个人考试另查
  graduate forms [--category all|training|degree|exchange|other] [--query 关键词] [--page 页码]
    搜索研究生院下载中心的培养管理、学位学科、国际交流和其他表格。只返回链接
  --json  输出结构化数据`
	case "curriculum":
		return `sjtu-mcp curriculum  公开培养计划（无需登录）
  curriculum list [--cohort 2026|all] [--query 专业名、学院或专业代码] [--page 页码]
    默认查目录中的所有年级和专业。筛选条件会发往校方公开目录，每页最多 24 项。
    这里显示专业要求。个人修读进度用已登录的 study_progress 工具核对。
  curriculum detail --id 主修计划编号
    查课程模块、最低学分、修读要求和可选课程组。上下级学分有包含关系。
  curriculum courses --id 主修计划编号 [--scope plan|group|all] [--query 关键词] [--page 页码]
    默认查计划直接列出的课程，可用 group 只看课程组候选。按课号、课名、学期或模块检索。
  curriculum minors [--cohort 2025] [--query 辅修专业名或代码]
    默认查学校已公布的最新辅修年级，同时列出可查年级。关键词留在本机。
  curriculum minor --cohort 2025 --code FX073
    用同一年级的辅修代码查课程、学分、课程性质与各组要求。报名条件请核对教务处通知。
  --json  输出结构化数据`
	case "jwc":
		return `sjtu-mcp jwc  教务处公开信息（无需登录）
  jwc week [--date today|tomorrow|YYYY-MM-DD]
    离线查看周次、考试期、寒暑假和调课。默认上海今天，覆盖 2025-09-15 至 2027-09-05
  jwc calendar [--year 2025-2026|2026-2027]
    按日期列出整学年的学期、考试期、假期和调课。默认上海当前学年
  jwc list [--category 栏目] [--query 关键词] [--page 页码]
    通知：notices 通知通告（默认）、teaching 教学运行、registration 注册学务、general 通识教育
    指南：records 学籍学业、courses 专业、通识、课程、exams 选课考试论文、practice 实验实践
    校历：calendar 历年校历。关键词只筛选当页站内文章标题。
  jwc read --id <列表中的完整编号>
    读取教务处正文及相关附件链接
  --json  输出结构化数据`
	case "news":
		return `sjtu-mcp news  校园资讯（无需登录）
  news info --section overview|contacts
    查看学校简介或信息公开网列出的校区联系方式
  news recent [--days 天数] [--query 关键词]
    汇总学校、教务处、研究生院和后勤中心通知首页，默认近 7 天，在本机筛选标题。
  news list [--category general|headlines|research|notices] [--query 关键词] [--page 页码]
    综合新闻（默认）、交大要闻、探索发现或学校通告。关键词仅筛选当前页标题。
  news read --id <列表中的完整编号>
    读取一篇新闻或通告的正文与原文链接
  news logistics [--query 标题关键词] [--since today|YYYY-MM-DD] [--before YYYY-MM-DD] [--page 页码]
    标题关键词发送至后勤中心。日期只筛当前页的发布日期，含起始日，不含结束日。
    本栏目只返回标题、日期和原文入口，执行时间请看原文。news read 仅适用于 news list。
  --json  输出结构化数据`
	case "canvas":
		return `sjtu-mcp login canvas  连接服务
  canvas courses [--query <值>] [--page <值>] [--limit <值>]
    列出本人可见的 Canvas 课程
  canvas syllabus --course 编号
    查看大纲文字，图片和附件请看原页
  canvas groups --course 编号
    查看作业分组与舍弃规则，仅当课程明确启用加权时列出权重
  canvas summary [--course 编号]
    按状态统计作业总数和从上海今天起 7 天到期数，包含未设截止的作业，不列名称和分数
  canvas deadlines [--start YYYY-MM-DD] [--days 天数] [--course 编号] [--query 关键词] [--page 页码] [--limit 条数]
    逐课查作业截止时间，默认从上海今天起 7 天，可选 1 至 90 天。留意跳过的课程编号
    用 --export-ics 明文保存匹配的全部截止时间，含已提交作业。导出时不支持 --page 或 --limit
  canvas missing [--submittable] [--course 编号] [--query 关键词] [--page 页码] [--limit 条数]
    查 Canvas 标记的缺交作业，加 --submittable 只查仍允许提交的项目
  canvas assignments --course <值> [--query <值>] [--page <值>] [--limit <值>]
    查询课程作业与提交状态
  canvas assignment --course 编号 --assignment 作业编号
    查看可读作业的提交方式、日期、要求、评分标准和说明中的文件编号，不读提交内容
  canvas grades --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    查看指定课程已公布给本人的作业得分或等级，课程总评请查教务网
  canvas quizzes --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    查看经典测验安排和尝试次数设置，不进入答题，不查询试题
  canvas announcements --course <值> [--query <值>] [--page <值>] [--limit <值>]
    查询课程公告
  canvas recent [--days 天数] [--query 课程名或标题] [--page 页码] [--limit 条数]
    查当前学生身份有效的课程最近发布的公告标题。默认含今天的 7 个上海自然日，可选 1 至 30 天
  canvas discussions --course 编号 [--unread] [--query 标题关键词] [--page 页码] [--limit 条数]
    查看讨论列表，加 --unread 只列未读主题或有未读回复的讨论。不打开单个主题
  canvas folders --course 编号 [--folder 父目录编号] [--query 路径关键词] [--page 页码] [--limit 条数]
    浏览指定课程的文件夹，指定父目录时只列直接子目录
  canvas files --course 编号 [--folder 目录编号] [--query 文件名] [--page 页码] [--limit 条数]
    查课程文件链接，指定目录时只列直接包含的文件
  canvas download --course 编号 --file 文件编号 [--assignment 作业编号] --confirm-save
    课件编号来自 files。下载作业说明中的附件时，使用 assignment 返回的文件编号并加 --assignment 复核链接。
    文件将明文保存到本机。即使保存失败，Canvas 也可能记录查看进度。
    支持 PDF、PPTX、DOCX、XLSX，单文件最大 100 MiB。请确认有权保存再执行。
  canvas modules --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    查看教师编排的章节。没有章节的课可以单独查 files 和 pages
  canvas items --course 编号 --module 章节编号 [--query 关键词] [--page 页码] [--limit 条数]
    查章节内的文件、作业、讨论、页面和已知的完成状态
  canvas events --course 编号 [--start 日期] [--days 天数] [--query 关键词] [--page 页码] [--limit 条数]
    按上海日期查课程日历事件，默认从今天起 7 天，不含作业
  canvas pages --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    按标题查课程页面及其短名 slug
  canvas page --course 编号 --slug 页面短名 --confirm-view
    确认后阅读正文（最多 12000 字），Canvas 可能记为已查看并更新章节进度
  canvas videos --course 编号 [--date YYYY-MM-DD] [--page 页码] [--limit 条数]
    通过课堂视频新版入口列出云录播场次和录播编号
  canvas subtitles --course 编号 --recording 录播编号 [--query 关键词] [--start-sec 秒] [--end-sec 秒] [--page 页码] [--limit 条数]
    分页读取课堂视频机器转写字幕
  canvas video-summary --course 编号 --recording 录播编号
    读取课堂视频平台生成的分段总结和知识点大纲
  --json  输出结构化数据`
	case "jcourse":
		return `sjtu-mcp login jcourse  连接服务
  jcourse mine --kind enrolled|followed|ignored [--semester 学期] [--page 页码] [--limit 条数]
    查本人的社区选课记录、关注或忽略清单。仅 enrolled 支持指定学期
  jcourse filters [--scope courses|teachers|reviews] [--course 课程编号] [--query 关键词]
    列出社区当前维护的筛选项和数量
    查询 reviews 时需提供课程编号，查看点评学期与各星级的条数
  jcourse courses [--query 关键词] [--department 院系] [--teacher 主讲教师编号] [--page 页码] [--limit 条数]
    支持 --credit 学分、--language 授课语言、--categories 类别列表、--years 年级列表
    列表用英文逗号分隔。可加 --has-review true|false 筛选是否有点评
    用 --order-by rating_score|rating_count 选综合分或点评条数排序，默认降序，可加 --ascend
  jcourse course --course <值>
    查看课程详情与评分分布
  jcourse hot [--period week|month] [--limit 条数]
    查看本周或本月的社区活跃榜，默认周榜前 5 名
  jcourse trend --course 课程编号
    查各学期平均星级和点评条数，仅统计标明学期的点评
  jcourse reviews --course 课程编号
    查看单门课的点评
  jcourse feed [--followed]
    搜全站可见点评，加 --followed 只查本人关注课程。全站结果排除本人已忽略课程
    reviews 和 feed 都支持 --query 关键词、--semester 学期、--rating 星级、--page 页码、--limit 条数
    可用 --order-by created_at|updated_at|like_count|rating 排序，加 --ascend 改为升序
  jcourse review --id 点评编号
    按列表中的点评编号阅读单条长评，最多 12000 字
  jcourse teachers [--query <值>] [--department <值>] [--title 职称] [--page <值>] [--limit <值>]
    搜索教师
  --json  输出结构化数据`
	case "shuiyuan":
		return `sjtu-mcp login shuiyuan  连接服务
  shuiyuan categories
    列出水源社区分类
  shuiyuan topics [--category <值>] [--page <值>]
    查看最新主题
  shuiyuan search --query <值> [--page <值>]
    搜索水源社区主题
  shuiyuan topic --topic <值> [--page <值>] [--limit <值>]
    分页读取主题楼层
  --json  输出结构化数据`
	case "mail":
		return `sjtu-mcp login mail  连接服务
  mail folders
    列出邮箱文件夹
  mail count [--folder <值>] [--query <值>] [--subject <值>] [--from <值>] [--unread] [--flagged] [--since <值>] [--before <值>]
    只返回符合所有条件的邮件数量。收件日期包含 since 当天，不含 before 当天。
  mail search [--folder <值>] [--query <值>] [--subject <值>] [--from <值>] [--unread] [--flagged] [--since <值>] [--before <值>] [--page <值>] [--limit <值>]
    在线搜索邮件摘要与附件清单
  mail read --id <值> [--folder <值>]
    阅读纯文本正文（不改变已读状态）
  mail download --id <值> --part <值> [--folder <值>]
    下载指定附件到 ~/.sjtu-mcp/downloads/
  --json  输出结构化数据`
	default:
		return HelpText()
	}
}

func runServiceSubcommand(ctx context.Context, svc *services.Client, args []string, streams IO) error {
	svcName := args[0]
	wantsHelp := len(args) < 2
	wantsJSON := false
	for _, a := range args[1:] {
		if a == "--help" || a == "-h" {
			wantsHelp = true
		}
		if a == "--json" {
			wantsJSON = true
		}
	}
	if wantsHelp {
		h := serviceHelpText(svcName)
		return writeOut(streams.Stdout, wantsJSON, map[string]string{"help": h}, h)
	}
	action := args[1]
	rest := args[2:]

	intFlag := func(m map[string]string, k string) (int, error) {
		v, ok := m[k]
		if !ok {
			return 0, nil
		}
		return parsePosInt(v)
	}

	switch svcName + " " + action {
	case "share feedback", "share purchase", "share download":
		pf, err := parseStrictFlags(rest, map[string]bool{
			"id": true, "comment-id": action == "feedback", "page": action == "feedback",
			"points": action == "purchase", "output": action == "download",
		}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) != 0 {
			return core.NewFailure(core.ErrUsage)
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		var data any
		var text string
		switch action {
		case "feedback":
			q := services.ShareFeedbackQuery{ID: id}
			for key, dest := range map[string]**int{"comment-id": &q.CommentID, "page": &q.Page} {
				if v, ok := pf.values[key]; ok {
					value, err := parsePosInt(v)
					if err != nil {
						return err
					}
					*dest = &value
				}
			}
			data, text, err = svc.GetShareMaterialFeedback(ctx, q)
		case "purchase":
			q := services.SharePurchaseQuery{ID: id}
			if v, ok := pf.values["points"]; ok {
				points, parseErr := strconv.Atoi(v)
				if parseErr != nil || !digitsOnly.MatchString(v) {
					return core.NewFailure(core.ErrUsage)
				}
				q.ExpectedPoints = &points
			}
			data, text, err = svc.PurchaseShareMaterial(ctx, q)
		case "download":
			data, text, err = svc.DownloadShareMaterial(ctx, services.ShareDownloadQuery{ID: id, Output: pf.values["output"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "share courses", "share materials":
		materials := action == "materials"
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "course": materials, "page": materials, "class": materials}, map[string]bool{"json": true, "unarchived": materials})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if !materials {
			data, text, err = svc.SearchShareCourses(ctx, services.ShareCourseQuery{Query: pf.values["query"]})
		} else {
			course, e := parsePosInt(pf.values["course"])
			if e != nil {
				return e
			}
			q := services.ShareMaterialsQuery{Course: course, Query: pf.values["query"], Unarchived: pf.bools["unarchived"]}
			if v, ok := pf.values["class"]; ok {
				id, e := parsePosInt(v)
				if e != nil {
					return e
				}
				q.Class = &id
			}
			if v, ok := pf.values["page"]; ok {
				page, e := parsePosInt(v)
				if e != nil {
					return e
				}
				q.Page = &page
			}
			data, text, err = svc.ListShareMaterials(ctx, q)
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "activity types", "activity list", "activity detail":
		list := action == "list"
		pf, err := parseStrictFlags(rest, map[string]bool{"type": list, "page": list, "query": list, "id": action == "detail"}, map[string]bool{"json": true, "available": list, "hot": list})
		if err != nil || len(pf.positionals) != 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		switch action {
		case "types":
			data, text, err = svc.ListActivityTypes(ctx, struct{}{})
		case "list":
			q := services.ActivityListQuery{Query: pf.values["query"], Available: pf.bools["available"], Hot: pf.bools["hot"]}
			for k, p := range map[string]**int{"page": &q.Page, "type": &q.Type} {
				if v, ok := pf.values[k]; ok {
					id, e := parsePosInt(v)
					if e != nil {
						return e
					}
					*p = &id
				}
			}
			data, text, err = svc.ListActivities(ctx, q)
		case "detail":
			id, e := parsePosInt(pf.values["id"])
			if e != nil {
				return e
			}
			data, text, err = svc.GetActivity(ctx, services.ActivityQuery{ID: id})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "guides notes", "guides search", "hpc search", "graduate forms", "templates search":
		pf, err := parseStrictFlags(rest, map[string]bool{"source": svcName == "guides" && action == "search", "topic": svcName == "hpc", "category": svcName == "graduate" || svcName == "templates" || action == "notes", "query": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		var pageNum *int
		if page > 0 {
			pageNum = &page
		}
		var data *services.StudentGuidesPage
		var text string
		switch svcName {
		case "templates":
			data, text, err = svc.SearchTemplates(ctx, services.TemplatesQuery{Category: pf.values["category"], Query: pf.values["query"], Page: pageNum})
		case "graduate":
			data, text, err = svc.SearchGraduateForms(ctx, services.GraduateFormsQuery{Category: pf.values["category"], Query: pf.values["query"], Page: pageNum})
		case "hpc":
			data, text, err = svc.SearchHPCDocs(ctx, services.HPCQuery{Topic: pf.values["topic"], Query: pf.values["query"], Page: pageNum})
		case "guides":
			if action == "notes" {
				data, text, err = services.SearchCourseNotes(services.CourseNotesQuery{Category: pf.values["category"], Query: pf.values["query"], Page: pageNum})
			} else {
				data, text, err = svc.SearchStudentGuides(ctx, services.StudentGuidesQuery{Source: pf.values["source"], Query: pf.values["query"], Page: pageNum})
			}
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "it list", "it read":
		pf, err := parseStrictFlags(rest, map[string]bool{"service": action == "list", "query": action == "list", "id": action == "read"}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if action == "list" {
			data, text, err = svc.ListITGuides(ctx, services.ITGuidesQuery{Service: pf.values["service"], Query: pf.values["query"]})
		} else {
			data, text, err = svc.ReadITGuide(ctx, services.ITGuideReadQuery{ID: pf.values["id"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "software list", "software detail":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": action == "list", "id": action == "detail"}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if action == "list" {
			data, text, err = svc.ListSoftware(ctx, services.SoftwareQuery{Query: pf.values["query"]})
		} else {
			data, text, err = svc.SoftwareDetail(ctx, services.SoftwareDetailQuery{ID: pf.values["id"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "sports types", "sports list":
		list := action == "list"
		pf, err := parseStrictFlags(rest, map[string]bool{"campus": true, "sport": list, "mode": list, "query": list}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		for _, value := range pf.values {
			if strings.TrimSpace(value) == "" {
				return core.NewFailure(core.ErrUsage)
			}
		}
		var data any
		var text string
		if list {
			data, text, err = svc.SportsVenues(ctx, services.SportsVenuesQuery{Campus: pf.values["campus"], Sport: pf.values["sport"], Query: pf.values["query"], Mode: pf.values["mode"]})
		} else {
			data, text, err = svc.SportsTypes(ctx, services.SportsTypesQuery{Campus: pf.values["campus"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "dining list", "dining guide", "gates list":
		pf, err := parseStrictFlags(rest, map[string]bool{"campus": true, "query": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if svcName == "gates" {
			data, text, err = svc.ListGates(ctx, services.GatesQuery{Campus: pf.values["campus"], Query: pf.values["query"]})
		} else if action == "guide" {
			data, text, err = svc.SearchDiningGuide(ctx, services.DiningGuideQuery{Campus: pf.values["campus"], Query: pf.values["query"]})
		} else {
			data, text, err = svc.ListCanteens(ctx, services.CanteensQuery{Campus: pf.values["campus"], Query: pf.values["query"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "dining compare":
		pf, err := parseStrictFlags(rest, map[string]bool{"ids": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var ids []int
		for part := range strings.SplitSeq(pf.values["ids"], ",") {
			id, err := parsePosInt(strings.TrimSpace(part))
			if err != nil || len(ids) >= 4 {
				return core.NewFailure(core.ErrUsage)
			}
			ids = append(ids, id)
		}
		data, text, err := svc.CompareDiningIndices(ctx, services.DiningCompareQuery{IDs: ids})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "dining index":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := svc.DiningIndex(ctx, services.CanteenQuery{ID: id})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "bus stops":
		pf, err := parseStrictFlags(rest, map[string]bool{"direction": true, "query": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.BusStops(ctx, services.BusStopsQuery{Direction: pf.values["direction"], Query: pf.values["query"]})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "bus route":
		pf, err := parseStrictFlags(rest, map[string]bool{"from": true, "to": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.BusRoutes(ctx, services.BusRouteQuery{From: pf.values["from"], To: pf.values["to"]})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "bus timetable":
		pf, err := parseStrictFlags(rest, map[string]bool{"direction": true, "id": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := svc.BusTimetable(ctx, services.BusTimetableQuery{Direction: pf.values["direction"], ID: id})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "bus commute":
		pf, err := parseStrictFlags(rest, map[string]bool{"from": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.CommuteTimetable(ctx, services.CommuteQuery{From: pf.values["from"]})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "bus guide":
		pf, err := parseStrictFlags(rest, nil, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.ShuttleGuide(ctx, struct{}{})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "study rooms":
		pf, err := parseStrictFlags(rest, map[string]bool{"building": true, "query": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := svc.StudyRooms(ctx, services.StudyRoomsQuery{Building: pf.values["building"], Query: pf.values["query"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "library hours", "library counts":
		pf, err := parseStrictFlags(rest, nil, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if action == "hours" {
			data, text, err = svc.LibraryHours(ctx, struct{}{})
		} else {
			data, text, err = svc.LibraryCounts(ctx, struct{}{})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "library notices", "library databases", "mirrors list":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		var data any
		var text string
		if svcName == "mirrors" {
			data, text, err = svc.SearchMirrors(ctx, services.MirrorsQuery{Query: pf.values["query"], Page: page})
		} else if action == "databases" {
			data, text, err = svc.LibraryDatabases(ctx, services.LibraryDatabasesQuery{Query: pf.values["query"], Page: page})
		} else {
			data, text, err = svc.LibraryNotices(ctx, services.LibraryNoticesQuery{Query: pf.values["query"], Page: page})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "map search":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "campus": true, "category": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := svc.SearchPlaces(ctx, services.PlacesQuery{Query: pf.values["query"], Campus: pf.values["campus"], Category: pf.values["category"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "map place":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := svc.GetPlace(ctx, services.PlaceQuery{ID: id})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "career jobs", "career job", "career events":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": action == "job", "role": action == "jobs", "major": action == "jobs", "kind": action != "job", "when": action == "events", "query": action != "job", "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		var pageNum *int
		if page > 0 {
			pageNum = &page
		}
		var data any
		var text string
		switch action {
		case "jobs":
			data, text, err = svc.SearchJobPostings(ctx, services.JobPostingsQuery{Kind: pf.values["kind"], Query: pf.values["query"], Role: pf.values["role"], Major: pf.values["major"], Page: pageNum})
		case "job":
			data, text, err = svc.GetJobPosting(ctx, services.JobPostingQuery{ID: pf.values["id"], Page: pageNum})
		case "events":
			data, text, err = svc.ListCareerEvents(ctx, services.CareerEventsQuery{Kind: pf.values["kind"], When: pf.values["when"], Query: pf.values["query"], Page: pageNum})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "news info":
		pf, err := parseStrictFlags(rest, map[string]bool{"section": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.UniversityInfo(ctx, services.UniversityQuery{Section: pf.values["section"]})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "news recent":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "days": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		days, err := intFlag(pf.values, "days")
		if err != nil {
			return err
		}
		q := services.RecentNoticesQuery{Query: pf.values["query"]}
		if days > 0 {
			q.Days = &days
		}
		data, text, err := svc.ListRecentNotices(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "lectures list", "news logistics":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "since": true, "before": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		var data any
		var text string
		if action == "logistics" {
			var pageNum *int
			if page > 0 {
				pageNum = &page
			}
			data, text, err = svc.SearchLogisticsNotices(ctx, services.LogisticsQuery{Query: pf.values["query"], Since: pf.values["since"], Before: pf.values["before"], Page: pageNum})
		} else {
			data, text, err = svc.ListLectures(ctx, services.LecturesQuery{Query: pf.values["query"], Since: pf.values["since"], Before: pf.values["before"], Page: page})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "curriculum minors", "curriculum minor":
		pf, err := parseStrictFlags(rest, map[string]bool{"cohort": true, "query": action == "minors", "code": action == "minor"}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if action == "minors" {
			data, text, err = svc.ListMinors(ctx, services.MinorsQuery{Cohort: pf.values["cohort"], Query: pf.values["query"]})
		} else {
			data, text, err = svc.GetMinorCurriculum(ctx, services.MinorQuery{Cohort: pf.values["cohort"], Code: pf.values["code"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "curriculum list", "curriculum detail", "curriculum courses":
		pf, err := parseStrictFlags(rest, map[string]bool{"cohort": action == "list", "id": action != "list", "scope": action == "courses", "query": action != "detail", "page": action != "detail"}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		var pageNum *int
		if page > 0 {
			pageNum = &page
		}
		var data any
		var text string
		plan := services.CurriculumQuery{ID: pf.values["id"]}
		switch action {
		case "list":
			data, text, err = svc.ListCurricula(ctx, services.CurriculaQuery{Cohort: pf.values["cohort"], Query: pf.values["query"], Page: pageNum})
		case "detail":
			data, text, err = svc.GetCurriculum(ctx, plan)
		case "courses":
			data, text, err = svc.ListCurriculumCourses(ctx, services.CurriculumCoursesQuery{CurriculumQuery: plan, Scope: pf.values["scope"], Query: pf.values["query"], Page: pageNum})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "jwc calendar":
		pf, err := parseStrictFlags(rest, map[string]bool{"year": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		q := services.AcademicCalendarQuery{}
		if year, ok := pf.values["year"]; ok {
			q.Year = &year
		}
		data, text, err := svc.AcademicCalendar(q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "jwc week":
		pf, err := parseStrictFlags(rest, map[string]bool{"date": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		q := services.TeachingWeekQuery{}
		if date, ok := pf.values["date"]; ok {
			q.Date = &date
		}
		data, text, err := svc.TeachingWeek(q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "news list", "jwc list", "graduate list":
		pf, err := parseStrictFlags(rest, map[string]bool{"category": true, "query": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		var data *services.NewsPage
		var text string
		switch svcName {
		case "graduate":
			data, text, err = svc.GraduateNotices(ctx, services.GraduateQuery{Category: pf.values["category"], Query: pf.values["query"], Page: page})
		case "jwc":
			data, text, err = svc.ListJWCNotices(ctx, services.JWCQuery{Category: pf.values["category"], Query: pf.values["query"], Page: page})
		case "news":
			data, text, err = svc.ListNews(ctx, services.NewsQuery{Category: pf.values["category"], Query: pf.values["query"], Page: page})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "news read", "jwc read", "graduate read", "lectures read":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		switch svcName {
		case "graduate":
			data, text, err = svc.ReadGraduateNotice(ctx, services.GraduateReadQuery{ID: pf.values["id"]})
		case "lectures":
			data, text, err = svc.ReadLecture(ctx, services.LectureReadQuery{ID: pf.values["id"]})
		case "jwc":
			data, text, err = svc.ReadJWCNotice(ctx, services.JWCReadQuery{ID: pf.values["id"]})
		case "news":
			data, text, err = svc.ReadNews(ctx, services.NewsReadQuery{ID: pf.values["id"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas courses":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "page": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := svc.ListCanvasCourses(ctx, services.CanvasListQuery{Query: pf.values["query"], Page: page, Limit: limit})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "canvas assignment":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "assignment": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		id, err := parsePosInt(pf.values["assignment"])
		if err != nil {
			return err
		}
		data, text, err := svc.GetCanvasAssignmentRequirements(ctx, services.CanvasRequirementsQuery{Course: course, Assignment: id})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas summary":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var q services.CanvasSummaryQuery
		if value, ok := pf.values["course"]; ok {
			course, err := parsePosInt(value)
			if err != nil {
				return err
			}
			q.Course = &course
		}
		data, text, err := svc.GetCanvasAssignmentSummary(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas syllabus", "canvas groups":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		q := services.CanvasOutlineQuery{Course: course}
		var data any
		var text string
		if action == "syllabus" {
			data, text, err = svc.CanvasSyllabus(ctx, q)
		} else {
			data, text, err = svc.CanvasAssignmentGroups(ctx, q)
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas download":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "file": true, "assignment": true}, map[string]bool{"json": true, "confirm-save": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		file, err := parsePosInt(pf.values["file"])
		if err != nil {
			return err
		}
		q := services.CanvasDownloadQuery{Course: course, File: file, ConfirmSave: pf.bools["confirm-save"]}
		if value, ok := pf.values["assignment"]; ok {
			id, err := parsePosInt(value)
			if err != nil {
				return err
			}
			q.Assignment = &id
		}
		data, text, err := svc.DownloadCanvasFile(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas page":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "slug": true}, map[string]bool{"json": true, "confirm-view": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		data, text, err := svc.ReadCanvasPage(ctx, services.CanvasReadPageQuery{Course: course, Slug: pf.values["slug"], ConfirmView: pf.bools["confirm-view"]})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas videos":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "date": true, "page": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := svc.ListCanvasVideos(ctx, services.CanvasVideosQuery{Course: course, Date: pf.values["date"], Page: page, Limit: limit})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas subtitles":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "recording": true, "query": true, "start-sec": true, "end-sec": true, "page": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		recording, err := parsePosInt(pf.values["recording"])
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := services.CanvasVideoSubtitlesQuery{Course: course, Recording: recording, Query: pf.values["query"], Page: page, Limit: limit}
		if raw, ok := pf.values["start-sec"]; ok {
			if !digitsOnly.MatchString(raw) {
				return core.NewFailure(core.ErrUsage)
			}
			n, convErr := strconv.Atoi(raw)
			if convErr != nil {
				return core.NewFailure(core.ErrUsage)
			}
			q.StartSec = &n
		}
		if raw, ok := pf.values["end-sec"]; ok {
			if !digitsOnly.MatchString(raw) {
				return core.NewFailure(core.ErrUsage)
			}
			n, convErr := strconv.Atoi(raw)
			if convErr != nil {
				return core.NewFailure(core.ErrUsage)
			}
			q.EndSec = &n
		}
		data, text, err := svc.GetCanvasVideoSubtitles(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "canvas video-summary":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "recording": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		recording, err := parsePosInt(pf.values["recording"])
		if err != nil {
			return err
		}
		data, text, err := svc.GetCanvasVideoSummary(ctx, services.CanvasVideoSummaryQuery{Course: course, Recording: recording})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "canvas assignments", "canvas grades", "canvas announcements", "canvas recent", "canvas discussions", "canvas folders", "canvas files", "canvas deadlines", "canvas missing", "canvas modules", "canvas items", "canvas pages", "canvas quizzes", "canvas events":
		values := map[string]bool{"course": action != "recent", "query": true, "page": true, "limit": true, "days": action == "recent" || action == "deadlines" || action == "events"}
		if action == "files" || action == "folders" {
			values["folder"] = true
		}
		if action == "items" {
			values["module"] = true
		}
		if action == "deadlines" || action == "events" {
			values["start"] = true
		}
		pf, err := parseStrictFlags(rest, values, map[string]bool{"json": true, "unread": action == "discussions", "submittable": action == "missing", "export-ics": action == "deadlines"})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := intFlag(pf.values, "course")
		if err != nil || course == 0 && action != "deadlines" && action != "missing" && action != "recent" {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := services.CanvasListQuery{Course: course, Query: pf.values["query"], Page: page, Limit: limit}
		var data any
		var text string
		switch action {
		case "assignments":
			data, text, err = svc.ListCanvasAssignments(ctx, q)
		case "grades":
			data, text, err = svc.ListCanvasAssignmentGrades(ctx, services.CanvasCourseQuery(q))
		case "announcements":
			data, text, err = svc.ListCanvasAnnouncements(ctx, q)
		case "recent":
			recent := services.CanvasRecentQuery{Query: q.Query, Page: page, Limit: limit}
			if raw, ok := pf.values["days"]; ok {
				days, err := parsePosInt(raw)
				if err != nil {
					return err
				}
				recent.Days = &days
			}
			data, text, err = svc.ListCanvasRecentAnnouncements(ctx, recent)
		case "discussions":
			data, text, err = svc.ListCanvasDiscussions(ctx, services.CanvasDiscussionsQuery{CanvasCourseQuery: services.CanvasCourseQuery(q), UnreadOnly: pf.bools["unread"]})
		case "files", "folders":
			folder, parseErr := intFlag(pf.values, "folder")
			if parseErr != nil {
				return parseErr
			}
			filter := services.CanvasFolderQuery{CanvasCourseQuery: services.CanvasCourseQuery(q)}
			if folder > 0 {
				filter.Folder = &folder
			}
			if action == "files" {
				data, text, err = svc.ListCanvasFiles(ctx, filter)
			} else {
				data, text, err = svc.ListCanvasFolders(ctx, filter)
			}
		case "events":
			days, e := intFlag(pf.values, "days")
			if e != nil {
				return e
			}
			data, text, err = svc.ListCanvasEvents(ctx, services.CanvasEventsQuery{CanvasCourseQuery: services.CanvasCourseQuery(q), Start: pf.values["start"], Days: days})
		case "quizzes":
			data, text, err = svc.ListCanvasQuizzes(ctx, services.CanvasCourseQuery(q))
		case "modules":
			data, text, err = svc.ListCanvasModules(ctx, services.CanvasCourseQuery(q))
		case "items":
			module, parseErr := parsePosInt(pf.values["module"])
			if parseErr != nil {
				return parseErr
			}
			data, text, err = svc.ListCanvasModuleItems(ctx, services.CanvasModuleItemsQuery{CanvasCourseQuery: services.CanvasCourseQuery(q), Module: module})
		case "pages":
			data, text, err = svc.ListCanvasPages(ctx, services.CanvasCourseQuery(q))
		case "deadlines":
			days, errDays := intFlag(pf.values, "days")
			if errDays != nil {
				return errDays
			}
			if pf.bools["export-ics"] {
				if page != 0 || limit != 0 {
					return core.NewFailure(core.ErrUsage)
				}
				for _, value := range pf.values {
					if value == "" {
						return core.NewFailure(core.ErrUsage)
					}
				}
				data, text, err = svc.ExportCanvasCalendar(ctx, services.CanvasCalendarQuery{Course: course, Query: q.Query, Start: pf.values["start"], Days: days, ConfirmSave: true})
			} else {
				data, text, err = svc.ListCanvasDeadlines(ctx, services.CanvasDeadlinesQuery{CanvasListQuery: q, Start: pf.values["start"], Days: days})
			}
		case "missing":
			data, text, err = svc.ListCanvasMissing(ctx, services.CanvasMissingQuery{CanvasListQuery: q, Submittable: pf.bools["submittable"]})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "jcourse mine":
		pf, err := parseStrictFlags(rest, map[string]bool{"kind": true, "semester": true, "page": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := services.JCoursePersonalQuery{Kind: pf.values["kind"]}
		if page > 0 {
			q.Page = &page
		}
		if limit > 0 {
			q.Limit = &limit
		}
		if semester, ok := pf.values["semester"]; ok {
			q.Semester = &semester
		}
		data, text, err := svc.MyJCourseCourses(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "jcourse filters":
		pf, err := parseStrictFlags(rest, map[string]bool{"scope": true, "query": true, "course": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := intFlag(pf.values, "course")
		if err != nil {
			return err
		}
		q := services.JCourseFiltersQuery{Scope: pf.values["scope"], Query: pf.values["query"]}
		if course > 0 {
			q.Course = &course
		}
		data, text, err := svc.JCourseFilters(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "jcourse courses":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "department": true, "teacher": true, "page": true, "limit": true,
			"credit": true, "language": true, "categories": true, "years": true, "has-review": true, "order-by": true}, map[string]bool{"json": true, "ascend": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		teacher, err := intFlag(pf.values, "teacher")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := services.JCourseCoursesQuery{
			Query: pf.values["query"], Department: pf.values["department"], Teacher: teacher, Page: page, Limit: limit,
			Language: pf.values["language"], OrderBy: pf.values["order-by"], Ascend: pf.bools["ascend"],
		}
		if v, ok := pf.values["credit"]; ok {
			n, err := strconv.ParseFloat(v, 32)
			if err != nil || !creditNumber.MatchString(v) {
				return core.NewFailure(core.ErrUsage)
			}
			q.Credit = &n
		}
		if v, ok := pf.values["has-review"]; ok {
			if v != "true" && v != "false" {
				return core.NewFailure(core.ErrUsage)
			}
			q.HasReview = new(v == "true")
		}
		if v, ok := pf.values["categories"]; ok {
			q.Categories = strings.Split(v, ",")
		}
		if v, ok := pf.values["years"]; ok {
			q.TargetYears = strings.Split(v, ",")
		}
		data, text, err := svc.SearchJCourseCourses(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "jcourse hot":
		pf, err := parseStrictFlags(rest, map[string]bool{"period": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := services.JCourseHotQuery{Period: pf.values["period"]}
		if limit > 0 {
			q.Limit = &limit
		}
		data, text, err := svc.JCourseHot(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "jcourse course", "jcourse trend":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		var data any
		var text string
		if action == "trend" {
			data, text, err = svc.JCourseTrend(ctx, course)
		} else {
			data, text, err = svc.GetJCourseDetail(ctx, course)
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "jcourse review":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := svc.GetJCourseReview(ctx, services.JCourseReviewQuery{ID: id})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	case "jcourse reviews", "jcourse feed":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": action == "reviews", "query": true, "semester": true, "page": true, "limit": true, "order-by": true, "rating": true}, map[string]bool{"json": true, "ascend": true, "followed": action == "feed"})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		rating, err := intFlag(pf.values, "rating")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := services.JCourseReviewSearch{Query: pf.values["query"], Semester: pf.values["semester"], Page: page, Limit: limit, OrderBy: pf.values["order-by"], Ascend: pf.bools["ascend"]}
		if rating > 0 {
			q.Rating = &rating
		}
		var data any
		var text string
		if action == "reviews" {
			course, parseErr := parsePosInt(pf.values["course"])
			if parseErr != nil {
				return parseErr
			}
			data, text, err = svc.ListJCourseReviews(ctx, services.JCourseReviewsQuery{Course: course, JCourseReviewSearch: q})
		} else {
			data, text, err = svc.SearchJCourseReviews(ctx, services.JCourseFeedQuery{FollowedOnly: pf.bools["followed"], JCourseReviewSearch: q})
		}
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "jcourse teachers":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "department": true, "title": true, "page": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := svc.SearchJCourseTeachers(ctx, services.JCourseTeachersQuery{
			Query: pf.values["query"], Department: pf.values["department"], Title: pf.values["title"], Page: page, Limit: limit,
		})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "shuiyuan categories":
		pf, err := parseStrictFlags(rest, nil, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.ListShuiyuanCategories(ctx)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "shuiyuan topics":
		pf, err := parseStrictFlags(rest, map[string]bool{"category": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		cat, err := intFlag(pf.values, "category")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := svc.ListShuiyuanTopics(ctx, cat, page)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "shuiyuan search":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := svc.SearchShuiyuanTopics(ctx, pf.values["query"], page)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "shuiyuan topic":
		pf, err := parseStrictFlags(rest, map[string]bool{"topic": true, "page": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		topic, err := parsePosInt(pf.values["topic"])
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := svc.ReadShuiyuanTopic(ctx, topic, page, limit)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "mail folders":
		pf, err := parseStrictFlags(rest, nil, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.ListMailFolders(ctx)
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "mail count", "mail search":
		pf, err := parseStrictFlags(
			rest,
			map[string]bool{"folder": true, "query": true, "subject": true, "from": true, "since": true, "before": true, "page": action == "search", "limit": action == "search"},
			map[string]bool{"json": true, "unread": true, "flagged": true},
		)
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		filters := services.MailCountQuery{
			Folder: pf.values["folder"], Query: pf.values["query"], Subject: pf.values["subject"],
			From: pf.values["from"], Unread: pf.bools["unread"], Flagged: pf.bools["flagged"],
			Since: pf.values["since"], Before: pf.values["before"],
		}
		if action == "count" {
			data, text, err := svc.CountMail(ctx, filters)
			if err != nil {
				return err
			}
			return writeOut(streams.Stdout, pf.bools["json"], data, text)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := svc.SearchMail(ctx, services.MailSearchQuery{
			MailCountQuery: filters, Page: page, Limit: limit,
		})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "mail read":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": true, "folder": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.ReadMail(ctx, pf.values["id"], pf.values["folder"])
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	case "mail download":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": true, "part": true, "folder": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := svc.DownloadMailAttachment(ctx, pf.values["id"], pf.values["folder"], pf.values["part"])
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)

	default:
		return core.NewFailure(core.ErrUsage)
	}
}
