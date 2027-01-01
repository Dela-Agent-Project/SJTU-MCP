package servicetest

import (
	"slices"
	"sync"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type fakeRing struct {
	mu sync.Mutex
	m  map[string][]byte
}

func NewKeyring() *fakeRing { return &fakeRing{m: map[string][]byte{}} }
func (f *fakeRing) Get(s, k string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.m[s+"\x00"+k]
	if !ok {
		return nil, core.ErrSecretMissing
	}
	return slices.Clone(v), nil
}
func (f *fakeRing) Set(s, k string, v []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[s+"\x00"+k] = slices.Clone(v)
	return nil
}
func (f *fakeRing) Delete(s, k string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, s+"\x00"+k)
	return nil
}
