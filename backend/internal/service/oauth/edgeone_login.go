package oauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// EdgeOne Pages 的浏览器登录。
//
// 腾讯云没有给第三方开放 OAuth，这里复用官方 edgeone CLI 的登录流程（未公开接口，
// 腾讯改了就要跟着改）：
//  1. 本机监听 127.0.0.1:<端口>/pages/connect，浏览器打开 <控制台>/makers/cli-login?p=<端口>&state=<随机串>；
//  2. 用户在腾讯云登录后，页面把一次性的临时令牌回传到本机（GET 查询参数，或带 CORS 预检的 POST JSON）；
//  3. 用临时令牌查账号下的 Pages 工作空间（zone），挑一个可用的；
//  4. 用临时令牌为该工作空间创建（已存在则取回）一个具名 API 令牌，这才是长期用于发布的令牌。
//     令牌会出现在用户控制台的 API 令牌列表里，名字带 gridea-pro，用户可以随时在那里删除。

// EdgeOneProviderID 与设置里的平台 ID 一致
const EdgeOneProviderID = "edgeone"

// EdgeOneCallbackPath 是登录页回传临时令牌的本机路径，由腾讯登录页决定，不能改
const EdgeOneCallbackPath = "/pages/connect"

// EdgeOne 站点：china 对应腾讯云（中国站），global 对应腾讯云国际站
const (
	EdgeOneSiteChina  = "china"
	EdgeOneSiteGlobal = "global"
)

var (
	edgeoneConsoleHosts = map[string]string{
		EdgeOneSiteChina:  "https://edgeone.cloud.tencent.com",
		EdgeOneSiteGlobal: "https://edgeone.tencentcloud.com",
	}
	edgeoneLoginAPIBases = map[string]string{
		EdgeOneSiteChina:  "https://pages-api.cloud.tencent.com/v1",
		EdgeOneSiteGlobal: "https://pages-api.edgeone.ai/v1",
	}
	// EdgeOneAllowedOrigins 允许向本机回调 POST 的登录页来源（与官方 CLI 一致）
	EdgeOneAllowedOrigins = map[string]bool{
		"https://edgeone.cloud.tencent.com": true,
		"https://edgeone.tencentcloud.com":  true,
		"https://edgeone.ai":                true,
		"https://console.cloud.tencent.com": true,
		"https://console.tencentcloud.com":  true,
	}
)

// EdgeOneSiteForLang 界面是中文时走中国站，其余走国际站
func EdgeOneSiteForLang(lang string) string {
	if strings.HasPrefix(strings.ToLower(lang), "zh") {
		return EdgeOneSiteChina
	}
	return EdgeOneSiteGlobal
}

// NormalizeEdgeOneSite 登录页回传的 region 只认 china / global，其余按默认处理
func NormalizeEdgeOneSite(site, fallback string) string {
	switch site {
	case EdgeOneSiteChina, EdgeOneSiteGlobal:
		return site
	}
	return fallback
}

// EdgeOneLoginURL 浏览器要打开的登录页
func EdgeOneLoginURL(site string, port int, state string) string {
	host := edgeoneConsoleHosts[NormalizeEdgeOneSite(site, EdgeOneSiteChina)]
	q := url.Values{"p": {fmt.Sprint(port)}, "state": {state}}
	return host + "/makers/cli-login?" + q.Encode()
}

// EdgeOneCallback 登录页回传的内容
type EdgeOneCallback struct {
	Token     string `json:"token"`
	State     string `json:"state"`
	Region    string `json:"region"`
	LoginType string `json:"loginType"`
	Provider  string `json:"provider"`
}

// ParseEdgeOneCallbackQuery 解析 GET 回传
func ParseEdgeOneCallbackQuery(q url.Values) EdgeOneCallback {
	return EdgeOneCallback{
		Token:     q.Get("token"),
		State:     q.Get("state"),
		Region:    q.Get("region"),
		LoginType: q.Get("loginType"),
		Provider:  q.Get("provider"),
	}
}

