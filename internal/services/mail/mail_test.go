package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

type mockMailSession struct {
	filter      MailSearchFilter
	fetches     int
	onSearch    func()
	uidValidity uint32
	readOnly    bool
	fileBytes   []byte
	streamErr   error
	streamHook  func()
}

func (m *mockMailSession) ListFolders(context.Context) ([]MailFolder, error) {
	total, unread := uint32(2), uint32(1)
	return []MailFolder{{Path: "INBOX", Total: &total, Unread: &unread}}, nil
}
func (m *mockMailSession) OpenReadOnly(context.Context, string) (MailBoxInfo, error) {
	return MailBoxInfo{ReadOnly: m.readOnly, Exists: 2, UIDValidity: m.uidValidity}, nil
}
func (m *mockMailSession) SearchUIDs(_ context.Context, f MailSearchFilter) ([]uint32, error) {
	m.filter = f
	if m.onSearch != nil {
		m.onSearch()
	}
	return []uint32{11, 35}, nil
}
func (m *mockMailSession) FetchMessages(_ context.Context, uids []uint32) ([]MailRawMessage, error) {
	m.fetches++
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	var out []MailRawMessage
	for _, uid := range uids {
		out = append(out, MailRawMessage{
			UID:      uid,
			Subject:  "通知",
			From:     []string{"老师 teacher@sjtu.edu.cn"},
			Date:     &now,
			Unread:   true,
			BodyPart: &MailBodyPart{Part: "1", HTML: true},
			Attachments: []MailAttachment{
				{Part: "2", Name: account.SanitizeAttachmentName("../../测试报告.pdf", "f"), Type: "application/pdf"},
				{Part: "3", Name: account.SanitizeAttachmentName(`C:\tmp\hello.cmd`, "f"), Type: "text/plain"},
			},
			PartMeta: map[string]partEncoding{},
		})
	}
	return out, nil
}
func (m *mockMailSession) FetchOne(ctx context.Context, uid uint32) (*MailRawMessage, error) {
	list, err := m.FetchMessages(ctx, []uint32{uid})
	if err != nil || len(list) == 0 {
		return nil, core.NewFailure(core.ErrMailID)
	}
	return &list[0], nil
}
func (m *mockMailSession) StreamPart(_ context.Context, _ uint32, part string, _ int64) (io.ReadCloser, error) {
	if m.streamHook != nil {
		m.streamHook()
	}
	if m.streamErr != nil {
		return io.NopCloser(&errReader{err: m.streamErr}), nil
	}
	if part == "1" {
		return io.NopCloser(strings.NewReader("<p>正文 &amp; 内容</p><script>bad()</script>")), nil
	}
	return io.NopCloser(bytes.NewReader(m.fileBytes)), nil
}
func (m *mockMailSession) Close() error { return nil }

type errReader struct{ err error }

func (e *errReader) Read([]byte) (int, error) { return 0, e.err }

type mockMailDialer struct{ sess *mockMailSession }

func (d mockMailDialer) Dial(context.Context, core.MailCredential) (MailSession, error) {
	return d.sess, nil
}

