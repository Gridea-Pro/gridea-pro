// pages-export 只生成本地部署目录，不读取发布凭证或连接云端。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"gridea-pro/backend/internal/deploy"
)

func main() {
	src := flag.String("source", "", "已渲染的站点")
	dst := flag.String("out", "", "新建的本地项目目录")
	target := flag.String("target", "", "cloudflare-pages、cloudflare-workers 或 edgeone")
	flag.Parse()
	if *src == "" || *dst == "" || *target == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := deploy.ExportPages(context.Background(), *src, *dst, *target); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
