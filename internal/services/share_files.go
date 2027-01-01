package services

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type SharePurchaseQuery struct {
	ID             int  `json:"id" jsonschema:"用户选定的一份传承交大资料编号。"`
	ExpectedPoints *int `json:"expectedPoints" jsonschema:"清单中用户同意的准确标价，免费也须传 0。价格变化时停止。"`
}

type ShareDownloadQuery struct {
	ID int `json:"id" jsonschema:"已兑换或本人上传的一份传承交大资料编号。"`
}

type SharePurchase struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Points       int    `json:"points"`
	AlreadyOwned bool   `json:"alreadyOwned"`
}

type ShareDownload struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// Compare the exact item and login again after the user has seen the prompt.
// Never keep a token or a signed link in the confirmation data.
type shareFile struct {
	id, points int
	name, ext  string
	size       int64
	owned      bool
	login      string
}

func (c *Client) shareFileInfo(ctx context.Context, token, login string, id int) (shareFile, error) {
	var m struct {
		rawShareMaterial
		FileName string `json:"file_name"`
	}
	if err := c.shareGet(ctx, token, "material/get/"+strconv.Itoa(id), nil, &m); err != nil {
		return shareFile{}, err
	}
	if m.ID != id || CleanField(m.Name) == "" || m.Points == nil || *m.Points < 0 || m.Purchased == nil || m.Mine == nil || m.Size == nil || *m.Size <= 0 {
		return shareFile{}, core.NewFailure(core.ErrResponse)
	}
	if m.hidden() {
		return shareFile{}, &core.Failure{Code: core.ErrDenied, Message: "该资料已受到站点限制，操作已停止。"}
	}
	if *m.Size > 100<<20 {
		return shareFile{}, &core.Failure{Code: core.ErrTooLarge, Message: "该资料超过 100 MiB，请到原站处理。"}
	}
	ext := strings.ToLower(filepath.Ext(m.FileName))
	switch ext {
	case ".pdf", ".docx", ".pptx", ".xlsx", ".zip", ".rar", ".7z":
	default:
		return shareFile{}, &core.Failure{Code: core.ErrInvalidData, Message: "暂不支持该资料的文件格式，请到原站处理。"}
	}
	return shareFile{id: id, login: login, name: CleanField(m.Name), points: *m.Points, size: *m.Size, ext: ext, owned: *m.Purchased || *m.Mine}, nil
}

func (c *Client) inspectShareFile(ctx context.Context, id int) (shareFile, error) {
	if id <= 0 {
		return shareFile{}, core.NewFailure(core.ErrUsage)
	}
	return core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, login string) (shareFile, error) {
		return c.shareFileInfo(ctx, token, login, id)
	})
}

func (c *Client) recheckShareFile(ctx context.Context, token, login string, shown shareFile) error {
	if login != shown.login {
		return core.NewFailure(core.ErrChanged)
	}
	now, err := c.shareFileInfo(ctx, token, login, shown.id)
	if err != nil {
		return err
	}
	if now != shown {
		return &core.Failure{Code: core.ErrChanged, Message: "资料、价格或兑换状态已变化，已停止操作。请刷新清单后重新确认。"}
	}
	return nil
}

// SHARE uses GET for this state-changing operation. A fresh HTTP/1 connection
// avoids transparent replays on a reused connection. A previously initialized
// transport can advertise h2 through TLS even after its HTTP settings change.
func sharePurchaseTransport(transport http.RoundTripper) http.RoundTripper {
	if transport == nil {
		transport = http.DefaultTransport
	}
	tr, ok := transport.(*http.Transport)
	if !ok {
		return transport
	}
	once := tr.Clone()
	once.DisableKeepAlives = true
	once.Protocols = &http.Protocols{}
	once.Protocols.SetHTTP1(true)
	if once.TLSClientConfig != nil {
		once.TLSClientConfig.NextProtos = []string{"http/1.1"}
	}
	return once
}

