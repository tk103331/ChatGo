// Package backupcli implements `chatgo backup <export|import>`.
package backupcli

import (
	"fmt"
	"strings"
	"time"

	"chatgo/internal/backup"
)

// Run handles one `chatgo backup` invocation.
func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	switch args[0] {
	case "export":
		dir, err := backup.DefaultDir()
		if err != nil {
			return err
		}
		dest := ""
		if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
			dest = args[1]
		}
		if dest == "" {
			dest = fmt.Sprintf("chatgo-backup-%s.zip", time.Now().Format("20060102-150405"))
		}
		res, err := backup.Export(dir, dest)
		if err != nil {
			return err
		}
		fmt.Printf("已导出 %d 个文件到 %s\n", res.Exported, dest)
		return nil
	case "import":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo backup import <备份.zip> [--overwrite]")
		}
		overwrite := false
		for _, a := range args[2:] {
			if a == "--overwrite" || a == "-overwrite" {
				overwrite = true
			}
		}
		dir, err := backup.DefaultDir()
		if err != nil {
			return err
		}
		res, err := backup.Import(dir, args[1], overwrite)
		if err != nil {
			return err
		}
		fmt.Printf("已导入 %d 个文件，跳过 %d 个，备份旧文件 %d 个\n", res.Imported, res.Skipped, len(res.BackedUp))
		return nil
	default:
		return usage()
	}
}

func usage() error {
	return fmt.Errorf("用法: chatgo backup <export [zip路径] | import <备份.zip> [--overwrite]>")
}