// Validate 校验 state，并拒绝企业 SSO（钉钉）登录：那种登录拿到的不是可换发布令牌的临时令牌
func (c EdgeOneCallback) Validate(expectedState string) error {
	if c.Token == "" {
		return errors.New("登录页没有回传令牌，请重新登录")
	}
	if c.State != expectedState {
		return errors.New("登录校验失败（state 不匹配），请重新登录")
	}
	if t := c.LoginType + c.Provider; t != "" && strings.Contains(strings.ToLower(t), "dingtalk") {
		return errors.New("暂不支持企业 SSO 登录，请使用腾讯云账号登录")
	}
	return nil
}

// EdgeOneCredential 换取到的长期发布令牌
type EdgeOneCredential struct {
	Token    string
	ZoneID   string
	ZoneName string
	Site     string
}

type edgeoneZone struct {
	ZoneID       string `json:"ZoneId"`
	ZoneName     string `json:"ZoneName"`
	PlanType     string `json:"PlanType"`
	Status       string `json:"Status"`
	ActiveStatus string `json:"ActiveStatus"`
	LockStatus   string `json:"LockStatus"`
	Paused       bool   `json:"Paused"`
}

func (z edgeoneZone) usable() bool {
	if z.Paused {
		return false
	}
	switch z.ActiveStatus {
	case "changing", "inPausing", "deactivated":
		return false
	}
	if z.LockStatus != "" && z.LockStatus != "enable" {
		return false
	}
	switch z.Status {
	case "deleted", "forbidden":
		return false
	}
	return true
}

// 与官方 CLI 自动选择的规则一致：优先付费 / 正式套餐，其次任意可用，同类按 ZoneId 排序取第一个
var edgeonePreferredPlan = regexp.MustCompile(`^plan-(?:makers-(?:pro|business)|personal|basic|standard|enterprise(?:-.*)?)$`)

func pickEdgeOneZone(zones []edgeoneZone) (edgeoneZone, error) {
	var usable, preferred []edgeoneZone
	for _, z := range zones {
		if !z.usable() {
			continue
		}
		usable = append(usable, z)
		if edgeonePreferredPlan.MatchString(z.PlanType) {
			preferred = append(preferred, z)
		}
	}
	if len(usable) == 0 {
		if len(zones) == 0 {
			return edgeoneZone{}, errEdgeOneNoZone
		}
		return edgeoneZone{}, errors.New("账号下的 EdgeOne Pages 工作空间都不可用（已暂停、锁定或删除），请先在控制台恢复")
	}
	pool := usable
	if len(preferred) > 0 {
		pool = preferred
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i].ZoneID < pool[j].ZoneID })
	return pool[0], nil
}

var errEdgeOneNoZone = errors.New("账号还没有可用的 EdgeOne Pages 工作空间，请先在腾讯云控制台开通 EdgeOne Pages")

// edgeoneTokenName 每个工作空间一个固定名字：重复登录取回同一个令牌，不会在用户控制台越堆越多
func edgeoneTokenName(zoneID string) string {
	return "gridea-pro-" + zoneID
}

// ExchangeEdgeOneToken 用临时令牌换取工作空间的长期发布令牌
func ExchangeEdgeOneToken(ctx context.Context, client *http.Client, site, tempToken string) (EdgeOneCredential, error) {
	site = NormalizeEdgeOneSite(site, EdgeOneSiteChina)
	base := edgeoneLoginAPIBases[site]

	zones, err := listEdgeOneZones(ctx, client, base, tempToken)
	if err != nil {
		return EdgeOneCredential{}, err
	}
	zone, err := pickEdgeOneZone(zones)
	if err != nil {
		return EdgeOneCredential{}, err
	}

	var created struct {
		TokenData struct {
			Token string `json:"Token"`
		} `json:"TokenData"`
	}
	if err := edgeonePagesCall(ctx, client, base, tempToken, map[string]any{
		"Action": "CreateOrDescribeTokenByMCP",
		"Name":   edgeoneTokenName(zone.ZoneID),
		"ZoneId": zone.ZoneID,
	}, &created); err != nil {
		return EdgeOneCredential{}, fmt.Errorf("创建发布令牌失败：%w", err)
	}
	if created.TokenData.Token == "" {
		return EdgeOneCredential{}, errors.New("创建发布令牌失败：平台没有返回令牌")
	}

	// 确认新令牌确实属于选中的工作空间，避免把别的空间的令牌存下来
	var info struct {
		ZoneID string `json:"ZoneId"`
	}
	if err := edgeonePagesCall(ctx, client, base, created.TokenData.Token, map[string]any{"Action": "DescribeUserInfo"}, &info); err != nil {
		return EdgeOneCredential{}, fmt.Errorf("校验发布令牌失败：%w", err)
	}
	if info.ZoneID != zone.ZoneID {
		return EdgeOneCredential{}, fmt.Errorf("校验发布令牌失败：令牌所属工作空间（%s）与所选（%s）不一致", info.ZoneID, zone.ZoneID)
	}

	name := zone.ZoneName
	if name == "" {
		name = zone.ZoneID
	}
	return EdgeOneCredential{Token: created.TokenData.Token, ZoneID: zone.ZoneID, ZoneName: name, Site: site}, nil
}

