package deploy

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gridea-pro/backend/internal/domain"
)

// LiveReleaseReader 由每次发布都要整包上传的平台实现（阿里云 ESA、EdgeOne）。
// 这两家没有增量上传接口，站点内容没变时再传一遍纯属浪费；发布前据此判断能否跳过。
//
// 判断以平台为准：本机记下上次发布的内容指纹和发布后读到的线上版本编号，
// 只有两者都对得上才跳过。别处（控制台、其他电脑、官方命令行）发布过，线上编号就会变，照常上传。
type LiveReleaseReader interface {
	// LiveRelease 返回发布目标（区分账号与项目）和平台上当前线上版本的编号。
	// 项目还不存在或还没有线上版本时 id 为空。只读，不创建任何东西。
	LiveRelease(ctx context.Context, setting *domain.Setting) (target, id string, err error)
}

// ReleaseRecord 是上一次成功发布到某个目标后记下的内容指纹与线上版本编号。
type ReleaseRecord struct {
	Target      string `json:"target"`
	Fingerprint string `json:"fingerprint"`
	ReleaseID   string `json:"releaseId"`
}

// Matches 判断这次要发布的内容是否已经是线上版本。线上编号为空（项目不存在或从未发布）时一律不跳过。
func (r ReleaseRecord) Matches(fingerprint, liveID string) bool {
	return liveID != "" && r.Fingerprint == fingerprint && r.ReleaseID == liveID
}

// releaseRecordPath 与部署清单一样按目标分文件存放在站点目录，同一站点可同时发布到多个目标。
func releaseRecordPath(appDir, target string) string {
	sum := sha256.Sum256([]byte(target))
	return filepath.Join(appDir, fmt.Sprintf(".deploy-release-%x.json", sum[:6]))
}

// LoadReleaseRecord 读取目标的发布记录；没有记录或文件损坏时返回零值（不会命中跳过）。
func LoadReleaseRecord(appDir, target string) ReleaseRecord {
	data, err := os.ReadFile(releaseRecordPath(appDir, target))
	if err != nil {
		return ReleaseRecord{}
	}
	var r ReleaseRecord
	if json.Unmarshal(data, &r) != nil || r.Target != target {
		return ReleaseRecord{}
	}
	return r
}

// SaveReleaseRecord 记下这次发布的结果。
func SaveReleaseRecord(appDir string, r ReleaseRecord) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(releaseRecordPath(appDir, r.Target), data)
}

// SiteContentHash 计算要发布的文件集合的指纹。文件集合与上传时一致（collectSiteFiles），
// 只看路径与内容，不看修改时间。
func SiteContentHash(outputDir string) (string, error) {
	files, err := collectSiteFiles(outputDir)
	if err != nil {
		return "", err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
	h := sha256.New()
	for _, f := range files {
		sum, err := fileSHA256(f.Abs)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00%x\n", f.Rel, f.Size, sum)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// ReleaseFingerprint 在站点内容指纹上并入会影响发布结果的平台配置：
// 自定义域名变了要重新绑定，即使文件没变也不能跳过。
func ReleaseFingerprint(contentHash string, setting *domain.Setting) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00cname=%s\x00domain=%s", contentHash,
		strings.TrimSpace(setting.CNAME()), strings.TrimSpace(setting.Domain()))
	return fmt.Sprintf("%x", h.Sum(nil))
}

func fileSHA256(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// LiveRelease 实现 LiveReleaseReader：线上版本为 production 环境正在使用的代码版本。
func (p *ESAProvider) LiveRelease(ctx context.Context, setting *domain.Setting) (string, string, error) {
	cfg, err := p.configFrom(setting)
	if err != nil {
		return "", "", err
	}
	ep, err := p.resolveEndpoint(ctx, cfg)
	if err != nil {
		return "", "", err
	}
	target := "esa:" + ep + "/" + strings.TrimSpace(setting.AccessKeyID()) + "/" + cfg.name
	routine, err := p.getRoutine(ctx, cfg, ep)
	if err != nil || routine == nil {
		return target, "", err
	}
	var versions []string
	for _, env := range routine.Envs {
		if !strings.EqualFold(env.Env, "production") {
			continue
		}
		for _, v := range env.CodeDeploy.CodeVersions {
			versions = append(versions, v.CodeVersion)
		}
	}
	sort.Strings(versions)
	return target, strings.Join(versions, ","), nil
}

// LiveRelease 实现 LiveReleaseReader：线上版本为生产环境当前生效的部署。
// 编号带上项目 ID，换了账号或项目重建后不会误判为同一个版本。
func (p *EdgeOneProvider) LiveRelease(ctx context.Context, setting *domain.Setting) (string, string, error) {
	cfg, err := edgeoneConfigFrom(setting)
	if err != nil {
		return "", "", err
	}
	base, err := p.resolveBase(ctx, cfg.token)
	if err != nil {
		return "", "", err
	}
	target := "edgeone:" + base + "/" + cfg.name
	pr, err := p.findProject(ctx, base, cfg)
	if err != nil || pr == nil {
		return target, "", err
	}
	var res struct {
		Deployments []struct {
			DeploymentID string `json:"DeploymentId"`
			Status       string `json:"Status"`
			Env          string `json:"Env"`
			UsedInProd   bool   `json:"UsedInProd"`
		} `json:"Deployments"`
	}
	if err := p.call(ctx, base, cfg.token, "DescribePagesDeployments", map[string]any{
		"ProjectId": pr.ProjectID, "Offset": 0, "Limit": 20, "OrderBy": "CreatedOn", "Order": "Desc",
	}, &res); err != nil {
		return target, "", err
	}
	for _, d := range res.Deployments {
		if d.UsedInProd && d.Status == "Success" && strings.EqualFold(d.Env, "Production") {
			return target, pr.ProjectID + "/" + d.DeploymentID, nil
		}
	}
	return target, "", nil
}
