package account

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestSaveDownloadCannotOverwriteOrEscape(t *testing.T) {
	c := &Session{Store: &core.Store{HomeDir: t.TempDir()}}
	path, err := c.SaveDownload(t.Context(), "one.ics", []byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.ics", "../other.ics", `..\other.ics`, "x:y"} {
		if _, err := c.SaveDownload(t.Context(), name, []byte("second")); !core.IsFailureCode(err, core.ErrDownload) {
			t.Fatal(name, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.SaveDownload(ctx, "cancel.ics", []byte("other")); !core.IsFailureCode(err, core.ErrInterrupted) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "first" {
		t.Fatal(string(data), err)
	}
}

func TestSafeAttachmentBase(t *testing.T) {
	if got := SafeAttachmentBase("report.pdf"); got != "report.pdf" {
		t.Fatalf("got %q", got)
	}
	if got := SafeAttachmentBase("setup.EXE"); got != "setup.EXE.download" {
		t.Fatalf("got %q", got)
	}
	if got := SafeAttachmentBase("run.sh"); got != "run.sh.download" {
		t.Fatalf("got %q", got)
	}
	longASCII := strings.Repeat("a", 80) + ".pdf"
	if got := SafeAttachmentBase(longASCII); utf8.RuneCountInString(got) != 70 || !strings.HasSuffix(got, ".pdf") {
		t.Fatalf("long ascii: len=%d got=%q", utf8.RuneCountInString(got), got)
	}
	longCJK := strings.Repeat("中", 100) + ".pdf"
	if got := SafeAttachmentBase(longCJK); len([]byte(got)) > 224 || !strings.HasSuffix(got, ".pdf") || !utf8.ValidString(got) {
		t.Fatalf("long cjk: bytes=%d got=%q", len([]byte(got)), got)
	}
	name := LocalAttachmentFilename("tool.bat")
	if !strings.HasSuffix(name, "-tool.bat.download") {
		t.Fatalf("local name: %q", name)
	}
}

type cancelOnRead struct {
	cancel context.CancelFunc
	data   []byte
	read   bool
}

func (r *cancelOnRead) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		n := copy(p, r.data)
		r.cancel()
		return n, nil
	}
	return 0, errors.New("should not read after cancel")
}

func TestSaveStream(t *testing.T) {
	dir := t.TempDir()
	saved, err := SaveStream(t.Context(), dir, "ok.txt", strings.NewReader("hello"), 5, 10)
	if err != nil || saved == nil || saved.Bytes != 5 || saved.Path != filepath.Join(dir, "ok.txt") {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
	if got, err := os.ReadFile(saved.Path); err != nil || string(got) != "hello" {
		t.Fatalf("content=%q err=%v", string(got), err)
	}

	// Duplicate filename preserves original with friendly message.
	if _, err := SaveStream(t.Context(), dir, "ok.txt", strings.NewReader("new"), 3, 10); !core.IsFailureCode(err, core.ErrDownload) || !strings.Contains(err.Error(), "目标文件已存在") {
		t.Fatalf("duplicate err=%v", err)
	}
	if got, _ := os.ReadFile(saved.Path); string(got) != "hello" {
		t.Fatalf("original overwritten: %q", string(got))
	}

	// Invalid filenames rejected.
	for _, bad := range []string{"../x", `..\x`, "a/b", `a\b`, "c:d", ".", "..", ""} {
		if _, err := SaveStream(t.Context(), dir, bad, strings.NewReader("x"), 1, 10); !core.IsFailureCode(err, core.ErrDownload) {
			t.Fatalf("bad=%q err=%v", bad, err)
		}
	}

	// Expected size exceeding maxBytes fails immediately.
	if _, err := SaveStream(t.Context(), dir, "big-meta.bin", strings.NewReader("x"), 11, 10); !core.IsFailureCode(err, core.ErrTooLarge) {
		t.Fatalf("big-meta err=%v", err)
	}

	// Stream exceeding maxBytes when expectedSize unknown (-1).
	if _, err := SaveStream(t.Context(), dir, "big-stream.bin", bytes.NewReader(make([]byte, 11)), -1, 10); !core.IsFailureCode(err, core.ErrTooLarge) {
		t.Fatalf("big-stream err=%v", err)
	}

	// maxBytes <= 0 disables size cap.
	if s, err := SaveStream(t.Context(), dir, "unlimited.bin", strings.NewReader("1234567890"), -1, 0); err != nil || s.Bytes != 10 {
		t.Fatalf("unlimited s=%+v err=%v", s, err)
	}

	// Size mismatch fails.
	if _, err := SaveStream(t.Context(), dir, "short.bin", strings.NewReader("abc"), 5, 10); !core.IsFailureCode(err, core.ErrDownload) {
		t.Fatalf("short err=%v", err)
	}

	// Zero-byte file allowed when expectedSize == 0.
	if s, err := SaveStream(t.Context(), dir, "empty.bin", strings.NewReader(""), 0, 10); err != nil || s.Bytes != 0 {
		t.Fatalf("empty s=%+v err=%v", s, err)
	}

	// Cancellation mid-stream returns ErrInterrupted and cleans up temp file.
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := SaveStream(ctx, dir, "cancel.bin", &cancelOnRead{cancel: cancel, data: []byte("ab")}, -1, 100); !core.IsFailureCode(err, core.ErrInterrupted) {
		t.Fatalf("cancel err=%v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".transfer-") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}

func TestTransferCheckStatusAndUncertain(t *testing.T) {
	for _, tc := range []struct {
		code int
		want core.FailureCode
		msg  string
	}{
		{http.StatusOK, "", ""},
		{http.StatusUnauthorized, core.ErrExpired, ""},
		{http.StatusForbidden, core.ErrDenied, ""},
		{http.StatusNotFound, core.ErrNotFound, ""},
		{http.StatusConflict, core.ErrDenied, "冲突"},
		{http.StatusTooManyRequests, core.ErrRateLimit, ""},
		{http.StatusInternalServerError, core.ErrResponse, "不要自动重试"},
		{http.StatusBadRequest, core.ErrResponse, ""},
	} {
		err := CheckStatus(tc.code)
		if tc.want == "" {
			if err != nil {
				t.Fatalf("status %d: unexpected error %v", tc.code, err)
			}
			continue
		}
		if !core.IsFailureCode(err, tc.want) || (tc.msg != "" && !strings.Contains(err.Error(), tc.msg)) {
			t.Fatalf("status %d: got %v, want code %s msg containing %q", tc.code, err, tc.want, tc.msg)
		}
	}

	s := &Session{HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("connection reset")
	})}}
	if err := s.Request(t.Context(), http.MethodPost, "https://example.invalid/mutate", nil, nil, nil); !core.IsFailureCode(err, core.ErrResponse) || !strings.Contains(err.Error(), "不要自动重试") {
		t.Fatalf("POST network error should be Uncertain, got %v", err)
	}
	if err := s.Request(t.Context(), http.MethodGet, "https://example.invalid/read", nil, nil, nil); !core.IsFailureCode(err, core.ErrNetwork) {
		t.Fatalf("GET network error should be ErrNetwork, got %v", err)
	}
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