func listEdgeOneZones(ctx context.Context, client *http.Client, base, token string) ([]edgeoneZone, error) {
	const pageSize = 100
	var all []edgeoneZone
	for offset := 0; offset < 10*pageSize; offset += pageSize {
		var page struct {
			Zones      []edgeoneZone `json:"Zones"`
			TotalCount int           `json:"TotalCount"`
			// 有的版本把结果序列化成字符串放在 Result 里
			Result string `json:"Result"`
		}
		err := edgeonePagesCall(ctx, client, base, token, map[string]any{
			"Action": "DescribePagesZones", "Offset": offset, "Limit": pageSize,
		}, &page)
		if err != nil {
			var apiErr *edgeoneLoginAPIError
			if errors.As(err, &apiErr) && apiErr.userNotFound() {
				return nil, errEdgeOneNoZone
			}
			return nil, fmt.Errorf("读取工作空间失败：%w", err)
		}
		if page.Zones == nil && page.Result != "" {
			var inner struct {
				Response struct {
					Zones      []edgeoneZone `json:"Zones"`
					TotalCount int           `json:"TotalCount"`
				} `json:"Response"`
				Zones      []edgeoneZone `json:"Zones"`
				TotalCount int           `json:"TotalCount"`
			}
			if json.Unmarshal([]byte(page.Result), &inner) == nil {
				page.Zones, page.TotalCount = inner.Zones, inner.TotalCount
				if inner.Response.Zones != nil {
					page.Zones, page.TotalCount = inner.Response.Zones, inner.Response.TotalCount
				}
			}
		}
		all = append(all, page.Zones...)
		if len(page.Zones) == 0 || offset+pageSize >= page.TotalCount {
			break
		}
	}
	return all, nil
}

type edgeoneLoginAPIError struct {
	Code    string
	Message string
}

func (e *edgeoneLoginAPIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

func (e *edgeoneLoginAPIError) userNotFound() bool {
	s := strings.ToLower(e.Code + " " + e.Message)
	return strings.Contains(s, "user.notfound") || strings.Contains(s, "user not exist")
}

// edgeonePagesCall 调 pages-api。外壳为 {Code, Message, Data: {Response: {...}}}，
// 业务错误可能出现在外壳 Code/Message，也可能在 Response.Error。
func edgeonePagesCall(ctx context.Context, client *http.Client, base, token string, params map[string]any, out any) error {
	body, _ := json.Marshal(params)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))

	var env struct {
		Code    json.RawMessage `json:"Code"`
		Message string          `json:"Message"`
		Data    json.RawMessage `json:"Data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("平台返回了无法识别的内容（HTTP %d）", resp.StatusCode)
	}
	// 多数接口把结果包在 Data.Response 里，DescribeUserInfo 等直接放在 Data
	var wrapped struct {
		Response json.RawMessage `json:"Response"`
	}
	result := env.Data
	if json.Unmarshal(env.Data, &wrapped) == nil && len(wrapped.Response) > 0 {
		result = wrapped.Response
	}
	if code := strings.Trim(string(env.Code), `"`); code != "" && code != "0" {
		return &edgeoneLoginAPIError{Code: code, Message: env.Message}
	}
	var respErr struct {
		Error *struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
	}
	_ = json.Unmarshal(result, &respErr)
	if respErr.Error != nil {
		return &edgeoneLoginAPIError{Code: respErr.Error.Code, Message: respErr.Error.Message}
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("平台返回 HTTP %d", resp.StatusCode)
	}
	if out == nil || len(result) == 0 {
		return nil
	}
	return json.Unmarshal(result, out)
}
