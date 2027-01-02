package account

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// UploadChunk is the streaming chunk size used to hash and upload files.
const UploadChunk = 4 << 20

// Upload holds metadata and per-chunk SHA-256 digests for an opened local regular file.
type Upload struct {
	Path    string              `json:"path"`
	Size    int64               `json:"size"`
	Digest  string              `json:"sha256"`
	ModTime time.Time           `json:"-"`
	Chunks  [][sha256.Size]byte `json:"-"`
	File    *os.File            `json:"-"`
}

// OpenUpload opens a local absolute regular file (rejecting symlinks and non-regular
// files) and streams it in UploadChunk pieces to compute per-chunk and whole-file
// SHA-256 digests. When maxBytes <= 0, the file size is not capped.
func OpenUpload(path string, maxBytes int64) (*Upload, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(filepath.VolumeName(path)), "//") {
		return nil, &core.Failure{Code: core.ErrUsage, Message: "请提供本机普通文件的绝对路径。"}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, &core.Failure{Code: core.ErrUsage, Message: "无法打开指定的本机文件，请确认它是存在的普通文件。"}
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		return nil, core.NewFailure(core.ErrTooLarge)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, &core.Failure{Code: core.ErrUsage, Message: "无法打开指定的本机文件，请检查读取权限。"}
	}
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) || current.Size() != info.Size() {
		_ = f.Close()
		return nil, core.NewFailure(core.ErrChanged)
	}
	h := sha256.New()
	upload := &Upload{
		Path:    path,
		Size:    info.Size(),
		ModTime: info.ModTime(),
		File:    f,
	}
	if info.Size() > 0 {
		buf := make([]byte, min(int64(UploadChunk), info.Size()))
		for remaining := info.Size(); remaining > 0; {
			n, readErr := io.ReadFull(f, buf[:min(int64(len(buf)), remaining)])
			if readErr != nil {
				_ = f.Close()
				return nil, &core.Failure{Code: core.ErrUsage, Message: "读取本机文件失败，请确认文件未被移动或修改。"}
			}
			h.Write(buf[:n])
			upload.Chunks = append(upload.Chunks, sha256.Sum256(buf[:n]))
			remaining -= int64(n)
		}
	}
	upload.Digest = fmt.Sprintf("%x", h.Sum(nil))
	return upload, nil
}
