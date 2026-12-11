package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// fakePagesAPI 模拟 pages-api：临时令牌只能查空间、建令牌；发布令牌只能查自己所属空间。
type fakePagesAPI struct {
	zonesResp     string // DescribePagesZones 的 Data.Response
	tokenZone     string // DescribeUserInfo 返回的 ZoneId
	createdName   string
	createdZoneID string
}

func (f *fakePagesAPI) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("请求体不是 JSON: %v", err)
		}
		auth := r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch body["Action"] {
		case "DescribePagesZones":
			if auth != "Bearer temp" {
				t.Errorf("查空间应使用临时令牌，实际 %q", auth)
			}
			_, _ = w.Write([]byte(`{"Code":0,"Data":{"Response":` + f.zonesResp + `}}`))
		case "CreateOrDescribeTokenByMCP":
			f.createdName, _ = body["Name"].(string)
			f.createdZoneID, _ = body["ZoneId"].(string)
			_, _ = w.Write([]byte(`{"Code":0,"Data":{"Response":{"TokenData":{"Token":"long-lived"}}}}`))
		case "DescribeUserInfo":
			if auth != "Bearer long-lived" {
				t.Errorf("校验应使用新发布令牌，实际 %q", auth)
			}
			// 这个接口的结果直接放在 Data，不包 Response（真实接口如此）
			_, _ = w.Write([]byte(`{"Code":0,"Data":{"ZoneId":"` + f.tokenZone + `","Uin":"1"}}`))
		default:
			t.Errorf("未预期的接口 %v", body["Action"])
		}
	}
}

func withFakePagesAPI(t *testing.T, f *fakePagesAPI) {
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	old := edgeoneLoginAPIBases[EdgeOneSiteChina]
	edgeoneLoginAPIBases[EdgeOneSiteChina] = srv.URL
	t.Cleanup(func() { edgeoneLoginAPIBases[EdgeOneSiteChina] = old })
}

func TestExchangeEdgeOneToken(t *testing.T) {
	f := &fakePagesAPI{
		zonesResp: `{"TotalCount":3,"Zones":[
			{"ZoneId":"zone-b","ZoneName":"free-b","PlanType":"plan-free"},
			{"ZoneId":"zone-c","ZoneName":"paused","PlanType":"plan-personal","Paused":true},
			{"ZoneId":"zone-a","ZoneName":"free-a","PlanType":"plan-free"}]}`,
		tokenZone: "zone-a",
	}
	withFakePagesAPI(t, f)

	cred, err := ExchangeEdgeOneToken(context.Background(), http.DefaultClient, EdgeOneSiteChina, "temp")
	if err != nil {
		t.Fatal(err)
	}
	// 已暂停的付费空间不可用；其余按 ZoneId 排序取第一个
	if cred.Token != "long-lived" || cred.ZoneID != "zone-a" || cred.ZoneName != "free-a" {
		t.Fatalf("换到的凭证不对: %+v", cred)
	}
	if f.createdName != "gridea-pro-zone-a" || f.createdZoneID != "zone-a" {
		t.Fatalf("令牌名或空间不对: %q %q", f.createdName, f.createdZoneID)
	}
}

func TestExchangeEdgeOneTokenRejectsZoneMismatch(t *testing.T) {
	withFakePagesAPI(t, &fakePagesAPI{
		zonesResp: `{"TotalCount":1,"Zones":[{"ZoneId":"zone-a","ZoneName":"a"}]}`,
		tokenZone: "zone-other",
	})
	_, err := ExchangeEdgeOneToken(context.Background(), http.DefaultClient, EdgeOneSiteChina, "temp")
	if err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("令牌所属空间不一致时应失败，实际 %v", err)
	}
}

func TestExchangeEdgeOneTokenNotActivated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Code":0,"Data":{"Response":{"Error":{"Code":"ResourceNotFound.User.NotFound","Message":"user not exist"}}}}`))
	}))
	defer srv.Close()
	old := edgeoneLoginAPIBases[EdgeOneSiteChina]
	edgeoneLoginAPIBases[EdgeOneSiteChina] = srv.URL
	defer func() { edgeoneLoginAPIBases[EdgeOneSiteChina] = old }()

	_, err := ExchangeEdgeOneToken(context.Background(), http.DefaultClient, EdgeOneSiteChina, "temp")
	if !errors.Is(err, errEdgeOneNoZone) {
		t.Fatalf("未开通时应提示先开通，实际 %v", err)
	}
}

func TestEdgeOneCallbackValidate(t *testing.T) {
	ok := EdgeOneCallback{Token: "t", State: "s", LoginType: "tencent"}
	if err := ok.Validate("s"); err != nil {
		t.Fatal(err)
	}
	for name, cb := range map[string]EdgeOneCallback{
		"缺令牌":     {State: "s"},
		"state 错": {Token: "t", State: "x"},
		"钉钉 SSO":  {Token: "t", State: "s", LoginType: "dingtalk"},
	} {
		if cb.Validate("s") == nil {
			t.Errorf("%s 应校验失败", name)
		}
	}
}

func TestEdgeOneLoginURL(t *testing.T) {
	u, _ := url.Parse(EdgeOneLoginURL(EdgeOneSiteGlobal, 4321, "st"))
	if u.Host != "edgeone.tencentcloud.com" || u.Path != "/makers/cli-login" || u.Query().Get("p") != "4321" || u.Query().Get("state") != "st" {
		t.Fatalf("登录地址不对: %s", u)
	}
	if EdgeOneSiteForLang("zh-CN") != EdgeOneSiteChina || EdgeOneSiteForLang("en") != EdgeOneSiteGlobal {
		t.Fatal("按语言选站点不对")
	}
}
