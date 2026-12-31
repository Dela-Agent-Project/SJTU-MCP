package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const (
	sjtuMailHost  = "mail.sjtu.edu.cn"
	sjtuMailAddr  = "mail.sjtu.edu.cn:993"
	maxMailBody   = 2 * 1024 * 1024
	maxMailAttach = 50 * 1024 * 1024
)

var (
	mailIDPattern   = regexp.MustCompile(`^[1-9]\d{0,9}-[0-9a-f]{16}$`)
	mailPartPattern = regexp.MustCompile(`^[1-9]\d*(?:\.[1-9]\d*)*$`)
	dangerousExtRe  = regexp.MustCompile(`(?i)\.(?:exe|com|bat|cmd|ps1|scr|msi|vbs|js|jar|lnk|url|desktop|command|hta|reg|scf|sh|app)$`)
)

// MailFolder describes a selectable mailbox folder.
type MailFolder struct {
	Path   string  `json:"path"`
	Total  *uint32 `json:"total,omitempty"`
	Unread *uint32 `json:"unread,omitempty"`
}

// MailAttachment describes a downloadable MIME attachment part.
type MailAttachment struct {
	Part string `json:"part"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size uint32 `json:"size,omitempty"`
}

// MailBodyPart describes the selected text/plain or text/html body part.
type MailBodyPart struct {
	Part     string
	HTML     bool
	Encoding string
	Charset  string
}

// MailRawMessage is the internal representation returned by MailSession.
type MailRawMessage struct {
	UID         uint32
	Subject     string
	From        []string
	Date        *time.Time
	Unread      bool
	BodyPart    *MailBodyPart
	Attachments []MailAttachment
	PartMeta    map[string]partEncoding
}

type partEncoding struct {
	Encoding string
	Charset  string
}

// MailBoxInfo describes an opened read-only IMAP mailbox.
type MailBoxInfo struct {
	ReadOnly    bool
	Exists      uint32
	UIDValidity uint32
}

// MailSearchFilter holds validated IMAP search filters.
type MailSearchFilter struct {
	Query   string
	Subject string
	From    string
	Unread  bool
	Flagged bool
	Since   *time.Time
	Before  *time.Time
}

// MailSession abstracts a live read-only IMAP session so tests can mock the network boundary.
type MailSession interface {
	ListFolders(ctx context.Context) ([]MailFolder, error)
	OpenReadOnly(ctx context.Context, folder string) (MailBoxInfo, error)
	SearchUIDs(ctx context.Context, filter MailSearchFilter) ([]uint32, error)
	FetchMessages(ctx context.Context, uids []uint32) ([]MailRawMessage, error)
	FetchOne(ctx context.Context, uid uint32) (*MailRawMessage, error)
	StreamPart(ctx context.Context, uid uint32, part string, maxBytes int64) (io.ReadCloser, error)
	Close() error
}

// MailDialer opens an authenticated MailSession.
type MailDialer interface {
	Dial(ctx context.Context, cred core.MailCredential) (MailSession, error)
}

type defaultMailDialer struct{}

func mailWordDecoder() *mime.WordDecoder {
	return &mime.WordDecoder{
		CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
			return decodeCharsetReader(charset, input), nil
		},
	}
}

func decodeCharsetReader(charset string, input io.Reader) io.Reader {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "gbk", "gb2312", "gb18030", "cp936", "x-gbk":
		return transform.NewReader(input, simplifiedchinese.GB18030.NewDecoder())
	case "big5":
		return transform.NewReader(input, traditionalchinese.Big5.NewDecoder())
	default:
		return input
	}
}

func decodeTransferReader(encoding string, r io.Reader) io.Reader {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, r)
	case "quoted-printable":
		return quotedprintable.NewReader(r)
	default:
		return r
	}
}

func (defaultMailDialer) Dial(ctx context.Context, cred core.MailCredential) (MailSession, error) {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: sjtuMailHost,
	}
	client, err := imapclient.DialTLS(sjtuMailAddr, &imapclient.Options{
		TLSConfig:   tlsCfg,
		Dialer:      dialer,
		WordDecoder: mailWordDecoder(),
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	if err := client.Login(cred.Address, cred.Password).Wait(); err != nil {
		stop()
		_ = client.Close()
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		var imapErr *imap.Error
		if errors.As(err, &imapErr) && imapErr.Type == imap.StatusResponseTypeNo {
			return nil, core.NewFailure(core.ErrExpired, core.ServiceMail)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	return &imapMailSession{client: client, stopCancel: stop}, nil
}

type imapMailSession struct {
	client     *imapclient.Client
	stopCancel func() bool
}

func (s *imapMailSession) Close() error {
	if s.stopCancel != nil {
		s.stopCancel()
	}
	return s.client.Close()
}

func (s *imapMailSession) ListFolders(ctx context.Context) ([]MailFolder, error) {
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	listOpts := &imap.ListOptions{
		ReturnStatus: &imap.StatusOptions{NumMessages: true, NumUnseen: true},
	}
	mailboxes, err := s.client.List("", "*", listOpts).Collect()
	if err != nil {
		// Fallback for servers without LIST-STATUS.
		mailboxes, err = s.client.List("", "*", nil).Collect()
		if err != nil {
			if ctx.Err() != nil {
				return nil, core.NewFailure(core.ErrInterrupted)
			}
			return nil, core.NewFailure(core.ErrNetwork)
		}
	}
	out := make([]MailFolder, 0, len(mailboxes))
	for _, mb := range mailboxes {
		if slices.Contains(mb.Attrs, imap.MailboxAttrNoSelect) {
			continue
		}
		if hasControlOrBidi(mb.Mailbox) {
			continue
		}
		f := MailFolder{Path: mb.Mailbox}
		if mb.Status != nil {
			f.Total = mb.Status.NumMessages
			f.Unread = mb.Status.NumUnseen
		}
		out = append(out, f)
	}
	return out, nil
}

func (s *imapMailSession) OpenReadOnly(ctx context.Context, folder string) (MailBoxInfo, error) {
	if ctx.Err() != nil {
		return MailBoxInfo{}, core.NewFailure(core.ErrInterrupted)
	}
	data, err := s.client.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		if ctx.Err() != nil {
			return MailBoxInfo{}, core.NewFailure(core.ErrInterrupted)
		}
		var imapErr *imap.Error
		if errors.As(err, &imapErr) && imapErr.Type == imap.StatusResponseTypeNo {
			return MailBoxInfo{}, core.NewFailure(core.ErrNotFound)
		}
		return MailBoxInfo{}, core.NewFailure(core.ErrNetwork)
	}
	return MailBoxInfo{
		ReadOnly:    data.ReadOnly,
		Exists:      data.NumMessages,
		UIDValidity: data.UIDValidity,
	}, nil
}

func mailSearchCriteria(filter MailSearchFilter) *imap.SearchCriteria {
	criteria := &imap.SearchCriteria{
		NotFlag: []imap.Flag{imap.FlagDeleted},
	}
	if filter.Unread {
		criteria.NotFlag = append(criteria.NotFlag, imap.FlagSeen)
	}
	if filter.Flagged {
		criteria.Flag = []imap.Flag{imap.FlagFlagged}
	}
	if filter.Query != "" {
		criteria.Text = []string{filter.Query}
	}
	if filter.Subject != "" {
		criteria.Header = append(criteria.Header, imap.SearchCriteriaHeaderField{Key: "Subject", Value: filter.Subject})
	}
	if filter.From != "" {
		criteria.Header = append(criteria.Header, imap.SearchCriteriaHeaderField{Key: "From", Value: filter.From})
	}
	if filter.Since != nil {
		criteria.Since = *filter.Since
	}
	if filter.Before != nil {
		criteria.Before = *filter.Before
	}
	return criteria
}

func (s *imapMailSession) SearchUIDs(ctx context.Context, filter MailSearchFilter) ([]uint32, error) {
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	data, err := s.client.UIDSearch(mailSearchCriteria(filter), nil).Wait()
	if err != nil {
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		var imapErr *imap.Error
		if errors.As(err, &imapErr) {
			return nil, core.NewFailure(core.ErrMailSearch)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	uids := data.AllUIDs()
	out := make([]uint32, len(uids))
	for i, u := range uids {
		out[i] = uint32(u)
	}
	return out, nil
}

func (s *imapMailSession) FetchMessages(ctx context.Context, uids []uint32) ([]MailRawMessage, error) {
	if len(uids) == 0 {
		return nil, nil
	}
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	var set imap.UIDSet
	for _, u := range uids {
		set.AddNum(imap.UID(u))
	}
	opts := &imap.FetchOptions{
		UID:           true,
		Flags:         true,
		Envelope:      true,
		InternalDate:  true,
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
	}
	buffers, err := s.client.Fetch(set, opts).Collect()
	if err != nil {
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	out := make([]MailRawMessage, 0, len(buffers))
	for _, buf := range buffers {
		out = append(out, convertFetchBuffer(buf))
	}
	return out, nil
}

func (s *imapMailSession) FetchOne(ctx context.Context, uid uint32) (*MailRawMessage, error) {
	list, err := s.FetchMessages(ctx, []uint32{uid})
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].UID == uid {
			return &list[i], nil
		}
	}
	return nil, core.NewFailure(core.ErrMailID)
}

func (s *imapMailSession) StreamPart(ctx context.Context, uid uint32, part string, maxBytes int64) (io.ReadCloser, error) {
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	partNums, err := parsePartNumbers(part)
	if err != nil {
		return nil, core.NewFailure(core.ErrAttachment)
	}
	var set imap.UIDSet
	set.AddNum(imap.UID(uid))
	sec := &imap.FetchItemBodySection{
		Part: partNums,
		Peek: true,
	}
	if maxBytes > 0 {
		// Allow extra overhead for base64/quoted-printable transfer encoding (~4/3x).
		sec.Partial = &imap.SectionPartial{Offset: 0, Size: maxBytes*2 + 4096}
	}
	cmd := s.client.Fetch(set, &imap.FetchOptions{
		UID:         true,
		BodySection: []*imap.FetchItemBodySection{sec},
	})
	msg := cmd.Next()
	if msg == nil {
		_ = cmd.Close()
		return nil, core.NewFailure(core.ErrNotFound)
	}
	for {
		item := msg.Next()
		if item == nil {
			break
		}
		if bs, ok := item.(imapclient.FetchItemDataBodySection); ok && bs.Literal != nil {
			return &imapPartReader{r: bs.Literal, cmd: cmd}, nil
		}
	}
	_ = cmd.Close()
	return nil, core.NewFailure(core.ErrNotFound)
}

type imapPartReader struct {
	r   io.Reader
	cmd *imapclient.FetchCommand
}

func (p *imapPartReader) Read(b []byte) (int, error) { return p.r.Read(b) }
func (p *imapPartReader) Close() error {
	_, _ = io.Copy(io.Discard, p.r)
	return p.cmd.Close()
}

func convertFetchBuffer(buf *imapclient.FetchMessageBuffer) MailRawMessage {
	msg := MailRawMessage{
		UID:      uint32(buf.UID),
		Unread:   !slices.Contains(buf.Flags, imap.FlagSeen),
		PartMeta: map[string]partEncoding{},
	}
	if !buf.InternalDate.IsZero() {
		t := buf.InternalDate.UTC()
		msg.Date = &t
	}
	if buf.Envelope != nil {
		msg.Subject = CleanField(buf.Envelope.Subject)
		if msg.Date == nil && !buf.Envelope.Date.IsZero() {
			t := buf.Envelope.Date.UTC()
			msg.Date = &t
		}
		for _, a := range buf.Envelope.From {
			addr := a.Addr()
			label := strings.TrimSpace(a.Name + " " + addr)
			if label != "" {
				msg.From = append(msg.From, CleanField(label))
			}
		}
	}
	if buf.BodyStructure != nil {
		walkBodyStructure(buf.BodyStructure, nil, &msg)
	}
	return msg
}

func walkBodyStructure(bs imap.BodyStructure, path []int, out *MailRawMessage) {
	switch node := bs.(type) {
	case *imap.BodyStructureMultiPart:
		for i, child := range node.Children {
			childPath := append(slices.Clone(path), i+1)
			walkBodyStructure(child, childPath, out)
		}
	case *imap.BodyStructureSinglePart:
		partStr := "1"
		if len(path) > 0 {
			nums := make([]string, len(path))
			for i, n := range path {
				nums[i] = strconv.Itoa(n)
			}
			partStr = strings.Join(nums, ".")
		}
		if !mailPartPattern.MatchString(partStr) {
			return
		}
		mediaType := strings.ToLower(node.MediaType())
		disp := ""
		if d := node.Disposition(); d != nil {
			disp = strings.ToLower(d.Value)
		}
		filename := node.Filename()
		charset := ""
		if node.Params != nil {
			charset = node.Params["charset"]
		}
		out.PartMeta[partStr] = partEncoding{Encoding: node.Encoding, Charset: charset}

		isFile := disp == "attachment" || mediaType == "message/rfc822" || filename != ""
		if isFile || (!strings.HasPrefix(mediaType, "text/") && disp == "inline") {
			fallback := "附件-" + partStr
			if mediaType == "message/rfc822" {
				fallback = "邮件.eml"
			}
			out.Attachments = append(out.Attachments, MailAttachment{
				Part: partStr,
				Name: sanitizeAttachmentName(filename, fallback),
				Type: CleanText(mediaType, 100),
				Size: node.Size,
			})
		} else if mediaType == "text/plain" && (out.BodyPart == nil || out.BodyPart.HTML) {
			out.BodyPart = &MailBodyPart{Part: partStr, HTML: false, Encoding: node.Encoding, Charset: charset}
		} else if mediaType == "text/html" && out.BodyPart == nil {
			out.BodyPart = &MailBodyPart{Part: partStr, HTML: true, Encoding: node.Encoding, Charset: charset}
		}
	}
}

func parsePartNumbers(part string) ([]int, error) {
	if !mailPartPattern.MatchString(part) {
		return nil, core.NewFailure(core.ErrAttachment)
	}
	segments := strings.Split(part, ".")
	out := make([]int, len(segments))
	for i, seg := range segments {
		n, err := strconv.Atoi(seg)
		if err != nil || n <= 0 {
			return nil, core.NewFailure(core.ErrAttachment)
		}
		out[i] = n
	}
	return out, nil
}

func hasControlOrBidi(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || isBidiControl(r) {
			return true
		}
	}
	return false
}

func validateMailFolder(folder string) (string, error) {
	if folder == "" {
		return "INBOX", nil
	}
	if len(folder) > 512 || hasControlOrBidi(folder) {
		return "", core.NewFailure(core.ErrUsage)
	}
	return folder, nil
}

func sanitizeAttachmentName(raw, fallback string) string {
	// Take basename across both Unix and Windows separators.
	idx := strings.LastIndexAny(raw, `/\`)
	if idx >= 0 {
		raw = raw[idx+1:]
	}
	cleaned := norm.NFC.String(CleanText(raw, 180))
	var b strings.Builder
	for _, r := range cleaned {
		switch r {
		case '<', '>', ':', '"', '|', '?', '*':
			b.WriteByte('_')
		default:
			if unicode.IsControl(r) || isBidiControl(r) {
				b.WriteByte('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	name := strings.Trim(b.String(), ". ")
	if name == "" {
		return fallback
	}
	return name
}

func mailMessageID(loginID, folder string, uidValidity, uid uint32) string {
	raw, _ := json.Marshal([]any{loginID, folder, strconv.FormatUint(uint64(uidValidity), 10), uid})
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("%d-%s", uid, hex.EncodeToString(sum[:8]))
}

func (c *Client) dialMail(ctx context.Context, cred core.MailCredential, timeout time.Duration) (MailSession, context.CancelFunc, error) {
	d := c.MailDialer
	if d == nil {
		d = defaultMailDialer{}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	sess, err := d.Dial(reqCtx, cred)
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return nil, nil, core.NewFailure(core.ErrInterrupted)
		}
		if f := core.SafeFailure(err); f.Code != core.ErrUnexpected {
			return nil, nil, f
		}
		return nil, nil, core.NewFailure(core.ErrNetwork)
	}
	return sess, cancel, nil
}

func openValidatedFolder(ctx context.Context, sess MailSession, folder string) (MailBoxInfo, error) {
	box, err := sess.OpenReadOnly(ctx, folder)
	if err != nil {
		return MailBoxInfo{}, err
	}
	if !box.ReadOnly || box.UIDValidity == 0 {
		return MailBoxInfo{}, core.NewFailure(core.ErrResponse)
	}
	return box, nil
}

// CheckMail verifies SJTU IMAP credentials online without modifying state.
func (c *Client) CheckMail(ctx context.Context, cred core.MailCredential) error {
	sess, cancel, err := c.dialMail(ctx, cred, 30*time.Second)
	if err != nil {
		return err
	}
	defer cancel()
	defer sess.Close()
	_, err = openValidatedFolder(ctx, sess, "INBOX")
	return err
}

// MailFoldersResult wraps mailbox folder listing.
type MailFoldersResult struct {
	Items []MailFolder `json:"items"`
}

// ListMailFolders lists readable SJTU mailbox folders.
func (c *Client) ListMailFolders(ctx context.Context) (MailFoldersResult, string, error) {
	items, err := core.WithCredential(ctx, c.Store, core.ServiceMail, core.ValidateMail, func(cred core.MailCredential, _ string) ([]MailFolder, error) {
		sess, cancel, err := c.dialMail(ctx, cred, 30*time.Second)
		if err != nil {
			return nil, err
		}
		defer cancel()
		defer sess.Close()
		return sess.ListFolders(ctx)
	})
	if err != nil {
		return MailFoldersResult{}, "", err
	}
	res := MailFoldersResult{Items: items}
	text := FormatRows(res.Items, nil, func(f MailFolder) string {
		unread, total := "?", "?"
		if f.Unread != nil {
			unread = strconv.FormatUint(uint64(*f.Unread), 10)
		}
		if f.Total != nil {
			total = strconv.FormatUint(uint64(*f.Total), 10)
		}
		return fmt.Sprintf("%s  %s 未读 / %s 封", f.Path, unread, total)
	})
	return res, text, nil
}

// MailCountQuery holds the filters shared by counting and listing mail.
type MailCountQuery struct {
	Folder  string `json:"folder,omitempty" jsonschema:"完整文件夹路径，默认 INBOX"`
	Query   string `json:"query,omitempty" jsonschema:"由邮箱服务器在邮件头和正文中搜索"`
	Subject string `json:"subject,omitempty" jsonschema:"按主题搜索"`
	From    string `json:"from,omitempty" jsonschema:"按发件人搜索"`
	Unread  bool   `json:"unread,omitempty" jsonschema:"仅查未读邮件"`
	Flagged bool   `json:"flagged,omitempty" jsonschema:"仅查星标邮件（IMAP Flagged）"`
	Since   string `json:"since,omitempty" jsonschema:"收件日期起点 YYYY-MM-DD，含当天"`
	Before  string `json:"before,omitempty" jsonschema:"收件日期终点 YYYY-MM-DD，不含当天"`
}

type MailCountResult struct {
	Total int `json:"total"`
}

type MailSearchQuery struct {
	MailCountQuery
	Page  int `json:"page,omitempty" jsonschema:"从 1 开始的页码"`
	Limit int `json:"limit,omitempty" jsonschema:"每页条数，最多 50"`
}

// MailSummary is a single email summary returned by search_sjtu_mail.
type MailSummary struct {
	ID          string           `json:"id"`
	Subject     string           `json:"subject"`
	From        []string         `json:"from"`
	Date        *string          `json:"date"`
	Unread      bool             `json:"unread"`
	Attachments []MailAttachment `json:"attachments"`
}

// MailSearchResult is the paginated output of search_sjtu_mail.
type MailSearchResult struct {
	Folder   string        `json:"folder"`
	Total    int           `json:"total"`
	Items    []MailSummary `json:"items"`
	NextPage *int          `json:"nextPage"`
}

func toMailSummary(m MailRawMessage, id string) MailSummary {
	subj := m.Subject
	if subj == "" {
		subj = "(无主题)"
	}
	var dateStr *string
	if m.Date != nil {
		s := m.Date.UTC().Format(time.RFC3339)
		dateStr = &s
	}
	from := m.From
	if from == nil {
		from = []string{}
	}
	att := m.Attachments
	if att == nil {
		att = []MailAttachment{}
	}
	return MailSummary{
		ID:          id,
		Subject:     subj,
		From:        from,
		Date:        dateStr,
		Unread:      m.Unread,
		Attachments: att,
	}
}

func formatMailLine(m MailSummary) string {
	unread := ""
	if m.Unread {
		unread = "[未读] "
	}
	dateText := ""
	if m.Date != nil {
		dateText = LocalTime(*m.Date)
	}
	line := fmt.Sprintf("%s  %s%s\n  %s  %s", m.ID, unread, m.Subject, dateText, strings.Join(m.From, ", "))
	for _, a := range m.Attachments {
		line += fmt.Sprintf("\n  附件 %s  %s", a.Part, a.Name)
	}
	return line
}

// CountMail counts matching UIDs without fetching headers or MIME parts.
func (c *Client) CountMail(ctx context.Context, q MailCountQuery) (MailCountResult, string, error) {
	res, err := c.searchMail(ctx, q, 0, 0)
	if err != nil {
		return MailCountResult{}, "", err
	}
	return MailCountResult{Total: res.Total}, fmt.Sprintf("共 %d 封", res.Total), nil
}

// SearchMail searches a SJTU mailbox folder online without fetching message bodies.
func (c *Client) SearchMail(ctx context.Context, q MailSearchQuery) (MailSearchResult, string, error) {
	page, err := ValidatePage(q.Page)
	if err != nil {
		return MailSearchResult{}, "", err
	}
	limit, err := ValidateLimit(q.Limit, 10, 50)
	if err != nil {
		return MailSearchResult{}, "", err
	}
	res, err := c.searchMail(ctx, q.MailCountQuery, page, limit)
	if err != nil {
		return res, "", err
	}
	bodyText := FormatRows(res.Items, res.NextPage, formatMailLine)
	return res, fmt.Sprintf("%s  共 %d 封\n%s", res.Folder, res.Total, bodyText), nil
}

// A zero limit is reserved for counting. SearchMail always passes a positive limit.
func (c *Client) searchMail(ctx context.Context, q MailCountQuery, page, limit int) (MailSearchResult, error) {
	folder, err := validateMailFolder(q.Folder)
	if err != nil {
		return MailSearchResult{}, err
	}
	filter := MailSearchFilter{Unread: q.Unread, Flagged: q.Flagged}
	if q.Query != "" {
		if filter.Query, err = ValidateKeyword(q.Query); err != nil {
			return MailSearchResult{}, err
		}
	}
	if q.Subject != "" {
		if filter.Subject, err = ValidateKeyword(q.Subject); err != nil {
			return MailSearchResult{}, err
		}
	}
	if q.From != "" {
		if filter.From, err = ValidateKeyword(q.From); err != nil {
			return MailSearchResult{}, err
		}
	}
	if q.Since != "" {
		if !isoDatePattern.MatchString(q.Since) {
			return MailSearchResult{}, core.NewFailure(core.ErrUsage)
		}
		t, tErr := time.Parse("2006-01-02", q.Since)
		if tErr != nil || t.IsZero() || t.Year() < 1 {
			return MailSearchResult{}, core.NewFailure(core.ErrUsage)
		}
		filter.Since = &t
	}
	if q.Before != "" {
		if !isoDatePattern.MatchString(q.Before) {
			return MailSearchResult{}, core.NewFailure(core.ErrUsage)
		}
		t, tErr := time.Parse("2006-01-02", q.Before)
		if tErr != nil || t.IsZero() || t.Year() < 1 {
			return MailSearchResult{}, core.NewFailure(core.ErrUsage)
		}
		filter.Before = &t
	}
	if filter.Since != nil && filter.Before != nil && !filter.Since.Before(*filter.Before) {
		return MailSearchResult{}, core.NewFailure(core.ErrUsage)
	}

	return core.WithCredential(ctx, c.Store, core.ServiceMail, core.ValidateMail, func(cred core.MailCredential, loginID string) (MailSearchResult, error) {
		sess, cancel, err := c.dialMail(ctx, cred, 30*time.Second)
		if err != nil {
			return MailSearchResult{}, err
		}
		defer cancel()
		defer sess.Close()
		box, err := openValidatedFolder(ctx, sess, folder)
		if err != nil {
			return MailSearchResult{}, err
		}
		var uids []uint32
		if box.Exists > 0 {
			uids, err = sess.SearchUIDs(ctx, filter)
			if err != nil {
				return MailSearchResult{}, err
			}
		}
		if limit == 0 {
			return MailSearchResult{Total: len(uids)}, nil
		}
		slices.SortFunc(uids, func(a, b uint32) int {
			if b > a {
				return 1
			}
			if b < a {
				return -1
			}
			return 0
		})
		start := (page - 1) * limit
		var selected []uint32
		if start < len(uids) {
			selected = uids[start:min(len(uids), start+limit)]
		}
		var rawMsgs []MailRawMessage
		if len(selected) > 0 {
			rawMsgs, err = sess.FetchMessages(ctx, selected)
			if err != nil {
				return MailSearchResult{}, err
			}
		}
		selectedSet := map[uint32]bool{}
		for _, u := range selected {
			selectedSet[u] = true
		}
		filtered := make([]MailRawMessage, 0, len(rawMsgs))
		for _, m := range rawMsgs {
			if selectedSet[m.UID] {
				filtered = append(filtered, m)
			}
		}
		slices.SortFunc(filtered, func(a, b MailRawMessage) int {
			if b.UID > a.UID {
				return 1
			}
			if b.UID < a.UID {
				return -1
			}
			return 0
		})
		items := make([]MailSummary, 0, len(filtered))
		for _, m := range filtered {
			items = append(items, toMailSummary(m, mailMessageID(loginID, folder, box.UIDValidity, m.UID)))
		}
		var next *int
		if len(uids) > page*limit {
			n := page + 1
			next = &n
		}
		return MailSearchResult{
			Folder:   folder,
			Total:    len(uids),
			Items:    items,
			NextPage: next,
		}, nil
	})
}

func findValidatedMessage(ctx context.Context, sess MailSession, loginID, folder, id string) (*MailRawMessage, error) {
	if !mailIDPattern.MatchString(id) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	box, err := openValidatedFolder(ctx, sess, folder)
	if err != nil {
		return nil, err
	}
	uidStr, _, _ := strings.Cut(id, "-")
	uid64, err := strconv.ParseUint(uidStr, 10, 32)
	if err != nil {
		return nil, core.NewFailure(core.ErrMailID)
	}
	uid := uint32(uid64)
	if id != mailMessageID(loginID, folder, box.UIDValidity, uid) {
		return nil, core.NewFailure(core.ErrMailID)
	}
	msg, err := sess.FetchOne(ctx, uid)
	if err != nil || msg == nil || msg.UID != uid {
		if err != nil && !core.IsFailureCode(err, core.ErrMailID) {
			return nil, err
		}
		return nil, core.NewFailure(core.ErrMailID)
	}
	return msg, nil
}

// MailReadResult is the output of read_sjtu_mail.
type MailReadResult struct {
	MailSummary
	Folder    string `json:"folder"`
	Body      string `json:"body"`
	Truncated bool   `json:"truncated"`
}

// ReadMail reads the plain-text body of a message without changing its Seen flag.
func (c *Client) ReadMail(ctx context.Context, id, folder string) (MailReadResult, string, error) {
	folder, err := validateMailFolder(folder)
	if err != nil {
		return MailReadResult{}, "", err
	}
	if !mailIDPattern.MatchString(id) {
		return MailReadResult{}, "", core.NewFailure(core.ErrUsage)
	}
	res, err := core.WithCredential(ctx, c.Store, core.ServiceMail, core.ValidateMail, func(cred core.MailCredential, loginID string) (MailReadResult, error) {
		sess, cancel, err := c.dialMail(ctx, cred, 30*time.Second)
		if err != nil {
			return MailReadResult{}, err
		}
		defer cancel()
		defer sess.Close()
		msg, err := findValidatedMessage(ctx, sess, loginID, folder, id)
		if err != nil {
			return MailReadResult{}, err
		}
		var text string
		truncated := false
		if msg.BodyPart != nil {
			rc, err := sess.StreamPart(ctx, msg.UID, msg.BodyPart.Part, maxMailBody+1)
			if err != nil {
				return MailReadResult{}, err
			}
			decoded := decodeCharsetReader(msg.BodyPart.Charset, decodeTransferReader(msg.BodyPart.Encoding, rc))
			raw, readErr := io.ReadAll(io.LimitReader(decoded, maxMailBody+1))
			_ = rc.Close()
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				if ctx.Err() != nil {
					return MailReadResult{}, core.NewFailure(core.ErrInterrupted)
				}
				return MailReadResult{}, core.NewFailure(core.ErrNetwork)
			}
			if len(raw) > maxMailBody {
				truncated = true
				raw = raw[:maxMailBody]
			}
			source := string(raw)
			var visible string
			if msg.BodyPart.HTML {
				visible = PlainTextHTML(source, maxMailBody)
			} else {
				visible = CleanText(source, maxMailBody)
			}
			runes := []rune(visible)
			if len(runes) > 30000 {
				truncated = true
				text = string(runes[:30000])
			} else {
				text = visible
			}
		}
		return MailReadResult{
			MailSummary: toMailSummary(*msg, id),
			Folder:      folder,
			Body:        text,
			Truncated:   truncated,
		}, nil
	})
	if err != nil {
		return res, "", err
	}
	bodyText := res.Body
	if bodyText == "" {
		bodyText = "无可显示的正文"
	}
	suffix := ""
	if res.Truncated {
		suffix = "\n[正文已截断]"
	}
	return res, fmt.Sprintf("%s\n\n%s%s", formatMailLine(res.MailSummary), bodyText, suffix), nil
}

// MailDownloadResult is the output of download_sjtu_mail_attachment.
type MailDownloadResult struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	Name  string `json:"name"`
	Part  string `json:"part"`
}

func localAttachmentFilename(filename string) string {
	runes := []rune(filename)
	if len(runes) > 70 {
		runes = runes[len(runes)-70:]
	}
	safe := string(runes)
	for len([]byte(safe)) > 224 {
		rs := []rune(safe)
		safe = string(rs[1:])
	}
	suffix := ""
	if dangerousExtRe.MatchString(safe) {
		suffix = ".download"
	}
	idBytes := make([]byte, 4)
	_, _ = rand.Read(idBytes)
	return hex.EncodeToString(idBytes) + "-" + safe + suffix
}

// DownloadMailAttachment streams an explicitly requested attachment part to ~/.sjtu-mcp/downloads/
// without overwriting existing files and verifying login consistency before publishing.
func (c *Client) DownloadMailAttachment(ctx context.Context, id, folder, part string) (MailDownloadResult, string, error) {
	folder, err := validateMailFolder(folder)
	if err != nil {
		return MailDownloadResult{}, "", err
	}
	if !mailIDPattern.MatchString(id) || !mailPartPattern.MatchString(part) {
		return MailDownloadResult{}, "", core.NewFailure(core.ErrUsage)
	}
	var pendingTmp string
	defer func() {
		if pendingTmp != "" {
			_ = os.Remove(pendingTmp)
		}
	}()

	res, err := core.WithCredential(ctx, c.Store, core.ServiceMail, core.ValidateMail, func(cred core.MailCredential, loginID string) (MailDownloadResult, error) {
		sess, cancel, err := c.dialMail(ctx, cred, 120*time.Second)
		if err != nil {
			return MailDownloadResult{}, err
		}
		defer cancel()
		defer sess.Close()
		msg, err := findValidatedMessage(ctx, sess, loginID, folder, id)
		if err != nil {
			return MailDownloadResult{}, err
		}
		var targetAtt *MailAttachment
		for i := range msg.Attachments {
			if msg.Attachments[i].Part == part {
				targetAtt = &msg.Attachments[i]
				break
			}
		}
		if targetAtt == nil {
			return MailDownloadResult{}, core.NewFailure(core.ErrAttachment)
		}
		dir, err := c.Store.DownloadDir()
		if err != nil {
			return MailDownloadResult{}, err
		}
		rc, err := sess.StreamPart(ctx, msg.UID, targetAtt.Part, maxMailAttach+1)
		if err != nil {
			return MailDownloadResult{}, err
		}
		defer rc.Close()

		var reader io.Reader = rc
		if meta, ok := msg.PartMeta[targetAtt.Part]; ok {
			reader = decodeTransferReader(meta.Encoding, rc)
		}

		tmpID := make([]byte, 8)
		_, _ = rand.Read(tmpID)
		tmpPath := filepath.Join(dir, "."+hex.EncodeToString(tmpID)+".part")
		f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return MailDownloadResult{}, core.NewFailure(core.ErrDownload)
		}
		pendingTmp = tmpPath

		buf := make([]byte, 32*1024)
		var written int64
		for {
			if ctx.Err() != nil {
				_ = f.Close()
				return MailDownloadResult{}, core.NewFailure(core.ErrInterrupted)
			}
			n, rErr := reader.Read(buf)
			if n > 0 {
				written += int64(n)
				if written > maxMailAttach {
					_ = f.Close()
					return MailDownloadResult{}, core.NewFailure(core.ErrTooLarge)
				}
				if _, wErr := f.Write(buf[:n]); wErr != nil {
					_ = f.Close()
					return MailDownloadResult{}, core.NewFailure(core.ErrDownload)
				}
			}
			if errors.Is(rErr, io.EOF) {
				break
			}
			if rErr != nil {
				_ = f.Close()
				if ctx.Err() != nil {
					return MailDownloadResult{}, core.NewFailure(core.ErrInterrupted)
				}
				return MailDownloadResult{}, core.NewFailure(core.ErrDownload)
			}
		}
		if err := f.Close(); err != nil {
			return MailDownloadResult{}, core.NewFailure(core.ErrDownload)
		}
		targetPath := filepath.Join(dir, localAttachmentFilename(targetAtt.Name))
		return MailDownloadResult{
			Path:  targetPath,
			Bytes: written,
			Name:  targetAtt.Name,
			Part:  targetAtt.Part,
		}, nil
	})
	if err != nil {
		return MailDownloadResult{}, "", err
	}
	if pendingTmp == "" {
		return MailDownloadResult{}, "", core.NewFailure(core.ErrDownload)
	}
	if ctx.Err() != nil {
		return MailDownloadResult{}, "", core.NewFailure(core.ErrInterrupted)
	}
	// Publish atomically via hardlink so an existing file is never overwritten.
	if err := os.Link(pendingTmp, res.Path); err != nil {
		return MailDownloadResult{}, "", core.NewFailure(core.ErrDownload)
	}
	return res, fmt.Sprintf("已下载  %s（%d 字节）", res.Path, res.Bytes), nil
}

// Helper for mock/test streams using bytes.NewReader.
var _ = bytes.NewReader
