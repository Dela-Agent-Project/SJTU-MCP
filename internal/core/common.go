package core

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

const (
	AppName     = "sjtu-mcp" // Command and protocol identifier.
	DisplayName = "SJTU-MCP"
	devVersion  = "1.0.0-dev"
)

// Version is set at build time with -ldflags, or derived from Go module build info.
var Version string

func init() {
	if Version == "" {
		var mainVersion string
		if info, ok := debug.ReadBuildInfo(); ok {
			mainVersion = info.Main.Version
		}
		Version = resolveVersion(mainVersion)
	}
}

func resolveVersion(mainVersion string) string {
	base, _, _ := strings.Cut(strings.TrimSpace(mainVersion), "+")
	if base == "" || base == "(devel)" {
		return devVersion
	}
	v := "v" + strings.TrimPrefix(base, "v")
	if !semver.IsValid(v) {
		return devVersion
	}
	return strings.TrimPrefix(v, "v")
}

// Service identifies a campus account service managed by sjtu-mcp.
type Service string

const (
	ServiceTeaching Service = "teaching"
	ServiceCanvas   Service = "canvas"
	ServiceJCourse  Service = "jcourse"
	ServiceShuiyuan Service = "shuiyuan"
	ServiceMail     Service = "mail"
	ServiceShare    Service = "share"
	ServiceActivity Service = "activity"
	ServiceWJ       Service = "wj"
	ServicePan      Service = "pan"
)

// ServiceIDs lists all supported services in display order.
var ServiceIDs = []Service{
	ServiceTeaching,
	ServiceCanvas,
	ServiceJCourse,
	ServiceShuiyuan,
	ServiceMail,
	ServiceActivity,
	ServiceShare,
	ServiceWJ,
	ServicePan,
}

// ServiceNames maps service IDs to user-facing Chinese labels.
var ServiceNames = map[Service]string{
	ServiceTeaching: "教务系统",
	ServiceCanvas:   "Canvas",
	ServiceJCourse:  "选课社区",
	ServiceShuiyuan: "水源社区",
	ServiceMail:     "交大邮箱",
	ServiceShare:    "传承交大",
	ServiceActivity: "第二课堂",
	ServiceWJ:       "交大问卷",
	ServicePan:      "交大云盘",
}

// UsesToken reports whether the service accepts a single site-specific token.
func (svc Service) UsesToken() bool {
	switch svc {
	case ServiceCanvas, ServiceJCourse, ServiceShare, ServiceActivity, ServiceWJ, ServicePan:
		return true
	}
	return false
}

// ParseService validates and converts a CLI string into a Service.
func ParseService(s string) (Service, bool) {
	svc := Service(s)
	return svc, slices.Contains(ServiceIDs, svc)
}

// ServerSpec describes how MCP clients launch this single binary.
type ServerSpec struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func currentExecutable() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return ""
	} else if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe
}

// ServerCommand is shared by the CLI, desktop JSON preview and all Agent imports.
func (s *Store) ServerCommand() ServerSpec {
	exe := s.localExecutable
	if exe == "" {
		exe = currentExecutable()
	}
	return ServerSpec{Command: exe, Args: []string{"mcp"}}
}

// FailureCode is a stable machine-readable error code safe to return to users and MCP clients.
type FailureCode string

const (
	ErrSignedOut         FailureCode = "signed_out"
	ErrExpired           FailureCode = "expired"
	ErrChanged           FailureCode = "changed"
	ErrNetwork           FailureCode = "network"
	ErrInvalidData       FailureCode = "invalid_data"
	ErrWrongWeek         FailureCode = "wrong_week"
	ErrWrongDate         FailureCode = "wrong_date"
	ErrWebView           FailureCode = "webview"
	ErrCancelled         FailureCode = "cancelled"
	ErrTimeout           FailureCode = "timeout"
	ErrKeychain          FailureCode = "keychain"
	ErrUnreadable        FailureCode = "unreadable"
	ErrStorage           FailureCode = "storage"
	ErrBusy              FailureCode = "busy"
	ErrTerminal          FailureCode = "terminal"
	ErrInvalidCredential FailureCode = "invalid_credential"
	ErrMailCredential    FailureCode = "mail_credential"
	ErrAuthorization     FailureCode = "authorization"
	ErrRevoke            FailureCode = "revoke"
	ErrDenied            FailureCode = "denied"
	ErrNotFound          FailureCode = "not_found"
	ErrRateLimit         FailureCode = "rate_limit"
	ErrPagination        FailureCode = "pagination"
	ErrResponse          FailureCode = "response"
	ErrMailSearch        FailureCode = "mail_search"
	ErrMailID            FailureCode = "mail_id"
	ErrAttachment        FailureCode = "attachment"
	ErrTooLarge          FailureCode = "too_large"
	ErrDownload          FailureCode = "download"
	ErrInterrupted       FailureCode = "interrupted"
	ErrCleanup           FailureCode = "cleanup"
	ErrUsage             FailureCode = "usage"
	ErrUnexpected        FailureCode = "unexpected"
)

