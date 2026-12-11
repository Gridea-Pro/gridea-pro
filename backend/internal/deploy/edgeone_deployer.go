package deploy

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"gridea-pro/backend/internal/domain"
)

// 腾讯 EdgeOne Pages「直接上传」发布流程。
//
// 注意：这里调用的 pages-api 接口没有写进腾讯云公开 API 文档，是官方 edgeone CLI 自己用的接口，
// 用 Pages 控制台生成的 API Token 鉴权。接口一旦变化，这里要跟着官方 CLI 改。
//  1. 按令牌找到所在站点（中国站 / 国际站）；
//  2. 项目不存在就创建（「直接上传」类型）；
//  3. 申请 COS 临时凭证，把整站 zip 传到平台指定的位置；
//  4. 创建生产部署并轮询到完成。
//
// 自定义域名需在 EdgeOne 控制台绑定，接口不提供。
var edgeoneAPIBases = []string{
	"https://pages-api.cloud.tencent.com/v1", // 中国站
	"https://pages-api.edgeone.ai/v1",        // 国际站
}

// edgeoneSource 写入部署记录的来源标签（平台要求小写字母、数字、连字符）。
const edgeoneSource = "gridea-pro"

// EdgeOne 项目的加速区域。只在创建项目时生效，之后要改需到控制台。
const (
	EdgeOneAreaOverseas = "overseas" // 全球（不含中国大陆），默认网址可直接访问，无需备案
	EdgeOneAreaGlobal   = "global"   // 全球（含中国大陆），需备案域名
	EdgeOneAreaMainland = "mainland" // 中国大陆，需备案域名
)

// EdgeOneProvider 发布到腾讯 EdgeOne Pages。
type EdgeOneProvider struct {
	client    *http.Client
	upload    *http.Client
	apiBases  []string
	cosHost   func(bucket, region string) string // 测试时指向本地服务
	now       func() time.Time
	pollEvery time.Duration
}

// NewEdgeOneProvider 创建 EdgeOneProvider，proxyURL 为空则不使用代理。
func NewEdgeOneProvider(proxyURL string) *EdgeOneProvider {
	return &EdgeOneProvider{
		client:   newProxyHTTPClient(proxyURL, 60*time.Second),
		upload:   newProxyHTTPClient(proxyURL, 0),
		apiBases: edgeoneAPIBases,
		cosHost: func(bucket, _ string) string {
			// 与官方 CLI 一致走 COS 全球加速域名，海外网络上传也快
			return "https://" + bucket + ".cos.accelerate.myqcloud.com"
		},
		now:       time.Now,
		pollEvery: 5 * time.Second,
	}
}

type edgeoneConfig struct {
	token string
	name  string
	area  string
}

func edgeoneConfigFrom(setting *domain.Setting) (edgeoneConfig, error) {
	cfg := edgeoneConfig{
		token: strings.TrimSpace(setting.Token()),
		name:  strings.TrimSpace(setting.Repository()),
		area:  strings.TrimSpace(setting.Get("area")),
	}
	if cfg.token == "" {
		return cfg, errors.New("未填写 EdgeOne Pages API 令牌")
	}
	if cfg.name == "" {
		return cfg, errProjectNameMissing
	}
	if !validProjectName(cfg.name) {
		return cfg, errProjectNameInvalid
	}
	switch cfg.area {
	case EdgeOneAreaOverseas, EdgeOneAreaGlobal, EdgeOneAreaMainland:
	default:
		cfg.area = EdgeOneAreaOverseas
	}
	return cfg, nil
}

// edgeoneAPIError 是 pages-api 返回的业务错误。
type edgeoneAPIError struct {
	Action  string
	Code    string
	Message string
}

func (e *edgeoneAPIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("EdgeOne 接口 %s 失败：%s", e.Action, e.Message)
	}
	return fmt.Sprintf("EdgeOne 接口 %s 失败：%s（%s）", e.Action, e.Message, e.Code)
}

