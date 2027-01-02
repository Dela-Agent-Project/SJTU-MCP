package account

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestOpenUploadSingleAndMultiChunk(t *testing.T) {
	dir := t.TempDir()

	// Empty file.
	emptyPath := filepath.Join(dir, "empty.bin")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	u, err := OpenUpload(emptyPath, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer u.File.Close()
	if u.Size != 0 || len(u.Chunks) != 0 || u.Digest != fmt.Sprintf("%x", sha256.Sum256(nil)) {
		t.Fatalf("unexpected empty upload: %+v", u)
	}

	// Multi-chunk file (> 4 MiB).
	data := bytes.Repeat([]byte("0123456789abcdef"), (UploadChunk+123)/16+1)[:UploadChunk+123]
	multiPath := filepath.Join(dir, "multi.bin")
	if err := os.WriteFile(multiPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	u2, err := OpenUpload(multiPath, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer u2.File.Close()
	if u2.Size != int64(len(data)) || len(u2.Chunks) != 2 {
		t.Fatalf("expected 2 chunks, got size=%d chunks=%d", u2.Size, len(u2.Chunks))
	}
	wantFull := fmt.Sprintf("%x", sha256.Sum256(data))
	if u2.Digest != wantFull {
		t.Fatalf("digest mismatch: got %s want %s", u2.Digest, wantFull)
	}
	if u2.Chunks[0] != sha256.Sum256(data[:UploadChunk]) || u2.Chunks[1] != sha256.Sum256(data[UploadChunk:]) {
		t.Fatal("chunk digest mismatch")
	}

	// maxBytes enforced when > 0.
	if _, err := OpenUpload(multiPath, 1024); !core.IsFailureCode(err, core.ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
}

func TestOpenUploadRejectsInvalidTargets(t *testing.T) {
	dir := t.TempDir()
	if _, err := OpenUpload("relative/path.txt", 0); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("relative path should fail, got %v", err)
	}
	if _, err := OpenUpload(dir, 0); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("directory should fail, got %v", err)
	}
	if _, err := OpenUpload(filepath.Join(dir, "missing.txt"), 0); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("missing file should fail, got %v", err)
	}
	if runtime.GOOS != "windows" {
		target := filepath.Join(dir, "real.txt")
		link := filepath.Join(dir, "link.txt")
		if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenUpload(link, 0); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("symlink should fail, got %v", err)
		}
	}
}
