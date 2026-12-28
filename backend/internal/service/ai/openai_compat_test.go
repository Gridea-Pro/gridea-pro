package ai

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// jsonClient 用固定的响应体应答，每个请求先交给 check
func jsonClient(check func(*http.Request), body func(*http.Request) string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if check != nil {
			check(r)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body(r))), Request: r}, nil
	})}
}

// TestAggregatorRequests 确认对话与模型列表都发往对应平台并带上 Bearer 鉴权，且不附带来源标识。
func TestAggregatorRequests(t *testing.T) {
	for id, baseURL := range map[string]string{
		"trustedrouter": "https://api.trustedrouter.com/v1",
		"openrouter":    "https://openrouter.ai/api/v1",
		"martllm":       "https://api.martllm.com/v1",
	} {
		t.Run(id, func(t *testing.T) {
			var urls []string
			client := jsonClient(func(r *http.Request) {
				urls = append(urls, r.Method+" "+r.URL.String())
				if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
					t.Errorf("%s: Authorization = %q", r.URL, got)
				}
				for _, name := range []string{"X-Title", "HTTP-Referer", "Referer"} {
					if got := r.Header.Values(name); len(got) > 0 {
						t.Errorf("%s: 不应发送 %s: %q", r.URL, name, got)
					}
				}
			}, func(r *http.Request) string {
				if r.Method == http.MethodGet {
					return `{"data":[{"id":"openai/gpt-4o-mini"},{"id":"voyage/rerank-3"}]}`
				}
				return `{"choices":[{"message":{"content":"ok"}}]}`
			})

			provider, info, err := NewProvider(id)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(info.APIKeyURL, "?") {
				t.Errorf("APIKeyURL 不应带参数: %s", info.APIKeyURL)
			}
			text, err := provider.Chat(context.Background(), ChatRequest{Model: "openai/gpt-4o-mini", Prompt: "hi", MaxTokens: 80}, "test-key", client)
			if err != nil || text != "ok" {
				t.Fatalf("Chat = %q, %v", text, err)
			}
			models, err := provider.ListModels(context.Background(), "test-key", client)
			if err != nil || !slices.Equal(models, []string{"openai/gpt-4o-mini"}) {
				t.Fatalf("ListModels = %v, %v", models, err)
			}
			want := []string{"POST " + baseURL + "/chat/completions", "GET " + baseURL + "/models"}
			if !slices.Equal(urls, want) {
				t.Errorf("requests = %v, want %v", urls, want)
			}
		})
	}
}

// TestListModelsKeepsTextChatModels 每一行是平台返回的一个模型，以及它是否应出现在列表中。
func TestListModelsKeepsTextChatModels(t *testing.T) {
	const chatEndpoints = `["/api/v1/chat/completions","/api/v1/responses"]`
	for _, tc := range []struct {
		name, model string
		want        bool
	}{
		{"没有扩展字段的对话模型", `{"id":"gpt-4o-mini"}`, true},
		{"没有扩展字段，按关键词排除", `{"id":"text-embedding-3-large"}`, false},
		{"名字含 search 的文本模型", `{"id":"nousresearch/hermes-4-70b","architecture":{"input_modalities":["text"],"output_modalities":["text"]}}`, true},
		{"仅声明支持对话时优先于关键词", `{"id":"nousresearch/hermes-4-70b","trustedrouter":{"supports_chat":true}}`, true},
		{"仅提供对话接口时优先于关键词", `{"id":"nousresearch/hermes-4-70b","endpoints":` + chatEndpoints + `}`, true},
		{"输出类型格式异常仍保留对话声明", `{"id":"nousresearch/hermes-4-70b","trustedrouter":{"supports_chat":true},"architecture":{"output_modalities":"text"}}`, true},
		{"对话接口不能覆盖非文本输入", `{"id":"vendor/listen","endpoints":` + chatEndpoints + `,"architecture":{"input_modalities":["audio"]}}`, false},
		{"支持对话不能覆盖非文本输出", `{"id":"vendor/draw","trustedrouter":{"supports_chat":true},"architecture":{"output_modalities":["image"]}}`, false},
		{"无有效对话声明时仍按关键词排除", `{"id":"vendor/rerank","trustedrouter":{"supports_chat":null},"endpoints":[]}`, false},
		{"同时输出文本和图片的 Auto 路由", `{"id":"openrouter/auto","architecture":{"input_modalities":["text","image"],"output_modalities":["text","image"]},"endpoints":` + chatEndpoints + `}`, true},
		{"只支持批处理", `{"id":"vendor/chat-batch","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"endpoints":["/api/v1/batches"]}`, false},
		{"输出文本但声明不支持对话", `{"id":"trustedrouter/advisor","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"trustedrouter":{"supports_chat":false}}`, false},
		{"声明支持对话", `{"id":"vendor/chat","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"trustedrouter":{"supports_chat":true}}`, true},
		{"没有 supports_chat 不等于 false", `{"id":"vendor/chat","trustedrouter":{"provider":"vendor"}}`, true},
		{"supports_chat 为 null 不等于 false", `{"id":"vendor/chat","trustedrouter":{"supports_chat":null}}`, true},
		{"只输出图片", `{"id":"midjourney/niji-8","architecture":{"output_modalities":["image"]}}`, false},
		{"不接受文本输入", `{"id":"vendor/listen","architecture":{"input_modalities":["audio"],"output_modalities":["text"]}}`, false},
		{"architecture 是字符串", `{"id":"chat","architecture":"transformer"}`, true},
		{"architecture 是字符串时仍按关键词排除", `{"id":"voyage/rerank-3","architecture":"transformer"}`, false},
		{"输出类型是字符串，输入类型仍然有效", `{"id":"vendor/listen","architecture":{"input_modalities":["audio"],"output_modalities":"text"}}`, false},
		{"endpoints 和 trustedrouter 格式不符", `{"id":"vendor/chat","endpoints":{"chat":true},"trustedrouter":"yes"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 后面的模型必须始终返回：前一个模型的任何字段都不能影响整个列表
			body := `{"data":[` + tc.model + `,{"id":"other-chat"}]}`
			provider := NewOpenAICompatibleProvider("https://example.com/v1")
			models, err := provider.ListModels(context.Background(), "test-key", jsonClient(nil, func(*http.Request) string { return body }))
			if err != nil {
				t.Fatal(err)
			}
			if got := len(models) == 2; got != tc.want || !slices.Contains(models, "other-chat") {
				t.Errorf("ListModels = %v，期望包含该模型: %v", models, tc.want)
			}
		})
	}
}

// TestListModelsRejectsMalformedResponse 顶层结构不对时仍然报错
func TestListModelsRejectsMalformedResponse(t *testing.T) {
	for _, body := range []string{`{"data":"none"}`, `not json`, `{"data":[{"id":1}]}`} {
		_, err := NewOpenAICompatibleProvider("https://example.com/v1").ListModels(context.Background(), "test-key", jsonClient(nil, func(*http.Request) string { return body }))
		if err == nil {
			t.Errorf("%s: 期望报错", body)
		}
	}
}
