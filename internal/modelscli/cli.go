// Package modelscli implements `chatgo models sync|status|list`.
package modelscli

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"chatgo/internal/modelcatalog"
)

func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	switch args[0] {
	case "sync":
		url := modelcatalog.DefaultURL
		if len(args) > 1 {
			url = args[1]
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cache, err := modelcatalog.Fetch(ctx, url, &http.Client{Timeout: 45 * time.Second})
		if err != nil {
			return err
		}
		if err := modelcatalog.Save(cache); err != nil {
			return err
		}
		fmt.Printf("已同步 %d 个模型能力记录（%s）\n", len(cache.Models), cache.Source)
		return nil
	case "status":
		c, err := modelcatalog.Load()
		if err != nil {
			return err
		}
		if len(c.Models) == 0 {
			fmt.Println("尚未同步模型目录；运行 chatgo models sync")
			return nil
		}
		fmt.Printf("模型数：%d\n同步时间：%s\n来源：%s\n", len(c.Models), c.FetchedAt.Format("2006-01-02 15:04:05"), c.Source)
		return nil
	case "list":
		c, err := modelcatalog.Load()
		if err != nil {
			return err
		}
		filter := ""
		if len(args) > 1 {
			filter = strings.ToLower(args[1])
		}
		for _, e := range c.Models {
			line := e.Provider + " / " + e.Model
			if filter != "" && !strings.Contains(strings.ToLower(line), filter) {
				continue
			}
			fmt.Printf("%-40s ctx=%d in=%.2f out=%.2f vision=%v reasoning=%v\n", line, e.ContextWindow, e.InputPrice, e.OutputPrice, e.Vision != nil && *e.Vision, e.Reasoning)
		}
		return nil
	default:
		return usage()
	}
}

func usage() error {
	return fmt.Errorf("用法: chatgo models <sync [url] | status | list [过滤词]>")
}
