//go:build !darwin

package core

import "path/filepath"

func installedVersion(target string) (string, string, error) { return installedFileVersion(target) }

func isManagedInstalledPath(realBin, base, resolved string) bool {
	return resolved == filepath.Join(realBin, base)
}

func (s *Store) installBundle(source, target, version string, _ bool) error {
	return s.installExecutable(source, target, version)
}
