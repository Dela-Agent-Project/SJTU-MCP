package share

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

type SharePurchaseQuery struct {
	ID             int  `json:"id" jsonschema:"用户选定的一份传承交大资料编号。"`
	ExpectedPoints *int `json:"expectedPoints,omitempty" jsonschema:"可选。传入时仅在实际标价相同时兑换，省略时按当前标价兑换。"`
}

type ShareDownloadQuery struct {
	ID     int    `json:"id" jsonschema:"已兑换或本人上传的一份传承交大资料编号。"`
	Output string `json:"output,omitempty" jsonschema:"本机保存目录或带原扩展名的完整文件路径。扩展名可查资料清单的 extension。可用 ~/，新目录建议以 / 结尾。留空使用 SJTU-MCP 下载目录。"`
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

// PurchaseShareMaterial spends points directly. The caller obtains consent
// before invoking the tool. Downloading the file is a separate operation.
func (c *Client) PurchaseShareMaterial(ctx context.Context, q SharePurchaseQuery) (*SharePurchase, string, error) {
	if q.ID <= 0 || q.ExpectedPoints != nil && *q.ExpectedPoints < 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	submitted := false
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*SharePurchase, error) {
		home, err := c.Store.DataHome()
		if err != nil {
			return nil, err
		}
		// Keep simultaneous clients from both purchasing an unowned item.
		lock := flock.New(filepath.Join(home, ".share-purchase.lock"))
		if ok, err := lock.TryLock(); err != nil || !ok {
			return nil, &core.Failure{Code: core.ErrBusy, Message: "已有资料正在兑换或无法取得兑换锁，本次未提交。"}
		}
		defer lock.Unlock()
		single := &Client{Session: account.Session{HTTP: &http.Client{Transport: sharePurchaseTransport(c.HTTPClient().Transport)}}}
		m, err := single.shareMaterialDetail(ctx, token, q.ID)
		if err != nil {
			return nil, err
		}
		if m.Purchased == nil || m.Mine == nil || m.Points == nil || *m.Points < 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		if *m.Purchased || *m.Mine {
			return &SharePurchase{ID: m.ID, Name: m.Name, AlreadyOwned: true}, nil
		}
		if q.ExpectedPoints != nil && *m.Points != *q.ExpectedPoints {
			return nil, &core.Failure{Code: core.ErrChanged, Message: "实际标价与指定积分不一致，未兑换。请刷新清单核对标价。"}
		}
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		submitted = true
		if err := single.shareGet(ctx, token, "material/purchase/"+strconv.Itoa(m.ID), nil, nil); err != nil {
			return nil, err
		}
		updated, err := c.shareMaterialDetail(ctx, token, m.ID)
		if err != nil || updated.Purchased == nil || !*updated.Purchased {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &SharePurchase{ID: m.ID, Name: m.Name, Points: *m.Points}, nil
	})
	if err != nil {
		if submitted {
			return nil, "", &core.Failure{Code: core.ErrResponse, Message: "无法确认本次兑换结果，可能已扣分。请核对资料的已兑换状态和积分记录，切勿自动重试。"}
		}
		return nil, "", err
	}
	if out.AlreadyOwned {
		return out, "该资料已兑换或由本人上传，本次未扣分。可以单独下载。", nil
	}
	return out, fmt.Sprintf("已兑换资料 #%d《%s》，标价 %d 积分。可以单独下载。", out.ID, out.Name, out.Points), nil
}

func (m *rawShareMaterial) downloadableExtension() string {
	ext := strings.ToLower(filepath.Ext(m.FileName))
	switch ext {
	case ".pdf", ".docx", ".pptx", ".xlsx", ".zip", ".rar", ".7z":
		return ext
	}
	return ""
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
	return account.DocumentExtension(bytes.NewReader(data), int64(len(data))) == ext
}

