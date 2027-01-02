package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shuiyuan"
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

type commandAction func(context.Context, *services.Client, string, []string, IO) error

// Only pass the command its own service client, or the transport for public queries.
func bindCommand[T any](selectClient func(*services.Client) T, run func(context.Context, T, string, []string, io.Writer) error) commandAction {
	return func(ctx context.Context, svc *services.Client, action string, rest []string, streams IO) error {
		return run(ctx, selectClient(svc), action, rest, streams.Stdout)
	}
}

// Each top-level service command owns its usage text and action parser.
// Register it once here, in the same order as the top-level help.
type serviceCommand struct {
	name    string
	summary string
	help    string
	run     commandAction
}

var serviceCommands = []serviceCommand{
	newsCommand, jwcCommand, curriculumCommand, graduateCommand, templatesCommand,
	lecturesCommand, careerCommand, mapCommand, libraryCommand, studyCommand,
	busCommand, diningCommand, sportsCommand, gatesCommand, softwareCommand,
	mirrorsCommand, itCommand, hpcCommand, guidesCommand,
	activityCommand, shareCommand, canvasCommand, panCommand, jcourseCommand, shuiyuanCommand, mailCommand, wjCommand,
}

func (cmd serviceCommand) dispatch(ctx context.Context, svc *services.Client, args []string, streams IO) error {
	if len(args) == 0 || slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		return writeOut(streams.Stdout, slices.Contains(args, "--json"), map[string]string{"help": cmd.help}, cmd.help)
	}
	if args[0] == "write" {
		switch cmd.name {
		case "canvas":
			return writeAction(ctx, streams, args[1:], svc.Canvas().Write)
		case "jcourse":
			return writeAction(ctx, streams, args[1:], svc.JCourse().Write)
		}
	}
	return cmd.run(ctx, svc, args[0], args[1:], streams)
}

// HelpText returns top-level CLI usage documentation.
func HelpText() string {
	var public, accounts []string
	for _, cmd := range serviceCommands {
		line := fmt.Sprintf("  %-19s%s", cmd.name, cmd.summary)
		if _, login := core.ParseService(cmd.name); login {
			accounts = append(accounts, line)
		} else {
			public = append(public, line)
		}
	}
	return fmt.Sprintf(`%s %s  上海交通大学校园服务 · GUI + CLI + stdio MCP（非官方）

  sjtu-mcp           直接运行打开桌面引导界面；管道连接时自动提供 stdio MCP 服务
  gui                打开桌面引导界面
  install            打开桌面界面并直达「接入 Agent」页
  tools              按类别列出服务标识与工具数量，用 --services bus,dining 展开
  mcp                启动本地 MCP 服务，默认启用全部，可加 --services public
  search [关键词]    本地按分类、站名或用途搜校园网址，留空分组列出全部
%s
  login [服务]        默认登录教务网。教务网、第二课堂、交大问卷、传承交大使用 jAccount 窗口
  status [服务]       在线检查指定服务或全部服务
  timetable          查询本科生、研究生或教师本人的课表、每日空档和上课时间表
  exams              查本人考试安排（本科支持明文日历导出）
%s
  logout [服务]       清除指定服务的本机凭据，省略时退出全部
  doctor             检查本地目录、系统钥匙串和系统 WebView
  config             输出 MCP 客户端配置。用 --services jwc,canvas 限定启用的服务

需登录的服务   teaching / share / activity / canvas / pan / jcourse / shuiyuan / mail / wj
  sjtu-mcp login --role graduate  研究生登录，课表和考试默认查研究生平台
  sjtu-mcp login --role teacher   教师登录。默认 student（本科生），重新登录成功会替换原连接
  sjtu-mcp login canvas [--qr [--pan]]  扫码时申请个人长期令牌，可同时连接云盘
  sjtu-mcp login pan
  sjtu-mcp confirm 编号  本人核对后批准一次原样重试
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
  sjtu-mcp timetable --today        按登录身份查今日课表，教师查本人本科授课安排
  sjtu-mcp timetable --graduate --today   本科生连接也可指定研究生平台，支持 --free 和 --export-ics
  sjtu-mcp timetable --week next
  sjtu-mcp timetable --date 2026-09-20  按日查课时另列已知调课参考
  sjtu-mcp timetable --week 3 --weekday 2
  sjtu-mcp timetable --semester 2026-2027-1
  sjtu-mcp exams [--graduate] [--semester 学期] [--page 页码]  默认当前学期，本科每页 30 条，研究生每页 10 条
  sjtu-mcp exams --export-ics [--semester 学期]   将本科课名、考试时间和考场明文保存到本机

通用参数
  --json                 输出结构化 JSON
  -h, --help             查看用法
  -v, --version          查看版本

官网与下载  https://sjtumcp.changyo.me
请仅在学校官方页面或本机登录提示中输入凭据，勿将密码、密钥或 Cookie 发给助手。`, core.DisplayName, core.Version, strings.Join(public, "\n"), strings.Join(accounts, "\n"))
}

