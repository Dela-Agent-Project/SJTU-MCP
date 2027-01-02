//go:build !darwin

package core

func installedVersion(target string) (string, string, error) { return installedFileVersion(target) }

func (s *Store) installBundle(source, target, version string) error {
	return s.installExecutable(source, target, version)
}