func baseMessage(code FailureCode) string {
	switch code {
	case ErrSignedOut:
		return "尚未登录。请打开 SJTU-MCP 界面或在终端运行 sjtu-mcp login。"
	case ErrExpired:
		return "登录已过期，需要重新登录。请打开 SJTU-MCP 界面或运行 sjtu-mcp login。"
	case ErrChanged:
		return "登录账号已切换或已退出。本次结果已丢弃，请重新查询。"
	case ErrNetwork:
		return "连接失败或学校服务异常。请检查网络，稍后重试。"
	case ErrInvalidData:
		return "教务网返回的内容无法识别。请稍后重试，或到 https://i.sjtu.edu.cn/ 核对。"
	case ErrWrongWeek:
		return "教务网没有返回指定的教学周，请核对学期和周次。"
	case ErrWrongDate:
		return "教务网校历无法确认这一天。请用 --semester 指定学期，或改按教学周查询。"
	case ErrWebView:
		return "无法启动系统 WebView 登录窗口。请检查系统 WebView 运行时后运行 sjtu-mcp doctor。"
	case ErrCancelled:
		return "已取消登录。需要时请重新发起登录。"
	case ErrTimeout:
		return "登录超时。请重新发起登录，并在 5 分钟内完成学校认证。"
	case ErrKeychain:
		if runtime.GOOS == "linux" {
			return "系统钥匙串不可用。请在桌面会话中启动并解锁提供 Secret Service 的钥匙串（例如 GNOME Keyring）。"
		}
		return "系统钥匙串不可用。请解锁系统凭据管理器或钥匙串，再运行 sjtu-mcp doctor。"
	case ErrUnreadable:
		return "无法解密本地凭据。请先解锁原系统钥匙串，仍失败时请重新登录。"
	case ErrStorage:
		return "无法安全读写本地数据目录。请检查 ~/.sjtu-mcp 或 SJTU_MCP_HOME 的路径和权限。"
	case ErrBusy:
		return "其他进程正在更新凭据，请稍后重试。"
	case ErrTerminal:
		return "请在本机交互式终端或桌面界面中输入凭据，不要将密码或密钥放入命令参数或对话。"
	case ErrInvalidCredential:
		return "凭据格式不正确，请确认复制的内容完整后重新登录。"
	case ErrMailCredential:
		return "请使用完整的 @sjtu.edu.cn 邮箱地址和非空的邮箱密码。"
	case ErrAuthorization:
		return "水源授权密文不完整或与本次登录不匹配。请从本次授权页面复制完整密文。"
	case ErrRevoke:
		return "水源未确认撤销。已保留本地凭据，请稍后重试撤销。"
	case ErrDenied:
		return "当前账号没有这个资源的访问权限，请核对资源和课程权限。"
	case ErrNotFound:
		return "找不到指定资源，请重新查询列表。"
	case ErrRateLimit:
		return "请求过于频繁，请稍后再试。"
	case ErrPagination:
		return "服务返回了重复或过多的分页，请缩小查询范围或到原网站核对。"
	case ErrResponse:
		return "服务返回了无法识别的数据，请稍后重试或到原网站核对。"
	case ErrMailSearch:
		return "邮箱未能执行搜索。请缩短日期范围，或改按主题、发件人查询。"
	case ErrMailID:
		return "邮件编号已失效或文件夹不符，请重新搜索并使用结果中的编号。"
	case ErrAttachment:
		return "找不到此附件。请使用这封邮件列出的附件 part 编号。"
	case ErrTooLarge:
		return "附件超过单次下载上限 50 MiB，请在原网站下载。"
	case ErrDownload:
		return "无法安全保存附件。请检查本地下载目录的权限、空间和文件名。"
	case ErrInterrupted:
		return "查询已取消。"
	case ErrCleanup:
		return "本地会话文件已清除，但钥匙串清理失败。请解锁后再运行 logout。"
	case ErrUsage:
		return "命令或参数无效。运行 sjtu-mcp --help 查看用法。"
	default:
		return "操作未完成。请运行 sjtu-mcp doctor 检查环境后重试。"
	}
}

// Failure is a safe, user-facing error with a fixed code and sanitized message.
type Failure struct {
	Code    FailureCode `json:"code"`
	Message string      `json:"message"`
}

func (f *Failure) Error() string { return f.Message }

// NewFailure builds a safe Failure, optionally scoped to a specific campus service.
func NewFailure(code FailureCode, service ...Service) *Failure {
	msg := baseMessage(code)
	if len(service) > 0 && service[0] != "" && service[0] != ServiceTeaching &&
		(code == ErrSignedOut || code == ErrExpired) {
		svc := service[0]
		stateText := "尚未登录"
		if code == ErrExpired {
			stateText = "凭据无效或已过期"
		}
		msg = fmt.Sprintf("%s %s。请打开 SJTU-MCP 或运行 sjtu-mcp login %s。", ServiceNames[svc], stateText, svc)
	}
	return &Failure{Code: code, Message: msg}
}

// SafeFailure ensures only sanitized local messages are exposed; upstream exceptions
// may contain raw requests, cookies, tokens, or redirect tickets.
func SafeFailure(err error) *Failure {
	if err == nil {
		return nil
	}
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	return NewFailure(ErrUnexpected)
}

// IsFailureCode reports whether err wraps a Failure with the given code.
func IsFailureCode(err error, code FailureCode) bool {
	var f *Failure
	return errors.As(err, &f) && f.Code == code
}

// ReadBodyLimit reads at most maxBytes from r, failing with code if the stream exceeds maxBytes.
func ReadBodyLimit(r io.Reader, maxBytes int64, code FailureCode) ([]byte, error) {
	if r == nil {
		return nil, NewFailure(code)
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, NewFailure(code)
	}
	return data, nil
}
