package webview

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwb"

	"github.com/egoist/mygo"
	"github.com/gofrs/flock"
)

const JWBWorkerFlag = "--jwb-worker"

// Keep session-only cookies in the same isolated browser between MCP calls.
// Its native controller runs in a child, independent of the user's desktop.
type jwbWorker struct {
	sync.Mutex
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
	done chan struct{}
}

var jwbProc jwbWorker

func (w *jwbWorker) start() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, JWBWorkerFlag)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		_ = in.Close()
		_ = out.Close()
		return err
	}
	done := make(chan struct{})
	w.in, w.out, w.cmd, w.done = in, bufio.NewReaderSize(out, 1<<20), cmd, done
	go func() { _ = cmd.Wait(); close(done) }()
	return nil
}

func RunBackgroundForm(ctx context.Context, q jwb.JWBRequest) (*jwb.JWBResult, error) {
	w := &jwbProc
	w.Lock()
	defer w.Unlock()
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrCancelled)
	}
	select {
	case <-w.done:
		w.cmd = nil
	default:
	}
	if w.cmd == nil && w.start() != nil {
		return nil, core.NewFailure(core.ErrWebView)
	}
	in, out := w.in, w.out
	answer := make(chan *jwb.JWBResult, 1)
	go func() {
		if json.NewEncoder(in).Encode(q) == nil {
			if line, err := out.ReadSlice('\n'); err == nil {
				var r jwb.JWBResult
				if json.Unmarshal(line, &r) == nil && r.Status != "" {
					answer <- &r
					return
				}
			}
		}
		answer <- nil
	}()
	limit := 100 * time.Second
	if q.Access != nil && q.Access.Action == "login" {
		limit = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	select {
	case r := <-answer:
		if r != nil {
			return r, nil
		}
	case <-ctx.Done():
	}
	// A lost response must never lead to a second write.
	_ = w.in.Close()
	_ = w.cmd.Process.Kill()
	w.cmd = nil
	return nil, core.NewFailure(core.ErrWebView)
}

// A dedicated SJTU_MCP_HOME must not share the default WebView profile.
func jwbSessionName(home string) string {
	if home == "" {
		return "sjtu-mcp-jwb"
	}
	return fmt.Sprintf("sjtu-mcp-jwb-%x", sha256.Sum256([]byte(filepath.Clean(home))))
}

func ServeJWBWorker() error {
	// The process name identifies the WebView2 storage directory on Windows.
	// Keep it stable across binary renames and isolated from the desktop GUI.
	mygo.App.SetName("sjtu-mcp-jwb")
	mygo.App.WhenReady(func() {
		session := mygo.NewSession(jwbSessionName(os.Getenv("SJTU_MCP_HOME")))
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "交我办 · 本人登录后自动转入后台", Width: 960, Height: 740, Hidden: true,
			Page: mygo.PageOptions{Untrusted: true, Session: session, BackgroundThrottling: mygo.ThrottlingOff},
		})
		p := w.Page()
		w.OnClosed(func() { mygo.App.Quit() })
		p.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault() })
		p.OnWillNavigate(func(e *mygo.NavigateEvent) {
			if !jwbNavigation(e.URL) {
				e.PreventDefault()
			}
		})
		p.OnDidNavigate(func(raw string) {
			origin := httpsOrigin(raw)
			if origin != core.JAccountOrigin {
				w.Hide()
			}
			w.SetTitle("交我办 · " + origin + " · 仅本人登录")
		})
		browser := &jwbBrowser{win: w, page: p}
		p.SetWindowOpenHandler(func(r mygo.WindowOpenRequest) *mygo.WindowOptions {
			if httpsOrigin(p.URL()) == jwb.JWBPortal && jwbStart(r.URL) && browser.opening.CompareAndSwap(true, false) {
				go func() { _ = p.LoadURL(r.URL) }()
			}
			return nil
		})
		go func() {
			defer mygo.App.Quit()
			s := bufio.NewScanner(os.Stdin)
			s.Buffer(nil, 512*1024)
			output := json.NewEncoder(os.Stdout)
			form := &backgroundPage{jwbBrowser: browser}
			for s.Scan() {
				var q jwb.JWBRequest
				if json.Unmarshal(s.Bytes(), &q) != nil {
					return
				}
				if q.Op == "logout" {
					// Only the local CLI exposes logout. MCP access is validated
					// separately and cannot dispatch this operation.
					_ = output.Encode(form.logout(session))
					return
				}
				if output.Encode(form.handle(q)) != nil {
					return
				}
			}
		}()
	})
	return mygo.App.Run()
}

func (b *backgroundPage) logout(session *mygo.Session) *jwb.JWBResult {
	if b.id != "" {
		return b.result("busy")
	}
	lock := lockSchoolSession()
	if lock == nil {
		return b.result("busy")
	}
	defer lock.Unlock()
	if session.ClearData(mygo.SiteDataAll) != nil {
		return b.result("error")
	}
	return b.result("signed_out")
}

func lockSchoolSession() *flock.Flock {
	home, err := core.DefaultStore().DataHome()
	if err != nil || os.MkdirAll(home, 0700) != nil {
		return nil
	}
	lock := flock.New(filepath.Join(home, ".jwb.lock"))
	if ok, err := lock.TryLock(); err != nil || !ok {
		return nil
	}
	return lock
}
