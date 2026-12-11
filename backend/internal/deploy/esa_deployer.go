package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"gridea-pro/backend/internal/domain"
)

// 阿里云 ESA「函数和 Pages」发布流程（与官方 esa-cli 一致，调用的都是公开 OpenAPI）：
//  1. 项目不存在就创建；
//  2. 创建一个代码版本，拿到 OSS 临时上传凭证（约 5 分钟有效）；
//  3. 把整站打成 zip（静态资源放在 assets/ 下）上传到 OSS；
//  4. 等版本构建完成后发布到生产环境；
//  5. 清理旧版本——版本数有套餐上限，满了就再也发不出去；
//  6. 配置了自定义域名时一并绑定。
const (
	esaAPIVersion        = "2024-09-10"
	esaDomesticEndpoint  = "esa.cn-hangzhou.aliyuncs.com"
	esaInternationalHost = "esa.ap-southeast-1.aliyuncs.com"
	// esaKeepVersions 除正在使用的版本外，再保留几个最近的版本供控制台回滚。
	esaKeepVersions = 2
	// esaStaleInitAge 超过这个时长仍停在 init 的版本，视为之前上传失败留下的，发布前回收。
	esaStaleInitAge = 30 * time.Minute
)

// ESAProvider 发布到阿里云 ESA Pages。
type ESAProvider struct {
	client    *http.Client // 接口调用
	upload    *http.Client // 上传 zip，不设整体超时
	endpoints []string     // 依次尝试的接口地址：国内站、国际站
	scheme    string       // 测试时指向本地服务
	now       func() time.Time
	pollEvery time.Duration
}

// NewESAProvider 创建 ESAProvider，proxyURL 为空则不使用代理。
func NewESAProvider(proxyURL string) *ESAProvider {
	return &ESAProvider{
		client:    newProxyHTTPClient(proxyURL, 60*time.Second),
		upload:    newProxyHTTPClient(proxyURL, 0),
		endpoints: []string{esaDomesticEndpoint, esaInternationalHost},
		now:       time.Now,
		pollEvery: 2 * time.Second,
	}
}

type esaConfig struct {
	name   string
	cname  string
	client *aliyunClient
}

func (p *ESAProvider) configFrom(setting *domain.Setting) (esaConfig, error) {
	id := strings.TrimSpace(setting.AccessKeyID())
	secret := strings.TrimSpace(setting.AccessKeySecret())
	if id == "" || secret == "" {
		return esaConfig{}, errors.New("未填写阿里云 AccessKey ID 或 AccessKey Secret")
	}
	name := strings.TrimSpace(setting.Repository())
	if name == "" {
		return esaConfig{}, errProjectNameMissing
	}
	if !validProjectName(name) {
		return esaConfig{}, errProjectNameInvalid
	}
	return esaConfig{
		name:  name,
		cname: normalizeHostname(setting.CNAME()),
		client: &aliyunClient{
			http:         p.client,
			accessKeyID:  id,
			accessSecret: secret,
			version:      esaAPIVersion,
			scheme:       p.scheme,
		},
	}, nil
}

