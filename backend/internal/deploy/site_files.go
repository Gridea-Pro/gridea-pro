package deploy

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// siteFile 是 output 目录里一个要发布的文件。
type siteFile struct {
	Rel  string // 以 / 分隔的相对路径，不带前导 /
	Abs  string
	Size int64
}

// collectSiteFiles 列出 output 目录里要发布的文件，跳过规则与其他发布方式一致：
// 不发 .git / .github 目录，不发 .DS_Store / .gitignore，也不发根目录的 CNAME。
func collectSiteFiles(outputDir string) ([]siteFile, error) {
	var files []siteFile
	err := filepath.Walk(outputDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		name := info.Name()
		if info.IsDir() {
			if name == ".git" || name == ".github" {
				return filepath.SkipDir
			}
			return nil
		}
		if name == ".DS_Store" || name == ".gitignore" {
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(outputDir, path)
		if err != nil {
			return err
		}
		// 根目录的 CNAME 只对 GitHub / Coding Pages 有意义；它们和本类平台同时发布时会改写这个文件，
		// 不跳过的话，有没有带上它取决于时机。
		if rel == cnameFile {
			return nil
		}
		files = append(files, siteFile{Rel: filepath.ToSlash(rel), Abs: path, Size: info.Size()})
		return nil
	})
	return files, err
}

// hasSiteFile 判断站点里是否有某个文件（用于决定 404 页的处理方式）。
func hasSiteFile(files []siteFile, rel string) bool {
	for _, f := range files {
		if f.Rel == rel {
			return true
		}
	}
	return false
}

// zipNameEncoding 决定 zip 条目是否带 UTF-8 文件名标记（通用标志位 bit 11）。
type zipNameEncoding int

const (
	// zipNamesUTF8Flagged 非 ASCII 文件名带 UTF-8 标记，这是 zip 规范的标准做法。
	zipNamesUTF8Flagged zipNameEncoding = iota
	// zipNamesRawUTF8 文件名仍是 UTF-8 字节，但不打标记。EdgeOne Pages 的解压
	// 会把带标记的非 ASCII 文件名解坏（文件在线上 404），不带标记时按原字节落盘才正确。
	zipNamesRawUTF8
)

// writeSiteZip 把站点文件打成 zip 写到临时文件，返回路径和大小；调用方负责删除。
// prefix 是 zip 内的目录前缀（如 ESA 要求静态资源放在 assets/ 下），可为空。
func writeSiteZip(ctx context.Context, files []siteFile, prefix string, names zipNameEncoding) (string, int64, error) {
	tmp, err := os.CreateTemp("", "gridea-site-*.zip")
	if err != nil {
		return "", 0, fmt.Errorf("创建临时压缩包失败: %w", err)
	}
	path := tmp.Name()
	fail := func(err error) (string, int64, error) {
		_ = tmp.Close()
		_ = os.Remove(path)
		return "", 0, err
	}

	zw := zip.NewWriter(tmp)
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		w, err := zw.CreateHeader(&zip.FileHeader{
			Name:     prefix + f.Rel,
			Method:   zip.Deflate,
			Modified: time.Now(),
			NonUTF8:  names == zipNamesRawUTF8,
		})
		if err != nil {
			return fail(fmt.Errorf("压缩 %s 失败: %w", f.Rel, err))
		}
		src, err := os.Open(f.Abs)
		if err != nil {
			return fail(fmt.Errorf("读取 %s 失败: %w", f.Rel, err))
		}
		_, err = io.Copy(w, src)
		_ = src.Close()
		if err != nil {
			return fail(fmt.Errorf("压缩 %s 失败: %w", f.Rel, err))
		}
	}
	if err := zw.Close(); err != nil {
		return fail(fmt.Errorf("写入压缩包失败: %w", err))
	}
	info, err := tmp.Stat()
	if err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(path)
		return "", 0, err
	}
	return path, info.Size(), nil
}

// newProxyHTTPClient 创建支持 HTTP / HTTPS / SOCKS 代理的 client。
// timeout 为 0 表示不设整体超时（大文件上传用），此时由调用方的 ctx 控制取消。
func newProxyHTTPClient(proxyURL string, timeout time.Duration) *http.Client {
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
	}
	if proxyURL != "" {
		if u, err := url.Parse(proxyURL); err == nil {
			switch strings.ToLower(u.Scheme) {
			case "socks4", "socks4a", "socks5", "socks":
				if dialer, err := proxy.FromURL(u, proxy.Direct); err == nil {
					transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
						return dialer.Dial(network, addr)
					}
				}
			default:
				transport.Proxy = http.ProxyURL(u)
			}
		}
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}

// formatBytes 把字节数格式化成日志里易读的形式。
func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// sleepCtx 等待 d，ctx 取消时提前返回 ctx.Err()。
func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// validProjectName 校验三家平台通用的项目名规则：小写字母、数字、连字符，
// 不以连字符开头或结尾。各平台实际上限不同，取最严的 2–40 位。
func validProjectName(name string) bool {
	if len(name) < 2 || len(name) > 40 {
		return false
	}
	if name[0] == '-' || name[len(name)-1] == '-' {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
