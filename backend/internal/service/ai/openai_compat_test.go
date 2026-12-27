package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestTrustedRouterRequests 确认对话与模型列表都发往 TrustedRouter 并带上 X-Title，
// 而 OpenRouter 的请求不带这个请求头。
func TestTrustedRouterRequests(t *testing.T) {
	for _, tc := range []struct{ id, baseURL, title string }{
		{"trustedrouter", "https://api.trustedrouter.com/v1", "Gridea Pro"},
		{"openrouter", "https://openrouter.ai/api/v1", ""},
	} {
		t.Run(tc.id, func(t *testing.T) {
			var urls []string
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				urls = append(urls, r.Method+" "+r.URL.String())
				if got := r.Header.Get("X-Title"); got != tc.title {
					t.Errorf("%s: X-Title = %q, want %q", r.URL, got, tc.title)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
					t.Errorf("%s: Authorization = %q", r.URL, got)
				}
				body := `{"choices":[{"message":{"content":"ok"}}]}`
				if r.Method == http.MethodGet {
					body = `{"data":[{"id":"openai/gpt-4o-mini"},{"id":"voyage/rerank-3"}]}`
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}

			provider, _, err := NewProvider(tc.id)
			if err != nil {
				t.Fatal(err)
			}
			text, err := provider.Chat(context.Background(), ChatRequest{Model: "openai/gpt-4o-mini", Prompt: "hi", MaxTokens: 80}, "test-key", client)
			if err != nil || text != "ok" {
				t.Fatalf("Chat = %q, %v", text, err)
			}
			models, err := provider.ListModels(context.Background(), "test-key", client)
			if err != nil || !slices.Equal(models, []string{"openai/gpt-4o-mini"}) {
				t.Fatalf("ListModels = %v, %v", models, err)
			}
			want := []string{"POST " + tc.baseURL + "/chat/completions", "GET " + tc.baseURL + "/models"}
			if !slices.Equal(urls, want) {
				t.Errorf("requests = %v, want %v", urls, want)
			}
		})
	}
}

// TestListModelsUsesOutputModalities 确认列表完整返回：声明了输出类型的按类型筛选，未声明的仍按关键词筛选。
func TestListModelsUsesOutputModalities(t *testing.T) {
	type architecture struct {
		OutputModalities []string `json:"output_modalities"`
	}
	type model struct {
		ID           string        `json:"id"`
		Architecture *architecture `json:"architecture,omitempty"`
	}
	text := &architecture{[]string{"text"}}
	list := []model{
		{"midjourney/niji-8", &architecture{[]string{"image"}}},
		{"google/gemini-3-pro-image", &architecture{[]string{"image", "text"}}},
		{"text-embedding-3-large", nil},
		{"gpt-4o-mini", nil},
		{"nousresearch/hermes-4-70b", text},
	}
	want := []string{"gpt-4o-mini", "nousresearch/hermes-4-70b"}
	for i := range 1000 {
		id := fmt.Sprintf("vendor/model-%d", i)
		list = append(list, model{id, text})
		want = append(want, id)
	}
	body, err := json.Marshal(map[string]any{"data": list})
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(body))), Request: r}, nil
	})}

	provider, _, err := NewProvider("trustedrouter")
	if err != nil {
		t.Fatal(err)
	}
	models, err := provider.ListModels(context.Background(), "test-key", client)
	if err != nil || !slices.Equal(models, want) {
		t.Fatalf("ListModels returned %d models, %v; want %d", len(models), err, len(want))
	}
}
