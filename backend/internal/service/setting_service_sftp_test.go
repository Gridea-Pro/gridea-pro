package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"gridea-pro/backend/internal/domain"

	"golang.org/x/crypto/ssh"
)

// startTestSSHServer 在 127.0.0.1 起一个只做握手 + 密码认证的 SSH 服务端，
// 返回端口和「收到过密码」计数，用于断言凭证是否被送达对端。
func startTestSSHServer(t *testing.T) (port int, passwordSeen *atomic.Int32) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	passwordSeen = &atomic.Int32{}
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) {
			passwordSeen.Add(1)
			return nil, nil
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				sc, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					_ = nc.Reject(ssh.Prohibited, "test server")
				}
				_ = sc.Close()
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, passwordSeen
}

func sftpSetting(port int) domain.Setting {
	return domain.Setting{
		Platform: "sftp",
		PlatformConfigs: map[string]map[string]any{
			"sftp": {
				"server":   "127.0.0.1",
				"port":     strconv.Itoa(port),
				"username": "tester",
				"password": "secret",
			},
		},
	}
}

func TestRemoteDetectSFTP_VerifiesHostKey(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	svc := NewSettingService(t.TempDir(), nil)
	svc.SetKnownHostsPath(knownHosts)
	ctx := context.Background()

	port, seen := startTestSSHServer(t)

	// 首次连接：TOFU 记录指纹并通过
	res, err := svc.RemoteDetect(ctx, sftpSetting(port))
	if err != nil || res["success"] != true {
		t.Fatalf("首次测试连接应成功: %v %v", res, err)
	}
	if data, _ := os.ReadFile(knownHosts); len(data) == 0 {
		t.Fatal("首次测试连接后 known_hosts 应写入指纹")
	}

	// 同一服务器再次测试：指纹匹配，通过
	if res, _ := svc.RemoteDetect(ctx, sftpSetting(port)); res["success"] != true {
		t.Fatalf("指纹未变时应成功: %v", res)
	}

	// 冒充者：同一地址换了主机密钥。关掉原服务端，在同端口起新密钥的服务端。
	// 端口复用不稳定，改为把记录改写到新服务端的端口上来模拟「同一主机、指纹变了」。
	impostorPort, impostorSeen := startTestSSHServer(t)
	data, _ := os.ReadFile(knownHosts)
	oldHost := "[127.0.0.1]:" + strconv.Itoa(port)
	newHost := "[127.0.0.1]:" + strconv.Itoa(impostorPort)
	rewritten := []byte(replaceOnce(string(data), oldHost, newHost))
	if err := os.WriteFile(knownHosts, rewritten, 0o600); err != nil {
		t.Fatal(err)
	}

	res, _ = svc.RemoteDetect(ctx, sftpSetting(impostorPort))
	if res["success"] == true {
		t.Fatalf("指纹变化时测试连接必须失败: %v", res)
	}
	if impostorSeen.Load() != 0 {
		t.Fatal("指纹不符时不得把密码发给对端")
	}
	if seen.Load() == 0 {
		t.Fatal("正常服务端应收到过认证请求（测试自检）")
	}
}

func replaceOnce(s, old, new string) string {
	for i := 0; i+len(old) <= len(s); i++ {
		if s[i:i+len(old)] == old {
			return s[:i] + new + s[i+len(old):]
		}
	}
	return s
}