// A signed object URL is temporary. It never receives the SHARE Auth header,
// cookies or a Referer, and must not reach tool output, errors or the disk.
func (c *Client) fetchShareFile(ctx context.Context, token string, id int, size int64, ext string) ([]byte, error) {
	var link string
	if err := c.shareGet(ctx, token, "material/download/"+strconv.Itoa(id), nil, &link); err != nil {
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
	client.Transport = c.HTTPClient().Transport
	res, err := client.Do(req)
	if err != nil {
		return nil, core.NewFailure(core.ErrNetwork)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength >= 0 && res.ContentLength != size {
		return nil, core.NewFailure(core.ErrDownload)
	}
	body, err := core.ReadBodyLimit(res.Body, size, core.ErrInvalidData)
	if err != nil || int64(len(body)) != size || !shareFileMatches(ext, body) {
		return nil, &core.Failure{Code: core.ErrInvalidData, Message: "文件大小或格式与资料信息不符，未保存。"}
	}
	return body, nil
}

// A caller may choose a local directory or a filename. Never use a path
// supplied by the uploader as the destination.
func (c *Client) shareDestination(output string, id int, ext string) (dir, name string, err error) {
	name = account.LocalAttachmentFilename(fmt.Sprintf("share-%d%s", id, ext))
	if output == "" {
		dir, err = c.Store.DownloadDir()
		return dir, name, err
	}
	output = filepath.ToSlash(output)
	directory := strings.HasSuffix(output, "/")
	if output == "~" || strings.HasPrefix(output, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", core.NewFailure(core.ErrDownload)
		}
		output = filepath.Join(home, output[1:])
	}
	path, err := filepath.Abs(output)
	if err != nil || strings.HasPrefix(filepath.ToSlash(filepath.VolumeName(path)), "//") {
		return "", "", &core.Failure{Code: core.ErrUsage, Message: "请指定本机保存目录或文件路径。"}
	}
	dir = path
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return "", "", &core.Failure{Code: core.ErrDownload, Message: "目标文件已存在，请换一个文件名。原文件已保留。"}
	} else if os.IsNotExist(err) && filepath.Ext(path) != "" && !directory {
		if !strings.EqualFold(filepath.Ext(path), ext) {
			return "", "", &core.Failure{Code: core.ErrUsage, Message: "请使用资料原扩展名 " + ext + "，或指定目录并以 / 结尾。"}
		}
		dir, name = filepath.Dir(path), filepath.Base(path)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", &core.Failure{Code: core.ErrDownload, Message: "无法创建保存目录，请核对路径和写入权限。"}
	}
	return dir, name, nil
}

// DownloadShareMaterial only accepts items already owned by this account.
func (c *Client) DownloadShareMaterial(ctx context.Context, q ShareDownloadQuery) (*ShareDownload, string, error) {
	if q.ID <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	var dir, name string
	var out ShareDownload
	data, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) ([]byte, error) {
		m, err := c.shareMaterialDetail(ctx, token, q.ID)
		if err != nil {
			return nil, err
		}
		if !(m.Purchased != nil && *m.Purchased || m.Mine != nil && *m.Mine) {
			return nil, &core.Failure{Code: core.ErrDenied, Message: "该资料尚未兑换。下载不会自动兑换，请先征得用户同意并单独兑换。"}
		}
		if m.Size == nil || *m.Size <= 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		if *m.Size > 100<<20 {
			return nil, &core.Failure{Code: core.ErrTooLarge, Message: "该资料超过 100 MiB，请到原站处理。"}
		}
		ext := m.downloadableExtension()
		if ext == "" {
			return nil, &core.Failure{Code: core.ErrInvalidData, Message: "暂不支持该资料的文件格式，请到原站处理。"}
		}
		dir, name, err = c.shareDestination(q.Output, m.ID, ext)
		if err != nil {
			return nil, err
		}
		out = ShareDownload{ID: m.ID, Name: m.Name, Bytes: *m.Size}
		return c.fetchShareFile(ctx, token, m.ID, *m.Size, ext)
	})
	if err != nil {
		return nil, "", err
	}
	out.Path, err = account.SaveDownloadIn(ctx, dir, name, data)
	if err != nil {
		return nil, "", err
	}
	return &out, fmt.Sprintf("资料已保存到 %s（%d 字节）。本次未扣积分。", out.Path, out.Bytes), nil
}
