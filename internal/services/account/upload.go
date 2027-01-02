package account

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type Upload struct {
	Path    string              `json:"path"`
	Size    int64               `json:"size"`
	Digest  string              `json:"sha256"`
	ModTime time.Time           `json:"-"`
	Chunks  [][sha256.Size]byte `json:"-"`
	File    *os.File            `json:"-"`
}

const UploadChunk = 4 << 20

func OpenUpload(path string, maxBytes int64) (*Upload, error) {
	fail := core.NewFailure(core.ErrUsage)
	if !filepath.IsAbs(path) {
		return nil, fail
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, fail
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, fail
	}
	current, e := f.Stat()
	if e != nil || !os.SameFile(info, current) {
		f.Close()
		return nil, fail
	}
	h := sha256.New()
	upload := &Upload{Path: path, Size: info.Size(), ModTime: info.ModTime(), File: f}
	buf := make([]byte, min(UploadChunk, info.Size()))
	for remaining := info.Size(); remaining > 0; {
		n, e := io.ReadFull(f, buf[:min(int64(len(buf)), remaining)])
		if e != nil {
			f.Close()
			return nil, fail
		}
		h.Write(buf[:n])
		upload.Chunks = append(upload.Chunks, sha256.Sum256(buf[:n]))
		remaining -= int64(n)
	}
	upload.Digest = fmt.Sprintf("%x", h.Sum(nil))
	return upload, nil
}
