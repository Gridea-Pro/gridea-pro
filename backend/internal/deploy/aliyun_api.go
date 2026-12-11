package deploy

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// aliyunClient 调用阿里云 RPC 风格的 OpenAPI，签名用 ACS3-HMAC-SHA256（V3 签名）。
// 参数全部放在查询串里、请求体为空——RPC 接口允许这样传，签名也最简单。
// 每个接口只接受固定的 HTTP 方法（用错返回 UnsupportedHTTPMethod），见 aliyunPostActions。
type aliyunClient struct {
	http         *http.Client
	accessKeyID  string
	accessSecret string
	version      string
	now          func() time.Time // 测试时注入
	scheme       string           // 默认 https；测试时指向本地服务
}

// aliyunError 是阿里云接口的错误响应。
type aliyunError struct {
	Status    int
	Code      string
	Message   string
	RequestID string
}

func (e *aliyunError) Error() string {
	return fmt.Sprintf("%s: %s（HTTP %d，RequestId %s）", e.Code, e.Message, e.Status, e.RequestID)
}

// aliyunPostActions 是只接受 POST 的接口，其余用 GET。取值与官方 esa-cli 一致。
var aliyunPostActions = map[string]bool{
	"CreateRoutineWithAssetsCodeVersion": true,
	"CreateRoutineCodeDeployment":        true,
	"ListRoutineCodeVersions":            true,
}

func aliyunMethod(action string) string {
	if aliyunPostActions[action] {
		return http.MethodPost
	}
	return http.MethodGet
}

// call 调用 endpoint 上的 action，params 的值会按原样作为字符串传递，out 为 nil 时忽略响应体。
func (c *aliyunClient) call(ctx context.Context, endpoint, action string, params map[string]string, out any) error {
	query := aliyunCanonicalQuery(params)
	buildReq := func() (*http.Request, error) {
		scheme := c.scheme
		if scheme == "" {
			scheme = "https"
		}
		u := scheme + "://" + endpoint + "/"
		if query != "" {
			u += "?" + query
		}
		req, err := http.NewRequestWithContext(ctx, aliyunMethod(action), u, nil)
		if err != nil {
			return nil, err
		}
		c.sign(req, endpoint, action, query)
		return req, nil
	}
	// 每次重试都重新签名（时间戳与随机数要更新）；读取类接口重试安全，写接口由调用方决定是否幂等。
	attempts := 1
	if strings.HasPrefix(action, "Get") || strings.HasPrefix(action, "List") {
		attempts = 3
	}
	resp, err := DoHTTPWithRetry(ctx, c.http, buildReq, HTTPRetryPolicy{MaxAttempts: attempts}, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct {
			RequestID string `json:"RequestId"`
			Code      string `json:"Code"`
			Message   string `json:"Message"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Code == "" {
			return fmt.Errorf("阿里云接口 %s 返回 HTTP %d：%s", action, resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		return &aliyunError{Status: resp.StatusCode, Code: e.Code, Message: e.Message, RequestID: e.RequestID}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析阿里云接口 %s 的响应失败: %w", action, err)
		}
	}
	return nil
}

// sign 按 ACS3-HMAC-SHA256 为请求加签。
func (c *aliyunClient) sign(req *http.Request, host, action, canonicalQuery string) {
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	emptyHash := sha256.Sum256(nil)
	payloadHash := hex.EncodeToString(emptyHash[:])

	headers := map[string]string{
		"host":                  host,
		"x-acs-action":          action,
		"x-acs-version":         c.version,
		"x-acs-date":            now().UTC().Format("2006-01-02T15:04:05Z"),
		"x-acs-signature-nonce": aliyunNonce(),
		"x-acs-content-sha256":  payloadHash,
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, k := range names {
		canonicalHeaders.WriteString(k + ":" + strings.TrimSpace(headers[k]) + "\n")
	}
	signedHeaders := strings.Join(names, ";")

	canonicalRequest := strings.Join([]string{
		req.Method, "/", canonicalQuery, canonicalHeaders.String(), signedHeaders, payloadHash,
	}, "\n")
	reqHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := "ACS3-HMAC-SHA256\n" + hex.EncodeToString(reqHash[:])
	mac := hmac.New(sha256.New, []byte(c.accessSecret))
	mac.Write([]byte(stringToSign))
	signature := hex.EncodeToString(mac.Sum(nil))

	for k, v := range headers {
		if k == "host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", fmt.Sprintf("ACS3-HMAC-SHA256 Credential=%s,SignedHeaders=%s,Signature=%s",
		c.accessKeyID, signedHeaders, signature))
}

// aliyunCanonicalQuery 按键名排序并做 RFC 3986 百分号编码（空格编为 %20，~ 不编码）。
func aliyunCanonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, aliyunPercentEncode(k)+"="+aliyunPercentEncode(params[k]))
	}
	return strings.Join(parts, "&")
}

func aliyunPercentEncode(s string) string {
	e := url.QueryEscape(s)
	e = strings.ReplaceAll(e, "+", "%20")
	e = strings.ReplaceAll(e, "*", "%2A")
	e = strings.ReplaceAll(e, "%7E", "~")
	return e
}

func aliyunNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
