package account

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// documentExtension recognizes common document containers without extracting
// their contents. This format check cannot establish that a document is safe.
func DocumentExtension(src io.ReaderAt, size int64) string {
	var header [5]byte
	if _, err := src.ReadAt(header[:], 0); err != nil {
		return ""
	}
	if string(header[:]) == "%PDF-" {
		return ".pdf"
	}
	if string(header[:4]) != "PK\x03\x04" {
		return ""
	}
	doc, err := zip.NewReader(src, size)
	if err != nil {
		return ""
	}
	contentTypes := false
	ext := ""
	for _, f := range doc.File {
		name := strings.ToLower(strings.ReplaceAll(f.Name, `\`, "/"))
		if strings.HasSuffix(name, "vbaproject.bin") {
			return ""
		}
		var kind string
		switch name {
		case "[content_types].xml":
			contentTypes = true
		case "word/document.xml":
			kind = ".docx"
		case "ppt/presentation.xml":
			kind = ".pptx"
		case "xl/workbook.xml":
			kind = ".xlsx"
		}
		if kind != "" {
			if ext != "" {
				return ""
			}
			ext = kind
		}
	}
	if !contentTypes {
		return ""
	}
	return ext
}

// Save to the application's default download directory.
func (c *Session) SaveDownload(ctx context.Context, name string, data []byte) (string, error) {
	dir, err := c.Store.DownloadDir()
	if err != nil {
		return "", err
	}
	return SaveDownloadIn(ctx, dir, name, data)
}

// Publish a complete file in the chosen directory without replacing an existing one.
func SaveDownloadIn(ctx context.Context, dir, name string, data []byte) (string, error) {
	if filepath.Base(name) != name || !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:") || len(data) == 0 {
		return "", core.NewFailure(core.ErrDownload)
	}
	if ctx.Err() != nil {
		return "", core.NewFailure(core.ErrInterrupted)
	}
	pending, err := os.CreateTemp(dir, ".download-*.part")
	if err != nil {
		return "", core.NewFailure(core.ErrDownload)
	}
	defer os.Remove(pending.Name())
	_, writeErr := pending.Write(data)
	closeErr := pending.Close()
	if writeErr != nil || closeErr != nil {
		return "", core.NewFailure(core.ErrDownload)
	}
	if ctx.Err() != nil {
		return "", core.NewFailure(core.ErrInterrupted)
	}
	path := filepath.Join(dir, name)
	if err := os.Link(pending.Name(), path); err != nil {
		if os.IsExist(err) {
			return "", &core.Failure{Code: core.ErrDownload, Message: "目标文件已存在，请换一个文件名。原文件已保留。"}
		}
		return "", core.NewFailure(core.ErrDownload)
	}
	return path, nil
}

var dangerousExtRe = regexp.MustCompile(`(?i)\.(?:exe|com|bat|cmd|ps1|scr|msi|vbs|js|jar|lnk|url|desktop|command|hta|reg|scf|sh|app)$`)

func SanitizeAttachmentName(raw, fallback string) string {
	// Take basename across both Unix and Windows separators.
	idx := strings.LastIndexAny(raw, `/\`)
	if idx >= 0 {
		raw = raw[idx+1:]
	}
	cleaned := norm.NFC.String(shared.CleanText(raw, 180))
	var b strings.Builder
	for _, r := range cleaned {
		switch r {
		case '<', '>', ':', '"', '|', '?', '*':
			b.WriteByte('_')
		default:
			if unicode.IsControl(r) || shared.IsBidiControl(r) {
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

// SavedFile describes a completed file published to disk.
type SavedFile struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (cr ctxReader) Read(p []byte) (int, error) {
	if err := cr.ctx.Err(); err != nil {
		return 0, err
	}
	return cr.r.Read(p)
}

// SaveStream streams r to a temporary file inside dir and links it to name
// without replacing an existing file. maxBytes <= 0 disables the size cap.
func SaveStream(ctx context.Context, dir, name string, r io.Reader, expectedSize, maxBytes int64) (*SavedFile, error) {
	if filepath.Base(name) != name || !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:") || r == nil {
		return nil, core.NewFailure(core.ErrDownload)
	}
	if maxBytes > 0 && expectedSize > maxBytes {
		return nil, core.NewFailure(core.ErrTooLarge)
	}
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	f, err := os.CreateTemp(dir, ".transfer-*.part")
	if err != nil {
		return nil, core.NewFailure(core.ErrDownload)
	}
	defer os.Remove(f.Name())
	src := io.Reader(ctxReader{ctx: ctx, r: r})
	if maxBytes > 0 {
		src = io.LimitReader(src, maxBytes+1)
	}
	n, copyErr := io.Copy(f, src)
	closeErr := f.Close()
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	if copyErr != nil || closeErr != nil {
		return nil, core.NewFailure(core.ErrDownload)
	}
	if maxBytes > 0 && n > maxBytes {
		return nil, core.NewFailure(core.ErrTooLarge)
	}
	if expectedSize >= 0 && n != expectedSize {
		return nil, core.NewFailure(core.ErrDownload)
	}
	path := filepath.Join(dir, name)
	if err := os.Link(f.Name(), path); err != nil {
		if os.IsExist(err) {
			return nil, &core.Failure{Code: core.ErrDownload, Message: "目标文件已存在，请换一个文件名。原文件已保留。"}
		}
		return nil, core.NewFailure(core.ErrDownload)
	}
	return &SavedFile{Path: path, Bytes: n}, nil
}

// SafeAttachmentBase bounds a sanitized filename and appends a neutral suffix
// to executable-like extensions so it stays safe to save locally.
func SafeAttachmentBase(filename string) string {
	runes := []rune(filename)
	if len(runes) > 70 {
		runes = runes[len(runes)-70:]
	}
	safe := string(runes)
	for len([]byte(safe)) > 224 {
		rs := []rune(safe)
		safe = string(rs[1:])
	}
	if dangerousExtRe.MatchString(safe) {
		return safe + ".download"
	}
	return safe
}

func LocalAttachmentFilename(filename string) string {
	idBytes := make([]byte, 4)
	_, _ = rand.Read(idBytes)
	return hex.EncodeToString(idBytes) + "-" + SafeAttachmentBase(filename)
}