// PurchaseShareMaterial never downloads. A new purchase requires a response
// from the interactive client, separate from the arguments sent by the model.
func (c *Client) PurchaseShareMaterial(ctx context.Context, q SharePurchaseQuery, confirm func(string) error) (*SharePurchase, string, error) {
	if q.ExpectedPoints == nil || *q.ExpectedPoints < 0 || confirm == nil {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	m, err := c.inspectShareFile(ctx, q.ID)
	if err != nil {
		return nil, "", err
	}
	if m.owned {
		return &SharePurchase{ID: m.id, Name: m.name, AlreadyOwned: true}, "该资料已兑换或由本人上传，本次未扣分。可以单独下载。", nil
	}
	if m.points != *q.ExpectedPoints {
		return nil, "", &core.Failure{Code: core.ErrChanged, Message: "实际标价与指定积分不一致，未兑换。请刷新清单后重新确认。"}
	}
	home, err := c.Store.DataHome()
	if err != nil {
		return nil, "", err
	}
	message := fmt.Sprintf("确认花费 %d 积分兑换传承交大资料 #%d《%s》？\n积分通常无法退回。本次只兑换。下载需另行确认，保存目录为 %s。", m.points, m.id, m.name, filepath.Join(home, "downloads"))
	if err := confirm(message); err != nil {
		return nil, "", err
	}
	// Separate MCP clients can operate on the same account. Serialize only
	// the final recheck and submission, never the wait for user input.
	lock := flock.New(filepath.Join(home, ".share-purchase.lock"))
	if ok, err := lock.TryLock(); err != nil || !ok {
		return nil, "", &core.Failure{Code: core.ErrBusy, Message: "无法取得兑换锁，未提交兑换。请先核对已有兑换记录。"}
	}
	defer lock.Unlock()
	submitted := false
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, login string) (*SharePurchase, error) {
		// Exercise the same transport with a read before submitting the purchase.
		single := &Client{HTTP: &http.Client{Transport: sharePurchaseTransport(c.httpClient().Transport)}}
		if err := single.recheckShareFile(ctx, token, login, m); err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		submitted = true
		if err := single.shareGet(ctx, token, "material/purchase/"+strconv.Itoa(m.id), nil, nil); err != nil {
			return nil, err
		}
		updated, err := c.shareFileInfo(ctx, token, login, m.id)
		if err != nil || !updated.owned || updated.points != m.points {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &SharePurchase{ID: m.id, Name: m.name, Points: m.points}, nil
	})
	if err != nil {
		if submitted {
			return nil, "", &core.Failure{Code: core.ErrResponse, Message: "无法确认本次兑换结果，可能已扣分。请核对资料的已兑换状态和积分记录，切勿自动重试。"}
		}
		return nil, "", err
	}
	return out, fmt.Sprintf("已确认兑换资料 #%d《%s》，标价 %d 积分。下载需另行确认。", m.id, m.name, m.points), nil
}

func shareFileMatches(ext string, data []byte) bool {
	switch ext {
	case ".zip":
		return bytes.HasPrefix(data, []byte("PK\x03\x04"))
	case ".rar":
		return bytes.HasPrefix(data, []byte("Rar!\x1a\x07"))
	case ".7z":
		return bytes.HasPrefix(data, []byte("7z\xbc\xaf\x27\x1c"))
	}
	return documentExtension(bytes.NewReader(data), int64(len(data))) == ext
}

// A signed object URL is temporary. It never receives the SHARE Auth header,
// cookies or a Referer, and must not reach tool output, errors or the disk.
func (c *Client) fetchShareFile(ctx context.Context, token string, m shareFile) ([]byte, error) {
	var link string
	if err := c.shareGet(ctx, token, "material/download/"+strconv.Itoa(m.id), nil, &link); err != nil {
		return nil, err
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "s3.jcloud.sjtu.edu.cn" || u.User != nil || u.Fragment != "" || u.Path == "" {
		return nil, core.NewFailure(core.ErrResponse)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	req.Header.Set("Accept-Encoding", "identity")
	client := core.NewManualHTTPClient()
	client.Transport = c.httpClient().Transport
	res, err := client.Do(req)
	if err != nil {
		return nil, core.NewFailure(core.ErrNetwork)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength >= 0 && res.ContentLength != m.size {
		return nil, core.NewFailure(core.ErrDownload)
	}
	body, err := core.ReadBodyLimit(res.Body, m.size, core.ErrInvalidData)
	if err != nil || int64(len(body)) != m.size || !shareFileMatches(m.ext, body) {
		return nil, &core.Failure{Code: core.ErrInvalidData, Message: "文件大小或格式与资料信息不符，未保存。"}
	}
	return body, nil
}

// DownloadShareMaterial only accepts items already owned by this account.
func (c *Client) DownloadShareMaterial(ctx context.Context, q ShareDownloadQuery, confirm func(string) error) (*ShareDownload, string, error) {
	if confirm == nil {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	m, err := c.inspectShareFile(ctx, q.ID)
	if err != nil {
		return nil, "", err
	}
	if !m.owned {
		return nil, "", &core.Failure{Code: core.ErrDenied, Message: "该资料尚未兑换。下载不会扣分或自动兑换，请先核对标价并单独确认兑换。"}
	}
	dir, err := c.Store.DownloadDir()
	if err != nil {
		return nil, "", err
	}
	name := localAttachmentFilename(fmt.Sprintf("share-%d%s", m.id, m.ext))
	path := filepath.Join(dir, name)
	if err := confirm(fmt.Sprintf("确认下载已拥有的传承交大资料 #%d《%s》？\n本次不扣积分。文件共 %d 字节，将明文保存到 %s。请注意同学上传文件的来源和使用权限。", m.id, m.name, m.size, path)); err != nil {
		return nil, "", err
	}
	data, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, login string) ([]byte, error) {
		if err := c.recheckShareFile(ctx, token, login, m); err != nil {
			return nil, err
		}
		return c.fetchShareFile(ctx, token, m)
	})
	if err != nil {
		return nil, "", err
	}
	saved, err := c.saveDownload(ctx, name, data)
	if err != nil {
		return nil, "", err
	}
	return &ShareDownload{ID: m.id, Name: m.name, Path: saved, Bytes: m.size}, fmt.Sprintf("资料已保存到 %s（%d 字节）。本次未扣积分。", saved, m.size), nil
}