// resolveEndpoint 找到这组 AccessKey 所在站点（国内站 / 国际站）的接口地址，并确认已开通 ESA。
func (p *ESAProvider) resolveEndpoint(ctx context.Context, cfg esaConfig) (string, error) {
	var firstErr error
	for _, ep := range p.endpoints {
		err := cfg.client.call(ctx, ep, "GetErService", nil, nil)
		if err == nil {
			return ep, nil
		}
		var ae *aliyunError
		if errors.As(err, &ae) && strings.Contains(ae.Code, "NotOpen") {
			return "", errors.New("这个阿里云账号还没有开通 ESA 的「函数和 Pages」，请在 ESA 控制台开通后重试")
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return "", explainAliyunAuthError(firstErr)
}

func explainAliyunAuthError(err error) error {
	var ae *aliyunError
	if errors.As(err, &ae) {
		switch {
		case strings.Contains(ae.Code, "InvalidAccessKeyId"):
			return errors.New("阿里云 AccessKey ID 不存在或已停用")
		case strings.Contains(ae.Code, "SignatureDoesNotMatch") || strings.Contains(ae.Code, "IncompleteSignature"):
			return errors.New("阿里云 AccessKey Secret 不正确")
		case strings.Contains(ae.Code, "Forbidden") || strings.Contains(ae.Code, "NoPermission"):
			return fmt.Errorf("这组 AccessKey 没有 ESA 权限，请为对应的 RAM 用户授予 AliyunESAFullAccess（%s）", ae.Code)
		}
	}
	return fmt.Errorf("连接阿里云 ESA 失败: %w", err)
}

type esaRoutine struct {
	DefaultRelatedRecord string `json:"DefaultRelatedRecord"`
	Envs                 []struct {
		Env        string `json:"Env"`
		CodeDeploy struct {
			CodeVersions []struct {
				CodeVersion string `json:"CodeVersion"`
			} `json:"CodeVersions"`
		} `json:"CodeDeploy"`
	} `json:"Envs"`
}

// getRoutine 读取项目；不存在时返回 (nil, nil)。
func (p *ESAProvider) getRoutine(ctx context.Context, cfg esaConfig, ep string) (*esaRoutine, error) {
	var r esaRoutine
	err := cfg.client.call(ctx, ep, "GetRoutine", map[string]string{"Name": cfg.name}, &r)
	var ae *aliyunError
	if errors.As(err, &ae) && (strings.Contains(ae.Code, "NotExist") || strings.Contains(ae.Code, "NotFound")) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ensureRoutine 读取项目，不存在就创建。
func (p *ESAProvider) ensureRoutine(ctx context.Context, cfg esaConfig, ep string, logger LogFunc) (*esaRoutine, error) {
	r, err := p.getRoutine(ctx, cfg, ep)
	if err != nil {
		return nil, fmt.Errorf("读取 ESA 项目失败: %w", err)
	}
	if r != nil {
		return r, nil
	}
	logger(fmt.Sprintf("ESA 上还没有项目 %s，正在创建...", cfg.name))
	if err := cfg.client.call(ctx, ep, "CreateRoutine", map[string]string{
		"Name":        cfg.name,
		"Description": "Gridea Pro",
		"HasAssets":   "true",
	}, nil); err != nil {
		return nil, fmt.Errorf("创建 ESA 项目失败: %w", err)
	}
	r, err = p.getRoutine(ctx, cfg, ep)
	if err != nil || r == nil {
		return nil, fmt.Errorf("读取新建的 ESA 项目失败: %v", err)
	}
	return r, nil
}

// CheckConnection 校验 AccessKey 与开通状态。不创建任何东西。
//
// ESA 分配的默认域名（*.er.aliyun-esa.net）是调试域名，要带临时令牌才能打开，不能当站点网址；
// 读者能访问的只有自定义域名，所以这里只在配置了自定义域名时返回网址。
func (p *ESAProvider) CheckConnection(ctx context.Context, setting *domain.Setting) (ConnectionInfo, error) {
	cfg, err := p.configFrom(setting)
	if err != nil {
		return ConnectionInfo{}, err
	}
	ep, err := p.resolveEndpoint(ctx, cfg)
	if err != nil {
		return ConnectionInfo{}, err
	}
	if _, err := p.getRoutine(ctx, cfg, ep); err != nil {
		return ConnectionInfo{}, explainAliyunAuthError(err)
	}
	if cfg.cname == "" {
		return ConnectionInfo{}, nil
	}
	return ConnectionInfo{SiteURL: "https://" + cfg.cname}, nil
}

// previewURL 返回默认调试域名加临时令牌的预览链接（有时效，仅供发布者自己核对）；拿不到时返回空。
func (p *ESAProvider) previewURL(ctx context.Context, cfg esaConfig, ep string, routine *esaRoutine) string {
	if routine == nil || routine.DefaultRelatedRecord == "" {
		return ""
	}
	var tok struct {
		Token string `json:"Token"`
	}
	if err := cfg.client.call(ctx, ep, "GetRoutineAccessToken", map[string]string{"Name": cfg.name}, &tok); err != nil || tok.Token == "" {
		return ""
	}
	return "https://" + routine.DefaultRelatedRecord + "/?esa_er_token=" + url.QueryEscape(tok.Token)
}

// Deploy 实现 Provider 接口。
func (p *ESAProvider) Deploy(ctx context.Context, outputDir string, setting *domain.Setting, logger LogFunc) error {
	logger("🚀 开始准备阿里云 ESA 部署...")
	cfg, err := p.configFrom(setting)
	if err != nil {
		return err
	}
	ep, err := p.resolveEndpoint(ctx, cfg)
	if err != nil {
		return err
	}
	logger(fmt.Sprintf("ESA 项目名称: %s", cfg.name))

	routine, err := p.ensureRoutine(ctx, cfg, ep, logger)
	if err != nil {
		return err
	}
	// 先回收之前失败留下的版本，避免版本数已满导致这次创建失败
	p.cleanupVersions(ctx, cfg, ep, routine, "", logger)

	files, err := collectSiteFiles(outputDir)
	if err != nil {
		return fmt.Errorf("扫描文件失败: %w", err)
	}
	if len(files) == 0 {
		return errors.New("没有可发布的文件，请先生成站点")
	}
	logger(fmt.Sprintf("正在打包 %d 个文件...", len(files)))
	zipPath, zipSize, err := writeSiteZip(ctx, files, "assets/", zipNamesUTF8Flagged)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(zipPath) }()
	logger(fmt.Sprintf("压缩包大小: %s", formatBytes(zipSize)))

	// 创建版本并拿到上传凭证
	params := map[string]string{
		"Name":            cfg.name,
		"CodeDescription": "Gridea Pro " + p.now().Format("2006-01-02 15:04:05"),
	}
	if hasSiteFile(files, "404.html") {
		opts, _ := json.Marshal(map[string]string{"NotFoundStrategy": "404Page"})
		params["ConfOptions"] = string(opts)
	}
	var created struct {
		CodeVersion   string `json:"CodeVersion"`
		OssPostConfig struct {
			OSSAccessKeyID    string `json:"OSSAccessKeyId"`
			Signature         string `json:"Signature"`
			URL               string `json:"Url"`
			Key               string `json:"Key"`
			Policy            string `json:"Policy"`
			XOssSecurityToken string `json:"XOssSecurityToken"`
		} `json:"OssPostConfig"`
	}
	if err := cfg.client.call(ctx, ep, "CreateRoutineWithAssetsCodeVersion", params, &created); err != nil {
		var ae *aliyunError
		if errors.As(err, &ae) && strings.Contains(ae.Code, "ExceedQuota") {
			return fmt.Errorf("ESA 项目的版本数已达套餐上限，自动清理后仍无法创建新版本，请在 ESA 控制台删除不用的版本后重试（%s）", ae.Code)
		}
		return fmt.Errorf("创建 ESA 版本失败: %w", err)
	}
	oss := created.OssPostConfig
	if created.CodeVersion == "" || oss.URL == "" || oss.Policy == "" || oss.Signature == "" {
		return errors.New("ESA 没有返回完整的上传凭证，请重试")
	}
	version := created.CodeVersion

	// 之后任何一步失败都回收这个版本，否则它会一直占着版本配额
	published := false
	defer func() {
		if !published {
			delCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = cfg.client.call(delCtx, ep, "DeleteRoutineCodeVersion", map[string]string{"Name": cfg.name, "CodeVersion": version}, nil)
		}
	}()

	logger("正在上传压缩包...")
	if err := p.uploadToOSS(ctx, oss.URL, map[string]string{
		"OSSAccessKeyId":       oss.OSSAccessKeyID,
		"Signature":            oss.Signature,
		"policy":               oss.Policy,
		"key":                  oss.Key,
		"x-oss-security-token": oss.XOssSecurityToken,
	}, zipPath, zipSize); err != nil {
		return fmt.Errorf("上传压缩包失败: %w", err)
	}

	logger("正在等待 ESA 处理新版本...")
	if err := p.waitVersionReady(ctx, cfg, ep, version); err != nil {
		return err
	}

	logger("正在发布到生产环境...")
	versions, _ := json.Marshal([]map[string]any{{"CodeVersion": version, "Percentage": 100}})
	if err := cfg.client.call(ctx, ep, "CreateRoutineCodeDeployment", map[string]string{
		"Name":         cfg.name,
		"Env":          "production",
		"Strategy":     "percentage",
		"CodeVersions": string(versions),
	}, nil); err != nil {
		return fmt.Errorf("发布 ESA 版本失败: %w", err)
	}
	published = true

	if r, err := p.getRoutine(ctx, cfg, ep); err == nil && r != nil {
		routine = r
	}
	p.cleanupVersions(ctx, cfg, ep, routine, version, logger)
	if u := p.previewURL(ctx, cfg, ep, routine); u != "" {
		logger(fmt.Sprintf("预览链接（临时有效，仅供核对）: %s", u))
	}

	if cfg.cname != "" {
		if err := p.ensureCustomDomain(ctx, cfg, ep); err != nil {
			return fmt.Errorf("绑定自定义域名 %s 失败: %w", cfg.cname, err)
		}
		logger(fmt.Sprintf("网址: https://%s", cfg.cname))
	} else {
		logger("提示：ESA 分配的默认域名只能带临时令牌预览，读者无法访问；请在设置里填写已接入 ESA 的自定义域名")
	}

	logger("✅ 阿里云 ESA 部署成功！")
	return nil
}

// uploadToOSS 用 PostObject 表单上传 zip（凭证由 ESA 签发，只能写这一个对象）。
// 表单头尾在内存里拼好、中间直接流式读文件，这样能给出准确的 Content-Length（OSS 不接受分块上传的表单）。
func (p *ESAProvider) uploadToOSS(ctx context.Context, target string, fields map[string]string, zipPath string, zipSize int64) error {
	var head bytes.Buffer
	mw := multipart.NewWriter(&head)
	// OSS 要求 file 是表单最后一个字段
	for _, k := range []string{"OSSAccessKeyId", "Signature", "x-oss-security-token", "policy", "key"} {
		if fields[k] == "" {
			continue
		}
		if err := mw.WriteField(k, fields[k]); err != nil {
			return err
		}
	}
	if _, err := mw.CreateFormFile("file", "site.zip"); err != nil {
		return err
	}
	headBytes := append([]byte(nil), head.Bytes()...)
	head.Reset()
	if err := mw.Close(); err != nil {
		return err
	}
	tailBytes := append([]byte(nil), head.Bytes()...)

	buildReq := func() (*http.Request, error) {
		f, err := os.Open(zipPath)
		if err != nil {
			return nil, err
		}
		body := io.MultiReader(bytes.NewReader(headBytes), f, bytes.NewReader(tailBytes))
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, readCloser{body, f})
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		req.ContentLength = int64(len(headBytes)) + zipSize + int64(len(tailBytes))
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return req, nil
	}
	// 同一个对象键重复上传是覆盖写，可以安全重试；凭证约 5 分钟过期，最多试 2 次
	resp, err := DoHTTPWithRetry(ctx, p.upload, buildReq, HTTPRetryPolicy{MaxAttempts: 2}, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("OSS 返回 HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

// readCloser 让拼接后的请求体在发送结束时关闭底层文件。
type readCloser struct {
	io.Reader
	f *os.File
}

func (r readCloser) Close() error { return r.f.Close() }

// waitVersionReady 轮询版本状态直到 available；失败或超时返回错误。
func (p *ESAProvider) waitVersionReady(ctx context.Context, cfg esaConfig, ep, version string) error {
	deadline := p.now().Add(5 * time.Minute)
	for {
		var info struct {
			Status string `json:"Status"`
		}
		err := cfg.client.call(ctx, ep, "GetRoutineCodeVersionInfo", map[string]string{"Name": cfg.name, "CodeVersion": version}, &info)
		if err == nil {
			switch strings.ToLower(info.Status) {
			case "available":
				return nil
			case "init", "":
			default:
				return fmt.Errorf("ESA 处理新版本失败（状态 %s）", info.Status)
			}
		}
		if p.now().After(deadline) {
			return errors.New("等待 ESA 处理新版本超时（5 分钟），请稍后在 ESA 控制台查看")
		}
		if err := sleepCtx(ctx, p.pollEvery); err != nil {
			return err
		}
	}
}

// cleanupVersions 删除用不到的旧版本：保留各环境正在使用的版本、刚发布的版本，
// 以及最近 esaKeepVersions 个可回滚版本；停在 init 太久的版本（之前上传失败）一律删除。
// 清理失败不影响发布结果。
func (p *ESAProvider) cleanupVersions(ctx context.Context, cfg esaConfig, ep string, routine *esaRoutine, justPublished string, logger LogFunc) {
	var list struct {
		CodeVersions []struct {
			CodeVersion string `json:"CodeVersion"`
			Status      string `json:"Status"`
			CreateTime  string `json:"CreateTime"`
		} `json:"CodeVersions"`
	}
	if err := cfg.client.call(ctx, ep, "ListRoutineCodeVersions", map[string]string{
		"Name": cfg.name, "PageNumber": "1", "PageSize": "100",
	}, &list); err != nil {
		return
	}

	inUse := map[string]bool{justPublished: true}
	if routine != nil {
		for _, env := range routine.Envs {
			for _, v := range env.CodeDeploy.CodeVersions {
				inUse[v.CodeVersion] = true
			}
		}
	}

	versions := list.CodeVersions
	sort.Slice(versions, func(i, j int) bool { return versions[i].CreateTime > versions[j].CreateTime })
	kept := 0
	deleted := 0
	for _, v := range versions {
		if v.CodeVersion == "" || inUse[v.CodeVersion] {
			continue
		}
		if strings.EqualFold(v.Status, "init") {
			created, err := time.Parse(time.RFC3339, v.CreateTime)
			if err != nil || p.now().Sub(created) < esaStaleInitAge {
				continue // 可能是另一台电脑正在发布，不动
			}
		} else if kept < esaKeepVersions {
			kept++
			continue
		}
		if err := cfg.client.call(ctx, ep, "DeleteRoutineCodeVersion", map[string]string{
			"Name": cfg.name, "CodeVersion": v.CodeVersion,
		}, nil); err == nil {
			deleted++
		}
	}
	if deleted > 0 {
		logger(fmt.Sprintf("已清理 %d 个旧版本", deleted))
	}
}

// ensureCustomDomain 把自定义域名绑到项目。域名必须属于这个账号已接入 ESA 的站点。
func (p *ESAProvider) ensureCustomDomain(ctx context.Context, cfg esaConfig, ep string) error {
	var records struct {
		RelatedRecords []struct {
			RecordName string `json:"RecordName"`
		} `json:"RelatedRecords"`
	}
	if err := cfg.client.call(ctx, ep, "ListRoutineRelatedRecords", map[string]string{
		"Name": cfg.name, "PageNumber": "1", "PageSize": "100",
	}, &records); err == nil {
		for _, r := range records.RelatedRecords {
			if strings.EqualFold(r.RecordName, cfg.cname) {
				return nil
			}
		}
	}

	siteID, siteName, err := p.findSite(ctx, cfg, ep)
	if err != nil {
		return err
	}
	return cfg.client.call(ctx, ep, "CreateRoutineRelatedRecord", map[string]string{
		"Name":       cfg.name,
		"SiteId":     siteID,
		"SiteName":   siteName,
		"RecordName": cfg.cname,
	}, nil)
}

// findSite 从域名本身开始逐级向上找它所属的 ESA 站点，如 blog.example.com → example.com。
func (p *ESAProvider) findSite(ctx context.Context, cfg esaConfig, ep string) (string, string, error) {
	labels := strings.Split(cfg.cname, ".")
	for i := 0; i+1 < len(labels); i++ {
		candidate := strings.Join(labels[i:], ".")
		var res struct {
			Sites []struct {
				SiteID   json.Number `json:"SiteId"`
				SiteName string      `json:"SiteName"`
			} `json:"Sites"`
		}
		if err := cfg.client.call(ctx, ep, "ListSites", map[string]string{
			"SiteName": candidate, "SiteSearchType": "exact", "PageNumber": "1", "PageSize": "10",
		}, &res); err != nil {
			return "", "", fmt.Errorf("查询 ESA 站点失败: %w", err)
		}
		for _, s := range res.Sites {
			if strings.EqualFold(s.SiteName, candidate) {
				return s.SiteID.String(), s.SiteName, nil
			}
		}
	}
	return "", "", fmt.Errorf("没有在这个阿里云账号的 ESA 里找到 %s 所属的站点，请先在 ESA 控制台接入这个域名", cfg.cname)
}