// call 调用 pages-api。响应外壳为 {Code, Message, Data: {Response: {...}}}，out 解析 Response。
func (p *EdgeOneProvider) call(ctx context.Context, base, token, action string, params map[string]any, out any) error {
	body := map[string]any{"Action": action}
	for k, v := range params {
		body[k] = v
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	buildReq := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		return req, nil
	}
	attempts := 1
	if strings.HasPrefix(action, "Describe") {
		attempts = 3
	}
	resp, err := DoHTTPWithRetry(ctx, p.client, buildReq, HTTPRetryPolicy{MaxAttempts: attempts}, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return &edgeoneAPIError{Action: action, Message: fmt.Sprintf("HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(raw)))}
	}
	var env struct {
		Code    int    `json:"Code"`
		Message string `json:"Message"`
		Data    struct {
			Response json.RawMessage `json:"Response"`
		} `json:"Data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("解析 EdgeOne 接口 %s 的响应失败: %w", action, err)
	}
	var respErr struct {
		Error *struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
	}
	_ = json.Unmarshal(env.Data.Response, &respErr)
	if respErr.Error != nil {
		return &edgeoneAPIError{Action: action, Code: respErr.Error.Code, Message: respErr.Error.Message}
	}
	if env.Code != 0 {
		return &edgeoneAPIError{Action: action, Code: fmt.Sprint(env.Code), Message: env.Message}
	}
	if out != nil && len(env.Data.Response) > 0 {
		return json.Unmarshal(env.Data.Response, out)
	}
	return nil
}

// resolveBase 找到令牌所属站点的接口地址：令牌只在签发它的站点有效。
func (p *EdgeOneProvider) resolveBase(ctx context.Context, token string) (string, error) {
	var firstErr, netErr error
	for _, base := range p.apiBases {
		err := p.call(ctx, base, token, "DescribePagesProjects", map[string]any{"Offset": 0, "Limit": 1}, nil)
		if err == nil {
			return base, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		var apiErr *edgeoneAPIError
		if !errors.As(err, &apiErr) && netErr == nil {
			netErr = err
		}
	}
	// 有接口没连上时判断不了令牌真假（令牌只在其中一个站点有效），按网络问题报，不能让用户白白重新登录。
	if netErr != nil {
		return "", fmt.Errorf("连不上 EdgeOne Pages 接口，请检查网络后重试（%v）", netErr)
	}
	return "", fmt.Errorf("EdgeOne Pages 登录已失效或令牌无效，请在设置里重新登录授权，或在 EdgeOne Pages 控制台重新生成令牌（%v）", firstErr)
}

type edgeoneProject struct {
	ProjectID     string `json:"ProjectId"`
	Name          string `json:"Name"`
	Provider      string `json:"Provider"`
	Area          string `json:"Area"`
	IsTld         int    `json:"IsTld"`
	PresetDomain  string `json:"PresetDomain"`
	CustomDomains []struct {
		Domain string `json:"Domain"`
		Status string `json:"Status"`
	} `json:"CustomDomains"`
}

// edgeoneGitProjectError 同名项目是从 Git 仓库导入的，不能用直接上传的方式发布
type edgeoneGitProjectError struct{ name string }

func (e *edgeoneGitProjectError) Error() string {
	return fmt.Sprintf("EdgeOne 上已有同名项目 %s，但它是从 Git 仓库导入的，不能直接上传；请换一个项目名称", e.name)
}

// findProject 按名称查项目；不存在时返回 (nil, nil)。
func (p *EdgeOneProvider) findProject(ctx context.Context, base string, cfg edgeoneConfig) (*edgeoneProject, error) {
	var res struct {
		Projects []edgeoneProject `json:"Projects"`
	}
	err := p.call(ctx, base, cfg.token, "DescribePagesProjects", map[string]any{
		"Filters": []map[string]any{{"Name": "Name", "Values": []string{cfg.name}}},
		"Offset":  0, "Limit": 10, "OrderBy": "CreatedOn",
	}, &res)
	if err != nil {
		return nil, err
	}
	for i := range res.Projects {
		if res.Projects[i].Name == cfg.name {
			pr := &res.Projects[i]
			if pr.Provider != "" && pr.Provider != "Upload" {
				return nil, &edgeoneGitProjectError{name: cfg.name}
			}
			return pr, nil
		}
	}
	return nil, nil
}

// siteURL 返回项目对外可直接访问的网址：已生效的自定义域名优先；
// 中国站且加速区域含中国大陆的项目，平台默认域名要带临时令牌才能打开，不能当站点网址，返回空。
func (pr *edgeoneProject) siteURL(base string) string {
	for _, d := range pr.CustomDomains {
		if d.Status == "Pass" && d.Domain != "" {
			return "https://" + d.Domain
		}
	}
	if pr.PresetDomain == "" {
		return ""
	}
	if pr.IsTld == 1 || pr.Area == EdgeOneAreaOverseas || strings.Contains(base, "edgeone.ai") {
		return "https://" + pr.PresetDomain
	}
	return ""
}

// ensureProject 查找项目，不存在就创建（直接上传类型），并等到能查到为止。
func (p *EdgeOneProvider) ensureProject(ctx context.Context, base string, cfg edgeoneConfig, logger LogFunc) (*edgeoneProject, error) {
	pr, err := p.findProject(ctx, base, cfg)
	if err != nil {
		return nil, fmt.Errorf("读取 EdgeOne 项目失败: %w", err)
	}
	if pr != nil {
		return pr, nil
	}
	logger(fmt.Sprintf("EdgeOne 上还没有项目 %s，正在创建...", cfg.name))
	if err := p.call(ctx, base, cfg.token, "CreatePagesProject", map[string]any{
		"Name": cfg.name, "Provider": "Upload", "Channel": "Custom", "Area": cfg.area, "Source": edgeoneSource,
	}, nil); err != nil {
		return nil, fmt.Errorf("创建 EdgeOne 项目失败: %w", err)
	}
	// 新项目要稍等才能查到
	for i := 0; i < 5 && pr == nil; i++ {
		if err := sleepCtx(ctx, 2*time.Second); err != nil {
			return nil, err
		}
		if pr, err = p.findProject(ctx, base, cfg); err != nil {
			return nil, fmt.Errorf("读取新建的 EdgeOne 项目失败: %w", err)
		}
	}
	if pr == nil {
		return nil, errors.New("EdgeOne 项目已创建，但暂时查不到，请稍后重试")
	}
	return pr, nil
}

// CheckConnection 校验令牌；项目已存在时返回它的网址。不创建任何东西。
func (p *EdgeOneProvider) CheckConnection(ctx context.Context, setting *domain.Setting) (ConnectionInfo, error) {
	cfg, err := edgeoneConfigFrom(setting)
	if err != nil {
		return ConnectionInfo{}, err
	}
	base, err := p.resolveBase(ctx, cfg.token)
	if err != nil {
		return ConnectionInfo{}, err
	}
	pr, err := p.findProject(ctx, base, cfg)
	if err != nil {
		return ConnectionInfo{}, err
	}
	if pr == nil {
		return ConnectionInfo{}, nil
	}
	return ConnectionInfo{SiteURL: pr.siteURL(base)}, nil
}

// Deploy 实现 Provider 接口。
func (p *EdgeOneProvider) Deploy(ctx context.Context, outputDir string, setting *domain.Setting, logger LogFunc) error {
	logger("🚀 开始准备 EdgeOne Pages 部署...")
	cfg, err := edgeoneConfigFrom(setting)
	if err != nil {
		return err
	}
	base, err := p.resolveBase(ctx, cfg.token)
	if err != nil {
		return err
	}
	logger(fmt.Sprintf("EdgeOne 项目名称: %s", cfg.name))

	pr, err := p.ensureProject(ctx, base, cfg, logger)
	if err != nil {
		return err
	}

	files, err := collectSiteFiles(outputDir)
	if err != nil {
		return fmt.Errorf("扫描文件失败: %w", err)
	}
	if len(files) == 0 {
		return errors.New("没有可发布的文件，请先生成站点")
	}
	logger(fmt.Sprintf("正在打包 %d 个文件...", len(files)))
	zipPath, zipSize, err := writeSiteZip(ctx, files, "", zipNamesRawUTF8)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(zipPath) }()
	logger(fmt.Sprintf("压缩包大小: %s", formatBytes(zipSize)))

	var tok struct {
		Bucket      string `json:"Bucket"`
		Region      string `json:"Region"`
		TargetPath  string `json:"TargetPath"`
		Credentials struct {
			TmpSecretID  string `json:"TmpSecretId"`
			TmpSecretKey string `json:"TmpSecretKey"`
			Token        string `json:"Token"`
		} `json:"Credentials"`
	}
	if err := p.call(ctx, base, cfg.token, "DescribePagesCosTempToken", map[string]any{"ProjectId": pr.ProjectID}, &tok); err != nil {
		return fmt.Errorf("申请上传凭证失败: %w", err)
	}
	if tok.Bucket == "" || tok.TargetPath == "" || tok.Credentials.TmpSecretID == "" {
		return errors.New("EdgeOne 没有返回完整的上传凭证，请重试")
	}

	key := strings.TrimPrefix(tok.TargetPath, "/") + "/site.zip"
	logger("正在上传压缩包...")
	if err := p.putCOSObject(ctx, tok.Bucket, tok.Region, key, zipPath, zipSize,
		tok.Credentials.TmpSecretID, tok.Credentials.TmpSecretKey, tok.Credentials.Token); err != nil {
		return fmt.Errorf("上传压缩包失败: %w", err)
	}

	var dep struct {
		DeploymentID string `json:"DeploymentId"`
	}
	if err := p.call(ctx, base, cfg.token, "CreatePagesDeployment", map[string]any{
		"ProjectId":      pr.ProjectID,
		"ViaMeta":        "Upload",
		"Provider":       "Upload",
		"Env":            "Production",
		"DistType":       "Zip",
		"TempBucketPath": tok.TargetPath + "/site.zip",
		"BuildFrom":      "CLI",
		"Source":         edgeoneSource,
	}, &dep); err != nil {
		return fmt.Errorf("创建部署失败: %w", err)
	}
	if dep.DeploymentID == "" {
		return errors.New("EdgeOne 没有返回部署编号，请到控制台查看部署记录")
	}

	logger("正在等待 EdgeOne 完成部署...")
	if err := p.waitDeployment(ctx, base, cfg.token, pr.ProjectID, dep.DeploymentID); err != nil {
		return err
	}

	if latest, err := p.findProject(ctx, base, cfg); err == nil && latest != nil {
		pr = latest
	}
	if u := pr.siteURL(base); u != "" {
		logger(fmt.Sprintf("网址: %s", u))
	} else {
		logger("提示：这个项目的加速区域包含中国大陆，平台默认网址需要临时令牌才能打开；请在 EdgeOne 控制台为项目绑定已备案的自定义域名，并把它填到「网站地址」")
	}

	logger("✅ EdgeOne Pages 部署成功！")
	return nil
}

// waitDeployment 轮询部署状态直到结束。
func (p *EdgeOneProvider) waitDeployment(ctx context.Context, base, token, projectID, deploymentID string) error {
	deadline := p.now().Add(10 * time.Minute)
	for {
		var res struct {
			Deployments []struct {
				DeploymentID string `json:"DeploymentId"`
				Status       string `json:"Status"`
			} `json:"Deployments"`
		}
		err := p.call(ctx, base, token, "DescribePagesDeployments", map[string]any{
			"ProjectId": projectID, "Offset": 0, "Limit": 50, "OrderBy": "CreatedOn", "Order": "Desc",
		}, &res)
		if err == nil {
			for _, d := range res.Deployments {
				if d.DeploymentID != deploymentID {
					continue
				}
				switch d.Status {
				case "Process", "Pending", "":
				case "Success":
					return nil
				default:
					return fmt.Errorf("EdgeOne 部署失败（状态 %s），请到控制台查看部署日志", d.Status)
				}
			}
		}
		if p.now().After(deadline) {
			return errors.New("等待 EdgeOne 部署超时（10 分钟），请稍后在控制台查看部署结果")
		}
		if err := sleepCtx(ctx, p.pollEvery); err != nil {
			return err
		}
	}
}

// putCOSObject 用临时密钥以简单上传（PUT Object）把文件写到 COS。签名按 COS XML API 的 q-sign 规则。
func (p *EdgeOneProvider) putCOSObject(ctx context.Context, bucket, region, key, filePath string, size int64, secretID, secretKey, sessionToken string) error {
	host := p.cosHost(bucket, region)
	objectPath := "/" + key
	buildReq := func() (*http.Request, error) {
		f, err := os.Open(filePath)
		if err != nil {
			return nil, err
		}
		u := host + (&url.URL{Path: objectPath}).EscapedPath()
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, u, f)
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/zip")
		if sessionToken != "" {
			req.Header.Set("x-cos-security-token", sessionToken)
		}
		req.Header.Set("Authorization", cosAuthorization(http.MethodPut, objectPath, req.URL.Host, size, secretID, secretKey, p.now()))
		return req, nil
	}
	// 覆盖写同一个对象，可以安全重试
	resp, err := DoHTTPWithRetry(ctx, p.upload, buildReq, HTTPRetryPolicy{MaxAttempts: 3}, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("COS 返回 HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

// cosAuthorization 生成 COS 请求签名，签入 content-length 与 host 两个头，有效期 1 小时。
func cosAuthorization(method, path, host string, contentLength int64, secretID, secretKey string, now time.Time) string {
	start := now.Unix() - 60 // 容忍本机时钟略快
	keyTime := fmt.Sprintf("%d;%d", start, start+3600)

	signKey := hmacSHA1Hex(secretKey, keyTime)
	headerList := "content-length;host"
	httpHeaders := "content-length=" + fmt.Sprint(contentLength) + "&host=" + url.QueryEscape(host)
	httpString := strings.ToLower(method) + "\n" + path + "\n" + "" + "\n" + httpHeaders + "\n"
	hs := sha1.Sum([]byte(httpString))
	stringToSign := "sha1\n" + keyTime + "\n" + hex.EncodeToString(hs[:]) + "\n"
	signature := hmacSHA1Hex(signKey, stringToSign)

	return "q-sign-algorithm=sha1&q-ak=" + secretID +
		"&q-sign-time=" + keyTime + "&q-key-time=" + keyTime +
		"&q-header-list=" + headerList + "&q-url-param-list=&q-signature=" + signature
}

func hmacSHA1Hex(key, msg string) string {
	m := hmac.New(sha1.New, []byte(key))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}