func TestMailCountOnlySearchesUIDs(t *testing.T) {
	ctx := context.Background()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveMail(ctx, core.MailCredential{Address: "student@sjtu.edu.cn", Password: "test"}); err != nil {
		t.Fatal(err)
	}
	sess := &mockMailSession{uidValidity: 101, readOnly: true, streamHook: func() { t.Fatal("unexpected body stream") }}
	client := &Client{Session: account.Session{Store: store}, MailDialer: mockMailDialer{sess: sess}}
	q := MailCountQuery{Folder: "Private", Flagged: true, Unread: true, Since: "2026-10-01", Before: "2026-11-01", From: "teacher", Subject: "期中", Query: "考试"}
	out, text, err := client.CountMail(ctx, q)
	raw, jsonErr := json.Marshal(out)
	if err != nil || jsonErr != nil || string(raw) != `{"total":2}` || text != "共 2 封" || sess.fetches != 0 {
		t.Fatalf("mail count: %s %q fetched=%d err=%v/%v", raw, text, sess.fetches, err, jsonErr)
	}
	c := mailSearchCriteria(sess.filter)
	if !slices.Equal(c.Flag, []imap.Flag{imap.FlagFlagged}) || !slices.Equal(c.NotFlag, []imap.Flag{imap.FlagDeleted, imap.FlagSeen}) ||
		!slices.Equal(c.Text, []string{"考试"}) || !slices.Equal(c.Header, []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: "期中"}, {Key: "From", Value: "teacher"}}) ||
		c.Since.Format(time.DateOnly) != q.Since || c.Before.Format(time.DateOnly) != q.Before {
		t.Fatalf("wrong count criteria: %+v", c)
	}
	sess.readOnly = false
	if _, _, err := client.CountMail(ctx, q); err == nil {
		t.Fatal("expected writable mailbox rejection")
	}
	sess.readOnly = true
	sess.onSearch = func() {
		if err := store.SaveMail(ctx, core.MailCredential{Address: "another@sjtu.edu.cn", Password: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	out, text, err = client.CountMail(ctx, q)
	if err == nil || out.Total != 0 || text != "" || sess.fetches != 0 {
		t.Fatalf("changed account leaked result: %+v %q %v", out, text, err)
	}
}

func TestMailSearchReadAndSafeAttachmentDownload(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	store := &core.Store{HomeDir: home, Keyring: servicetest.NewKeyring()}
	if err := store.SaveMail(ctx, core.MailCredential{Address: "user@sjtu.edu.cn", Password: "secret"}); err != nil {
		t.Fatal(err)
	}
	payload := []byte{0, 255, 33, 66, 88, 9, 8, 0}
	sess := &mockMailSession{uidValidity: 101, readOnly: true, fileBytes: payload}
	client := &Client{Session: account.Session{Store: store}, MailDialer: mockMailDialer{sess: sess}}

	searched, _, err := client.SearchMail(ctx, MailSearchQuery{MailCountQuery: MailCountQuery{Unread: true, Flagged: true}, Limit: 1})
	if err != nil || !sess.filter.Flagged || !sess.filter.Unread || len(searched.Items) != 1 || searched.NextPage == nil || *searched.NextPage != 2 {
		t.Fatalf("SearchMail: %+v err=%v", searched, err)
	}
	msgID := searched.Items[0].ID

	read, _, err := client.ReadMail(ctx, msgID, "INBOX")
	if err != nil || read.Body != "正文 & 内容" || !read.Unread {
		t.Fatalf("ReadMail: %+v err=%v", read, err)
	}

	// Reject non-attachment part.
	if _, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "1"); !core.IsFailureCode(err, core.ErrAttachment) {
		t.Fatalf("expected attachment error for body part 1, got %v", err)
	}

	a, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "2")
	if err != nil {
		t.Fatalf("DownloadMailAttachment part 2: %v", err)
	}
	b, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "2")
	if err != nil || a.Path == b.Path {
		t.Fatalf("expected unique download paths: %q vs %q err=%v", a.Path, b.Path, err)
	}
	c, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "3")
	if err != nil || !strings.HasSuffix(c.Path, "-hello.cmd.download") {
		t.Fatalf("expected .download suffix for .cmd, got %q err=%v", c.Path, err)
	}
	// Verify real directory containment using EvalSymlinks (safe on Windows short paths & macOS /var).
	realExpected, _ := filepath.EvalSymlinks(filepath.Join(home, "downloads"))
	realActual, _ := filepath.EvalSymlinks(filepath.Dir(a.Path))
	if realActual != realExpected {
		t.Fatalf("attachment dir mismatch: %q != %q", realActual, realExpected)
	}
	for _, it := range []MailDownloadResult{a, b, c} {
		got, err := os.ReadFile(it.Path)
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("attachment bytes mismatch for %s", it.Path)
		}
	}

	// Stale message ID fails on different folder or UIDVALIDITY.
	if _, _, err := client.ReadMail(ctx, msgID, "Archive"); !core.IsFailureCode(err, core.ErrMailID) {
		t.Fatalf("expected mail_id error for wrong folder, got %v", err)
	}
	sess.uidValidity = 102
	if _, _, err := client.ReadMail(ctx, msgID, "INBOX"); !core.IsFailureCode(err, core.ErrMailID) {
		t.Fatalf("expected mail_id error for changed UIDVALIDITY, got %v", err)
	}

	// Transfer error cleans up temporary part file.
	sess.uidValidity = 101
	sess.streamErr = errors.New("stream reset")
	if _, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "2"); !core.IsFailureCode(err, core.ErrDownload) {
		t.Fatalf("expected download error on stream failure, got %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(home, "downloads"))
	if len(entries) != 3 {
		t.Fatalf("expected no stray .part files left, got %d files", len(entries))
	}
}
