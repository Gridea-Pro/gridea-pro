package deploy

import (
	"context"
	"reflect"
	"testing"
)

func TestCloudflareSuggestSkipsTakenNames(t *testing.T) {
	f := &fakeCloudflare{accounts: []map[string]string{{"id": "acc1", "name": "Alice"}}, scripts: []string{"gridea-pro-blog", "other"}}
	p := newTestCloudflare(t, f)
	got, err := p.SuggestConfig(context.Background(), platformSetting("cloudflare", map[string]any{"token": "tok"}))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"accountId": "acc1", "repository": "gridea-pro-blog-2", "domain": "https://gridea-pro-blog-2.alice.workers.dev"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCloudflareSuggestKeepsFilledFields(t *testing.T) {
	f := &fakeCloudflare{}
	p := newTestCloudflare(t, f)
	got, err := p.SuggestConfig(context.Background(), platformSetting("cloudflare", map[string]any{
		"token": "tok", "accountId": "acc1", "repository": "my-blog", "domain": "https://blog.example.com",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("已填写的字段不应再给建议，实际 %v", got)
	}
}

func TestCloudflareSuggestMultipleAccounts(t *testing.T) {
	f := &fakeCloudflare{accounts: []map[string]string{{"id": "a", "name": "A"}, {"id": "b", "name": "B"}}}
	p := newTestCloudflare(t, f)
	got, err := p.SuggestConfig(context.Background(), platformSetting("cloudflare", map[string]any{"token": "tok"}))
	if err == nil || len(got) != 0 {
		t.Fatalf("多个账户时应报错且不给建议，实际 %v / %v", got, err)
	}
}

func TestEdgeOneSuggestCreatesFreeProject(t *testing.T) {
	for _, provider := range []string{"Upload", "Github"} {
		f := &fakeEdgeOne{project: &edgeoneProject{ProjectID: "pid-0", Name: "gridea-pro-blog", Provider: provider}}
		p := newTestEdgeOne(t, f)
		got, err := p.SuggestConfig(context.Background(), platformSetting("edgeone", map[string]any{"token": "eo-token"}))
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		want := map[string]string{"repository": "gridea-pro-blog-2", "domain": "https://my-blog-abc.edgeone.app"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v, want %v", provider, got, want)
		}
		if f.createdParams["Name"] != "gridea-pro-blog-2" {
			t.Fatalf("%s: 应创建 gridea-pro-blog-2，实际 %v", provider, f.createdParams["Name"])
		}
	}
}

func TestEdgeOneSuggestKeepsFilledFields(t *testing.T) {
	f := &fakeEdgeOne{}
	p := newTestEdgeOne(t, f)
	got, err := p.SuggestConfig(context.Background(), platformSetting("edgeone", map[string]any{
		"token": "eo-token", "repository": "my-blog", "domain": "https://blog.example.com",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 || f.createdParams != nil {
		t.Fatalf("已填写时不应建议也不应创建项目，实际 %v / %v", got, f.createdParams)
	}
}