var digitsOnly = regexp.MustCompile(`^\d+$`)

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

func selectedServices(pf parsedFlags) ([]shared.ServiceMeta, error) {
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
		s, err := shared.ValidateKeyword(raw)
		if err != nil {
			return err
		}
		terms = strings.Fields(shared.NormalizeSearch(s))
	}
	details := pf.values["services"] != "" || len(terms) > 0
	group := ""
	total := 0
	var lines []string
	matches := []shared.ServiceMeta{}
	for _, svc := range selected {
		if len(terms) > 0 {
			label := svc.Group + " " + string(svc.ID) + " " + svc.Name + " "
			if svc.ID == core.ServiceTeaching {
				label += "教学信息服务网 "
			}
			found := []shared.ToolMeta{}
		tools:
			for _, tool := range svc.Tools {
				text := shared.NormalizeSearch(label + tool.Name + " " + tool.Description + " " + core.TeachingRoleLabel(tool.Roles))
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
				if len(tool.Roles) > 0 {
					tool.Description = core.TeachingRoleLabel(tool.Roles) + " · " + tool.Description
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
	case "search":
		return 0, runDirectoryCommand(args[1:], streams)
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
	case "doctor", "status", "logout":
		return runAccountCommand(ctx, svc, args, streams)
	case "confirm":
		if len(args) != 2 {
			return 1, core.NewFailure(core.ErrUsage)
		}
		if e := svc.Store.Confirm(ctx, args[1]); e != nil {
			return 1, e
		}
		return 0, writeOut(streams.Stdout, false, nil, "已批准，请在三分钟内原样重试一次。")
	case "login":
		return 0, runLoginCommand(ctx, svc, args[1:], streams)
	case "timetable":
		return 0, runTimetableCommand(ctx, svc.Teaching(), args[1:], streams)
	case "exams":
		return 0, runExamsCommand(ctx, svc.Teaching(), args[1:], streams)
	default:
		for _, command := range serviceCommands {
			if command.name == cmd {
				return 0, command.dispatch(ctx, svc, args[1:], streams)
			}
		}
		return 1, core.NewFailure(core.ErrUsage)
	}
}

func runAccountCommand(ctx context.Context, svc *services.Client, args []string, streams IO) (int, error) {
	cmd := args[0]
	pf, err := parseStrictFlags(args[1:], nil, map[string]bool{"json": true, "help": true, "revoke": cmd == "logout"})
	if err != nil || len(pf.positionals) > 1 || (cmd == "doctor" && len(pf.positionals) > 0) {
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
	// Help must return before any credential access, diagnostics or network request.
	if pf.bools["help"] {
		h := HelpText()
		return 0, writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}

	switch cmd {
	case "doctor":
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
		if target != "" {
			st := svc.CheckService(ctx, target)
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
	default:
		return 1, core.NewFailure(core.ErrUsage)
	}
}

func runLoginCommand(ctx context.Context, svc *services.Client, args []string, streams IO) error {
	pf, err := parseStrictFlags(args, map[string]bool{"role": true}, map[string]bool{"json": true, "stdin": true, "help": true, "qr": true, "pan": true})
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
	if role == "undergraduate" {
		role = core.RoleStudent
	}
	if specified && (target != core.ServiceTeaching || !core.ValidTeachingRole(role)) {
		return &core.Failure{Code: core.ErrUsage, Message: "只有教务系统支持 --role，请选择 student（本科生）、graduate（研究生）或 teacher（教师）。"}
	}
	if target == core.ServiceTeaching && !specified {
		role = core.RoleStudent
	}
	if pf.bools["help"] {
		h := HelpText()
		switch target {
		case core.ServiceWJ:
			h = wjCommand.help
		case core.ServiceActivity:
			h = activityCommand.help
		case core.ServiceShare:
			h = shareCommand.help
		}
		return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}
	useStdin := pf.bools["stdin"]
	if useStdin && target == core.ServiceTeaching {
		return core.NewFailure(core.ErrUsage)
	}
	connected := func() error {
		if target == core.ServiceTeaching {
			message := "已连接教务系统（" + core.TeachingRoleName(role) + "）。"
			if role == core.RoleTeacher {
				message += "\n运行 sjtu-mcp timetable --week current 查看本人本周授课安排。"
			} else {
				message += "\n试试 sjtu-mcp timetable --today"
			}
			return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"state": "connected", "role": role}, message)
		}
		return writeOut(streams.Stdout, pf.bools["json"], map[string]any{"state": "connected", "service": target},
			fmt.Sprintf("已连接%s。运行 sjtu-mcp %s --help 查看命令。", core.ServiceNames[target], target))
	}
	if pf.bools["pan"] && (!pf.bools["qr"] || target != core.ServiceCanvas) {
		return core.NewFailure(core.ErrUsage)
	}
	if target == core.ServicePan || pf.bools["qr"] {
		if useStdin || target != core.ServicePan && target != core.ServiceCanvas {
			return core.NewFailure(core.ErrUsage)
		}
		if target == core.ServiceCanvas {
			fmt.Fprintln(streams.Stderr, "扫码确认将新签发 Canvas 个人长期令牌。可在 Canvas 账号设置撤销。")
		}
		err := svc.QRLogin(ctx, target, pf.bools["pan"], func(path string) {
			fmt.Fprintln(streams.Stderr, "请本人打开下方临时图片，使用交我办扫码。请勿转发。", path)
		})
		if err != nil {
			return err
		}
		if pf.bools["pan"] {
			return writeOut(streams.Stdout, pf.bools["json"], map[string]any{"state": "connected", "services": []string{"canvas", "pan"}}, "已连接 Canvas 和交大云盘。")
		}
		return connected()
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

	var ch *shuiyuan.ShuiyuanChallenge
	if target == core.ServiceShuiyuan {
		ch, err = shuiyuan.NewShuiyuanAuthorization()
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

func intFlag(m map[string]string, k string) (int, error) {
	v, ok := m[k]
	if !ok {
		return 0, nil
	}
	return parsePosInt(v)
}

// Query subcommands accept only the listed value flags and --json.
func parseQueryFlags(args []string, names ...string) (parsedFlags, error) {
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	pf, err := parseStrictFlags(args, allowed, map[string]bool{"json": true})
	if err != nil || len(pf.positionals) > 0 {
		return parsedFlags{}, core.NewFailure(core.ErrUsage)
	}
	return pf, nil
}

func parseListFlags(args []string, names ...string) (parsedFlags, int, error) {
	pf, err := parseQueryFlags(args, append(names, "query", "page")...)
	if err != nil {
		return parsedFlags{}, 0, err
	}
	page, err := intFlag(pf.values, "page")
	return pf, page, err
}

func optionalPage(page int) *int {
	if page == 0 {
		return nil
	}
	return &page
}
