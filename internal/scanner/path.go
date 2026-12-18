package scanner

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrForbidden means the requested path may not be served.
var ErrForbidden = errors.New("path not allowed")

// Resolve maps a root-relative, slash-separated path to an absolute file path.
// root must be absolute with symlinks already resolved. The result is rejected
// if it leaves root (lexically or through a symlink), lies in an excluded
// directory or is not a regular file.
func Resolve(root, rel string) (string, error) {
	if rel == "" || strings.ContainsRune(rel, 0) {
		return "", ErrForbidden
	}
	local := filepath.FromSlash(rel)
	if filepath.IsAbs(local) {
		return "", ErrForbidden
	}
	full := filepath.Join(root, filepath.Clean(local))
	if !allowed(root, full) {
		return "", ErrForbidden
	}
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", err
	}
	if !allowed(root, real) {
		return "", ErrForbidden
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fs.ErrNotExist
	}
	return real, nil
}

func allowed(root, full string) bool {
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, dir := range parts[:len(parts)-1] {
		if IsExcludedDir(dir) {
			return false
		}
	}
	return true
}
