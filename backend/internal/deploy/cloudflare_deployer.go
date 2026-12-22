package deploy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"gridea-pro/backend/internal/agentsearch"
	"gridea-pro/backend/internal/domain"

	"golang.org/x/sync/errgroup"
)

// Cloudflare 用 Workers 静态资源托管站点（Cloudflare 对新项目推荐它而不是 Pages）。
// 发布流程（官方 Direct Upload 接口）：
//  1. 提交全站清单（路径 → 内容哈希），Cloudflare 返回还缺哪些内容；
//  2. 只上传缺的内容，最后一批返回完成令牌；
//  3. 用完成令牌发布 Worker，启用 Agent 搜索时附带脚本；
//  4. 打开 workers.dev 默认网址；配置了自定义域名时一并绑定。
const cloudflareAPIBase = "https://api.cloudflare.com/client/v4"

// cloudflareMaxAssetSize 单个静态资源文件的上限（Cloudflare 平台限制 25 MiB）。
const cloudflareMaxAssetSize = 25 << 20

// cloudflareCompatibilityDate 发布 Worker 时声明的兼容日期；纯静态资源不受运行时行为变化影响，固定即可。
const cloudflareCompatibilityDate = "2026-01-01"

// CloudflareProvider 发布到 Cloudflare Workers 静态资源。
type CloudflareProvider struct {
	client  *http.Client // 普通接口调用
	upload  *http.Client // 上传文件内容，不设整体超时
	apiBase string
}

// NewCloudflareProvider 创建 CloudflareProvider，proxyURL 为空则不使用代理。
func NewCloudflareProvider(proxyURL string) *CloudflareProvider {
	return &CloudflareProvider{
		client:  newProxyHTTPClient(proxyURL, 60*time.Second),
		upload:  newProxyHTTPClient(proxyURL, 0),
		apiBase: cloudflareAPIBase,
	}
}

type cloudflareConfig struct {
	token     string
	accountID string
	name      string
	cname     string
}

func cloudflareConfigFrom(setting *domain.Setting) (cloudflareConfig, error) {
	cfg := cloudflareConfig{
		token:     strings.TrimSpace(setting.Token()),
		accountID: strings.TrimSpace(setting.AccountID()),
		name:      strings.TrimSpace(setting.Repository()),
		cname:     normalizeHostname(setting.CNAME()),
	}
	if cfg.token == "" {
		return cfg, errors.New("未填写 Cloudflare API 令牌")
	}
	if cfg.name == "" {
		return cfg, errProjectNameMissing
	}
	if !validProjectName(cfg.name) {
		return cfg, errProjectNameInvalid
	}
	return cfg, nil
}

