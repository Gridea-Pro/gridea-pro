package deploy

import (
	"os"
	"path/filepath"
	"testing"

	"gridea-pro/backend/internal/domain"
)

func cnameSetting(platform string, cnames map[string]string) *domain.Setting {
	s := &domain.Setting{Platform: platform, PlatformConfigs: map[string]map[string]any{}}
	for p, d := range cnames {
		s.PlatformConfigs[p] = map[string]any{"cname": d}
	}
	return s
}

func readCNAME(t *testing.T, outputDir string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(outputDir, cnameFile))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

func noopLog(string) {}

// 多平台发布按任意顺序轮流执行，每个平台拿到的 CNAME 只能是它自己的。
func TestPrepareCNAME_MultiPlatformNoLeak(t *testing.T) {
	configs := map[string]string{"github": "blog.example.com"}
	orders := [][]string{{"github", "coding"}, {"coding", "github"}, {"github", "netlify", "sftp"}}

	for _, order := range orders {
		appDir, outputDir := t.TempDir(), t.TempDir()
		for round := 0; round < 2; round++ { // 第二轮模拟再次发布，此时上次的 CNAME 还在
			for _, p := range order {
				if err := PrepareCNAME(appDir, outputDir, cnameSetting(p, configs), noopLog); err != nil {
					t.Fatal(err)
				}
				got, ok := readCNAME(t, outputDir)
				if p == "github" {
					if !ok || got != "blog.example.com" {
						t.Fatalf("顺序 %v：github 应写入自己的域名，得到 %q（存在=%v）", order, got, ok)
					}
				} else if ok {
					t.Fatalf("顺序 %v：%s 不应带上 CNAME，得到 %q", order, p, got)
				}
			}
		}
	}
}

// 两个平台各有域名时各写各的。
func TestPrepareCNAME_EachPlatformOwnDomain(t *testing.T) {
	appDir, outputDir := t.TempDir(), t.TempDir()
	configs := map[string]string{"github": "gh.example.com", "coding": "cd.example.com"}
	for _, p := range []string{"github", "coding", "github"} {
		if err := PrepareCNAME(appDir, outputDir, cnameSetting(p, configs), noopLog); err != nil {
			t.Fatal(err)
		}
		if got, _ := readCNAME(t, outputDir); got != configs[p] {
			t.Fatalf("%s 应为 %q，得到 %q", p, configs[p], got)
		}
	}
}

// 用户自己放进 output 的 CNAME（内容不是应用写的）任何平台都不删。
func TestPrepareCNAME_KeepsUserFile(t *testing.T) {
	appDir, outputDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outputDir, cnameFile), []byte("mine.example.com\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"coding", "netlify", "vercel", "sftp"} {
		if err := PrepareCNAME(appDir, outputDir, cnameSetting(p, nil), noopLog); err != nil {
			t.Fatal(err)
		}
		if got, ok := readCNAME(t, outputDir); !ok || got != "mine.example.com\n" {
			t.Fatalf("%s 不应改动用户的 CNAME，得到 %q（存在=%v）", p, got, ok)
		}
	}
}

// 用户清空了 GitHub 的自定义域名：旧域名已不在任何配置里，但它是应用写的，下次发布要删掉。
func TestPrepareCNAME_DomainClearedRemovesStale(t *testing.T) {
	appDir, outputDir := t.TempDir(), t.TempDir()
	if err := PrepareCNAME(appDir, outputDir, cnameSetting("github", map[string]string{"github": "old.example.com"}), noopLog); err != nil {
		t.Fatal(err)
	}
	if err := PrepareCNAME(appDir, outputDir, cnameSetting("github", nil), noopLog); err != nil {
		t.Fatal(err)
	}
	if got, ok := readCNAME(t, outputDir); ok {
		t.Fatalf("清空域名后应删除旧 CNAME，仍有 %q", got)
	}
}

// 升级前已写入、还没有标记文件的残留：内容等于某平台配置的域名，同样识别为应用写的。
func TestPrepareCNAME_LegacyLeftoverWithoutMarker(t *testing.T) {
	appDir, outputDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outputDir, cnameFile), []byte("blog.example.com"), 0644); err != nil {
		t.Fatal(err)
	}
	s := cnameSetting("coding", map[string]string{"github": "blog.example.com"})
	if err := PrepareCNAME(appDir, outputDir, s, noopLog); err != nil {
		t.Fatal(err)
	}
	if got, ok := readCNAME(t, outputDir); ok {
		t.Fatalf("coding 不应带上 github 的域名，仍有 %q", got)
	}
}

// Vercel 的自定义域名走 API 绑定，不写 CNAME 文件。
func TestPrepareCNAME_VercelDoesNotWriteFile(t *testing.T) {
	appDir, outputDir := t.TempDir(), t.TempDir()
	s := cnameSetting("vercel", map[string]string{"vercel": "v.example.com"})
	if err := PrepareCNAME(appDir, outputDir, s, noopLog); err != nil {
		t.Fatal(err)
	}
	if got, ok := readCNAME(t, outputDir); ok {
		t.Fatalf("vercel 不应生成 CNAME 文件，得到 %q", got)
	}
}
