package core

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/term"
)

func interactive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

func prompt(text string) bool {
	fmt.Fprintf(os.Stderr, "%s\n核对账号、目标和内容，输入 yes 执行，其他输入取消：", text)
	line, e := bufio.NewReader(os.Stdin).ReadString('\n')
	return e == nil && strings.TrimSpace(line) == "yes"
}

func dialog(ctx context.Context, summary string) bool {
	const script = `ObjC.import("Foundation")
const data = $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
const details = ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding))
const app = Application.currentApplication()
app.includeStandardAdditions = true
const result = app.displayDialog(details, {withTitle:"SJTU-MCP · 核对账号、目标和内容", buttons:["取消","确认执行"], defaultButton:"取消", cancelButton:"取消", givingUpAfter:120})
if (result.gaveUp || result.buttonReturned !== "确认执行") throw Error("cancelled")`
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script)
	cmd.Stdin = strings.NewReader(summary)
	return cmd.Run() == nil
}

func declined() error {
	return &Failure{Code: ErrDenied, Message: "未获得本机确认，操作已取消。"}
}

func (s *Store) approvalSession(ctx context.Context, svc Service) (*loadedSnapshot, error) {
	dir, e := s.credDir(false)
	if e != nil {
		return nil, e
	}
	var snap *loadedSnapshot
	e = s.exclusive(ctx, dir, func() error {
		var err error
		snap, err = s.loadLocked(dir, svc)
		return err
	})
	return snap, e
}

// Approve binds the decision to the complete request and login snapshot.
// MCP cannot supply confirmation flags or execute the terminal prompt.
func (s *Store) Approve(ctx context.Context, svc Service, login, label string, details any) error {
	data, e := json.MarshalIndent(details, "", "  ")
	if e != nil || len(data) > 60000 {
		return NewFailure(ErrUsage)
	}
	summary := label + "\n" + string(data)
	mode := os.Getenv("SJTU_MCP_CONFIRM_MODE")
	switch {
	case runtime.GOOS == "darwin" && mode == "" && len(data) < 2500:
		if !dialog(ctx, summary) {
			return declined()
		}
	case mode != "code" && interactive():
		if !prompt(summary) {
			return declined()
		}
	default:
		if e := s.requestApproval(ctx, svc, login, summary); e != nil {
			return e
		}
	}
	snap, e := s.approvalSession(ctx, svc)
	if e != nil || snap.env.ID != login {
		return NewFailure(ErrChanged)
	}
	return nil
}

func (s *Store) approvalDir() (*os.Root, error) {
	home, e := s.DataHome()
	if e != nil {
		return nil, e
	}
	dir := filepath.Join(home, "approvals")
	if os.MkdirAll(dir, 0700) != nil {
		return nil, NewFailure(ErrStorage)
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() {
		return nil, NewFailure(ErrStorage)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, NewFailure(ErrStorage)
	}
	return root, nil
}

func fresh(root *os.Root, name string) bool {
	info, e := root.Lstat(name)
	return e == nil && info.Mode().IsRegular() && info.Size() < 65536 && time.Since(info.ModTime()) < 3*time.Minute
}

func (s *Store) requestApproval(ctx context.Context, svc Service, login, summary string) error {
	snap, e := s.approvalSession(ctx, svc)
	if e != nil || snap.env.ID != login {
		return NewFailure(ErrChanged)
	}
	root, e := s.approvalDir()
	if e != nil {
		return e
	}
	defer root.Close()
	digest := sha256.Sum256([]byte(login + "\x00" + summary))
	id := string(svc) + "-" + hex.EncodeToString(digest[:12])
	approved := id + ".ok"
	if fresh(root, approved) {
		raw, err := root.ReadFile(approved)
		if err == nil {
			value, err := openSealed(Service(approved), raw, snap.key)
			if err == nil && string(value) == summary && root.Remove(approved) == nil {
				return nil
			}
		}
	}
	name := id + ".pending"
	blob, e := seal(Service(name), []byte(summary), snap.key)
	if e != nil {
		return e
	}
	if entries, e := os.ReadDir(root.Name()); e == nil {
		for _, entry := range entries {
			n := entry.Name()
			if (strings.HasSuffix(n, ".pending") || strings.HasSuffix(n, ".ok")) && !fresh(root, n) {
				_ = root.Remove(n)
			}
		}
	}
	if root.WriteFile(name, blob, 0600) != nil {
		return NewFailure(ErrStorage)
	}
	return &Failure{Code: ErrTerminal, Message: "尚未执行。请本人在本机终端运行 sjtu-mcp confirm " + id + " 核对并批准，然后在三分钟内原样重试一次。"}
}

func (s *Store) Confirm(ctx context.Context, id string) error {
	if !interactive() {
		return declined()
	}
	return s.confirmPending(ctx, id, prompt)
}

func (s *Store) confirmPending(ctx context.Context, id string, ask func(string) bool) error {
	prefix, token, _ := strings.Cut(id, "-")
	svc, ok := ParseService(prefix)
	if _, e := hex.DecodeString(token); e != nil || len(token) != 24 || !ok {
		return declined()
	}
	root, e := s.approvalDir()
	if e != nil {
		return e
	}
	defer root.Close()
	name := id + ".pending"
	if !fresh(root, name) {
		return declined()
	}
	raw, e := root.ReadFile(name)
	if e != nil {
		return declined()
	}
	snap, e := s.approvalSession(ctx, svc)
	if e != nil {
		return e
	}
	summary, e := openSealed(Service(name), raw, snap.key)
	if e != nil || root.Remove(name) != nil || !ask(string(summary)) {
		return declined()
	}
	approved := id + ".ok"
	value, e := seal(Service(approved), summary, snap.key)
	if e != nil || root.WriteFile(approved, value, 0600) != nil {
		return declined()
	}
	return nil
}