// cloudflareEnvelope 是 Cloudflare v4 接口的统一响应外壳。
type cloudflareEnvelope struct {
	Success bool            `json:"success"`
	Result  json.RawMessage `json:"result"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// cloudflareError 携带 Cloudflare 返回的错误码，便于识别「workers.dev 子域未开通」等可指引的情况。
type cloudflareError struct {
	Status int
	Codes  []int
	Msg    string
}

func (e *cloudflareError) Error() string {
	// 401 / 9109 / 10000：令牌无效、过期、授权被撤销，或手动令牌缺权限（10000 也用于 403）。
	// Workers 接口拒绝时是不带错误码的 403「No access to the specified resource」，
	// 常见于只有编辑权限却要新建 Worker（旧版授权、或令牌只授权了个别 Worker）。
	if e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden || e.hasCode(9109) || e.hasCode(10000) {
		return fmt.Sprintf("Cloudflare 授权已失效、令牌无效或权限不足，请在设置里重新授权，或检查 API 令牌（HTTP %d：%s）", e.Status, e.Msg)
	}
	if e.Msg == "" {
		return fmt.Sprintf("Cloudflare 接口返回 HTTP %d", e.Status)
	}
	return fmt.Sprintf("Cloudflare 接口返回 HTTP %d：%s", e.Status, e.Msg)
}

func (e *cloudflareError) hasCode(code int) bool {
	for _, c := range e.Codes {
		if c == code {
			return true
		}
	}
	return false
}

// call 发起一次 Cloudflare 接口调用并解出 result。body 为 nil 时不带请求体。
func (p *CloudflareProvider) call(ctx context.Context, method, apiPath, token string, body any, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	buildReq := func() (*http.Request, error) {
		var r io.Reader
		if payload != nil {
			r = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, p.apiBase+apiPath, r)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, nil
	}
	// 只对读取类请求重试；写请求失败直接报错，由用户重新发布（整个流程是幂等的）。
	policy := HTTPRetryPolicy{MaxAttempts: 1}
	if method == http.MethodGet {
		policy.MaxAttempts = 3
	}
	resp, err := DoHTTPWithRetry(ctx, p.client, buildReq, policy, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeCloudflare(resp, out)
}

func decodeCloudflare(resp *http.Response, out any) error {
	raw, _ := io.ReadAll(resp.Body)
	var env cloudflareEnvelope
	_ = json.Unmarshal(raw, &env)
	if resp.StatusCode >= 300 || (!env.Success && len(env.Errors) > 0) {
		ce := &cloudflareError{Status: resp.StatusCode}
		var msgs []string
		for _, e := range env.Errors {
			ce.Codes = append(ce.Codes, e.Code)
			msgs = append(msgs, fmt.Sprintf("%s (%d)", e.Message, e.Code))
		}
		ce.Msg = strings.Join(msgs, "; ")
		if ce.Msg == "" {
			ce.Msg = strings.TrimSpace(string(raw))
		}
		return ce
	}
	if out != nil && len(env.Result) > 0 {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

// resolveAccountID 账户 ID 留空时，从令牌可访问的账户里推导：只有一个就用它。
func (p *CloudflareProvider) resolveAccountID(ctx context.Context, cfg cloudflareConfig) (string, error) {
	if cfg.accountID != "" {
		return cfg.accountID, nil
	}
	var accounts []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := p.call(ctx, http.MethodGet, "/accounts?per_page=50", cfg.token, nil, &accounts); err != nil {
		return "", fmt.Errorf("读取 Cloudflare 账户失败: %w", err)
	}
	switch len(accounts) {
	case 0:
		return "", errors.New("这个 API 令牌没有可用的 Cloudflare 账户，请检查令牌的账户权限")
	case 1:
		return accounts[0].ID, nil
	default:
		names := make([]string, 0, len(accounts))
		for _, a := range accounts {
			names = append(names, fmt.Sprintf("%s（%s）", a.Name, a.ID))
		}
		return "", fmt.Errorf("这个 API 令牌能访问多个 Cloudflare 账户，请在设置里填写账户 ID：%s", strings.Join(names, "、"))
	}
}

// workersSubdomain 返回账户的 workers.dev 子域（如 alice → *.alice.workers.dev）。
func (p *CloudflareProvider) workersSubdomain(ctx context.Context, token, accountID string) (string, error) {
	var res struct {
		Subdomain string `json:"subdomain"`
	}
	err := p.call(ctx, http.MethodGet, "/accounts/"+accountID+"/workers/subdomain", token, nil, &res)
	var ce *cloudflareError
	if errors.As(err, &ce) && (ce.Status == http.StatusNotFound || ce.hasCode(10007)) {
		return "", errors.New("这个 Cloudflare 账户还没有开通 workers.dev 子域：请在 Cloudflare 控制台打开「Workers 和 Pages」页面一次，按提示设置子域后重试")
	}
	if err != nil {
		return "", err
	}
	if res.Subdomain == "" {
		return "", errors.New("这个 Cloudflare 账户还没有开通 workers.dev 子域：请在 Cloudflare 控制台打开「Workers 和 Pages」页面一次，按提示设置子域后重试")
	}
	return res.Subdomain, nil
}

// CheckConnection 校验令牌与账户，返回项目的默认网址。不创建、不修改任何东西。
func (p *CloudflareProvider) CheckConnection(ctx context.Context, setting *domain.Setting) (ConnectionInfo, error) {
	cfg, err := cloudflareConfigFrom(setting)
	if err != nil {
		return ConnectionInfo{}, err
	}
	accountID, err := p.resolveAccountID(ctx, cfg)
	if err != nil {
		return ConnectionInfo{}, err
	}
	sub, err := p.workersSubdomain(ctx, cfg.token, accountID)
	if err != nil {
		return ConnectionInfo{}, err
	}
	return ConnectionInfo{SiteURL: fmt.Sprintf("https://%s.%s.workers.dev", cfg.name, sub)}, nil
}

// cloudflareAsset 是清单里的一项。
type cloudflareAsset struct {
	file siteFile
	hash string
}

// cloudflareAssetHash 生成内容哈希：Cloudflare 要求 32 位十六进制，按官方示例取
// sha256(base64(内容) + 扩展名) 的前 32 位。扩展名参与哈希，使同内容不同类型的文件不会共用一份。
func cloudflareAssetHash(content []byte, rel string) string {
	h := sha256.New()
	h.Write([]byte(base64.StdEncoding.EncodeToString(content)))
	h.Write([]byte(strings.TrimPrefix(path.Ext(rel), ".")))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// Deploy 实现 Provider 接口。
func (p *CloudflareProvider) Deploy(ctx context.Context, outputDir string, setting *domain.Setting, logger LogFunc) error {
	logger("🚀 开始准备 Cloudflare 部署...")
	cfg, err := cloudflareConfigFrom(setting)
	if err != nil {
		return err
	}
	accountID, err := p.resolveAccountID(ctx, cfg)
	if err != nil {
		return err
	}
	logger(fmt.Sprintf("Cloudflare 项目名称: %s", cfg.name))

	files, err := collectSiteFiles(outputDir)
	if err != nil {
		return fmt.Errorf("扫描文件失败: %w", err)
	}
	if len(files) == 0 {
		return errors.New("没有可发布的文件，请先生成站点")
	}

	files, search, err := splitSearch(files)
	if err != nil {
		return err
	}
	logger(fmt.Sprintf("正在计算 %d 个文件的哈希值...", len(files)))
	assets := make([]cloudflareAsset, 0, len(files))
	manifest := make(map[string]map[string]any, len(files))
	for _, f := range files {
		if f.Size > cloudflareMaxAssetSize {
			return fmt.Errorf("文件 %s 有 %s，超过 Cloudflare 单文件 25 MB 的上限", f.Rel, formatBytes(f.Size))
		}
		content, err := os.ReadFile(f.Abs)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", f.Rel, err)
		}
		hash := cloudflareAssetHash(content, f.Rel)
		assets = append(assets, cloudflareAsset{file: f, hash: hash})
		manifest["/"+f.Rel] = map[string]any{"hash": hash, "size": f.Size}
	}

	// 1. 提交清单
	var session struct {
		JWT     string     `json:"jwt"`
		Buckets [][]string `json:"buckets"`
	}
	sessionPath := fmt.Sprintf("/accounts/%s/workers/scripts/%s/assets-upload-session", accountID, url.PathEscape(cfg.name))
	if err := p.call(ctx, http.MethodPost, sessionPath, cfg.token, map[string]any{"manifest": manifest}, &session); err != nil {
		return fmt.Errorf("提交文件清单失败: %w", err)
	}

	// 2. 只上传 Cloudflare 还没有的内容
	completionJWT := session.JWT
	if len(session.Buckets) == 0 {
		logger("所有文件已在 Cloudflare 上，无需上传。")
	} else {
		byHash := make(map[string]siteFile, len(assets))
		total := 0
		for _, a := range assets {
			byHash[a.hash] = a.file
		}
		for _, b := range session.Buckets {
			total += len(b)
		}
		logger(fmt.Sprintf("需要上传 %d / %d 个文件...", total, len(assets)))
		completionJWT, err = p.uploadBuckets(ctx, accountID, session.JWT, session.Buckets, byHash, logger)
		if err != nil {
			return err
		}
	}
	if completionJWT == "" {
		return errors.New("没有收到 Cloudflare 的上传完成凭证，请重试")
	}

	// 3. 发布静态资源和可选的检索函数
	logger("正在发布新版本...")
	assetConfig := map[string]any{"html_handling": "auto-trailing-slash"}
	if hasSiteFile(files, "404.html") {
		assetConfig["not_found_handling"] = "404-page"
	}
	if err := p.putWorker(ctx, accountID, cfg, completionJWT, assetConfig, search != nil); err != nil {
		return fmt.Errorf("发布失败: %w", err)
	}

	// 4. 默认网址与自定义域名
	sub, err := p.workersSubdomain(ctx, cfg.token, accountID)
	if err != nil {
		return err
	}
	enablePath := fmt.Sprintf("/accounts/%s/workers/scripts/%s/subdomain", accountID, url.PathEscape(cfg.name))
	if err := p.call(ctx, http.MethodPost, enablePath, cfg.token, map[string]any{"enabled": true, "previews_enabled": false}, nil); err != nil {
		return fmt.Errorf("开启 workers.dev 默认网址失败: %w", err)
	}
	logger(fmt.Sprintf("默认网址: https://%s.%s.workers.dev", cfg.name, sub))

	if cfg.cname != "" {
		if err := p.ensureCustomDomain(ctx, accountID, cfg); err != nil {
			return fmt.Errorf("绑定自定义域名 %s 失败: %w", cfg.cname, err)
		}
		logger(fmt.Sprintf("自定义域名: https://%s", cfg.cname))
	}

	logger("✅ Cloudflare 部署成功！")
	return nil
}

// uploadBuckets 按 Cloudflare 指定的分组上传内容，返回最后一批给出的完成令牌。
func (p *CloudflareProvider) uploadBuckets(ctx context.Context, accountID, uploadJWT string, buckets [][]string, byHash map[string]siteFile, logger LogFunc) (string, error) {
	jwts := make([]string, len(buckets))
	var eg errgroup.Group
	eg.SetLimit(3)
	for i, bucket := range buckets {
		eg.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			jwt, err := p.uploadBucket(ctx, accountID, uploadJWT, bucket, byHash)
			if err != nil {
				return fmt.Errorf("上传文件失败: %w", err)
			}
			jwts[i] = jwt
			logger(fmt.Sprintf("已上传第 %d / %d 批（%d 个文件）", i+1, len(buckets), len(bucket)))
			return nil
		})
	}
	if err := eg.Wait(); err != nil {
		return "", err
	}
	// 完成令牌只出现在全部内容到齐后的那次响应里；并发上传时不一定是最后一批，取任一非空值。
	for _, j := range jwts {
		if j != "" {
			return j, nil
		}
	}
	return "", nil
}

func (p *CloudflareProvider) uploadBucket(ctx context.Context, accountID, uploadJWT string, hashes []string, byHash map[string]siteFile) (string, error) {
	// 先在内存里组好请求体，重试时复用
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, h := range hashes {
		f, ok := byHash[h]
		if !ok {
			return "", fmt.Errorf("上传时 Cloudflare 要求了未知内容 %s", h)
		}
		content, err := os.ReadFile(f.Abs)
		if err != nil {
			return "", fmt.Errorf("读取 %s 失败: %w", f.Rel, err)
		}
		ct := mime.TypeByExtension(path.Ext(f.Rel))
		if ct == "" {
			ct = "application/octet-stream"
		}
		hdr := make(textproto.MIMEHeader)
		hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, h, h))
		hdr.Set("Content-Type", ct)
		part, err := mw.CreatePart(hdr)
		if err != nil {
			return "", err
		}
		if _, err := part.Write([]byte(base64.StdEncoding.EncodeToString(content))); err != nil {
			return "", err
		}
	}
	if err := mw.Close(); err != nil {
		return "", err
	}
	body := buf.Bytes()
	contentType := mw.FormDataContentType()

	buildReq := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			fmt.Sprintf("%s/accounts/%s/workers/assets/upload?base64=true", p.apiBase, accountID), bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+uploadJWT)
		req.Header.Set("Content-Type", contentType)
		return req, nil
	}
	// 按内容哈希上传是幂等的，可以安全重试
	resp, err := DoHTTPWithRetry(ctx, p.upload, buildReq, HTTPRetryPolicy{MaxAttempts: 3}, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var res struct {
		JWT string `json:"jwt"`
	}
	if err := decodeCloudflare(resp, &res); err != nil {
		return "", err
	}
	return res.JWT, nil
}

// putWorker 默认只发布静态资源，存在搜索函数时才启用 ASSETS 绑定。
func (p *CloudflareProvider) putWorker(ctx context.Context, accountID string, cfg cloudflareConfig, completionJWT string, assetConfig map[string]any, search bool) error {
	meta := map[string]any{
		"compatibility_date": cloudflareCompatibilityDate,
		"assets": map[string]any{
			"jwt":    completionJWT,
			"config": assetConfig,
		},
	}
	if search {
		assetConfig["run_worker_first"] = agentsearch.WorkerRoutes()
		meta["main_module"] = "worker.js"
		meta["bindings"] = []map[string]string{{"name": "ASSETS", "type": "assets"}}
	}
	metadata, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", `form-data; name="metadata"`)
	hdr.Set("Content-Type", "application/json")
	part, err := mw.CreatePart(hdr)
	if err != nil {
		return err
	}
	if _, err := part.Write(metadata); err != nil {
		return err
	}
	if search {
		hdr.Set("Content-Disposition", `form-data; name="worker.js"; filename="worker.js"`)
		hdr.Set("Content-Type", "application/javascript+module")
		script, err := mw.CreatePart(hdr)
		if err != nil {
			return err
		}
		if _, err = io.WriteString(script, agentsearch.Worker()); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut,
		fmt.Sprintf("%s/accounts/%s/workers/scripts/%s", p.apiBase, accountID, url.PathEscape(cfg.name)), &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeCloudflare(resp, nil)
}

// ensureCustomDomain 把自定义域名绑到这个 Worker。域名必须已托管在同一个 Cloudflare 账户下。
// 重复绑定同一域名是幂等的。
func (p *CloudflareProvider) ensureCustomDomain(ctx context.Context, accountID string, cfg cloudflareConfig) error {
	zoneID, err := p.findZone(ctx, accountID, cfg)
	if err != nil {
		return err
	}
	return p.call(ctx, http.MethodPut, "/accounts/"+accountID+"/workers/domains", cfg.token, map[string]any{
		"hostname":    cfg.cname,
		"service":     cfg.name,
		"environment": "production",
		"zone_id":     zoneID,
	}, nil)
}

// findZone 从域名本身开始逐级向上找它所在的 Cloudflare 站点（zone），如 blog.example.com → example.com。
func (p *CloudflareProvider) findZone(ctx context.Context, accountID string, cfg cloudflareConfig) (string, error) {
	labels := strings.Split(cfg.cname, ".")
	for i := 0; i+1 < len(labels); i++ {
		candidate := strings.Join(labels[i:], ".")
		var zones []struct {
			ID string `json:"id"`
		}
		q := url.Values{"name": {candidate}, "account.id": {accountID}}
		if err := p.call(ctx, http.MethodGet, "/zones?"+q.Encode(), cfg.token, nil, &zones); err != nil {
			return "", fmt.Errorf("查询域名所在站点失败（API 令牌需要「区域 · 读取」权限）: %w", err)
		}
		if len(zones) > 0 {
			return zones[0].ID, nil
		}
	}
	return "", fmt.Errorf("没有在这个 Cloudflare 账户里找到 %s 所在的域名，请先把域名添加到 Cloudflare", cfg.cname)
}

// normalizeHostname 把用户填的域名规整成纯主机名：去掉协议、路径、端口和首尾空白，转小写。
func normalizeHostname(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, ".")
}
