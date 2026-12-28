package ui

import "golang.org/x/sys/unix"

func renameTreeEntry(src, dst string) error {
	return unix.RenamexNp(src, dst, unix.RENAME_EXCL)
}
