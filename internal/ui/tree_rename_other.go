//go:build !darwin && !linux && !windows

package ui

import "os"

func renameTreeEntry(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return os.ErrExist
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(src, dst)
}
