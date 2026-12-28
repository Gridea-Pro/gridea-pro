package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

// openAICompatProvider OpenAI 兼容协议适配器
// 适用于：OpenAI / GLM / Deepseek / Kimi / 小米 / Mistral / Groq /
// 豆包 / 通义千问 / OpenRouter / TrustedRouter / MartLLM / xAI 等
type openAICompatProvider struct {
	baseURL string
}

type openAIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIChatRequest struct {
	Model       string              `json:"model"`
	Messages    []openAIChatMessage `json:"messages"`
	Temperature float64             `json:"temperature"`
	MaxTokens   int                 `json:"max_tokens"`
}

type openAIChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type openAIModelListResponse struct {
	Data []openAIModel `json:"data"`
}

// openAIModel 公共解析只依赖 id。其余是部分平台才有的扩展字段，
// 保留原始 JSON 由 supportsTextChat 逐个解析，格式不符时不影响整个列表。
type openAIModel struct {
	ID            string          `json:"id"`
	Architecture  json.RawMessage `json:"architecture"`  // OpenRouter / TrustedRouter：输入输出类型
	Endpoints     json.RawMessage `json:"endpoints"`     // OpenRouter：可用的接口路径
	TrustedRouter json.RawMessage `json:"trustedrouter"` // TrustedRouter：supports_chat
}

// supportsTextChat 判断模型能否用于文本对话。
//
// 明确的能力限制优先；缺少输出类型时，仍可依据对话声明判断，再退回关键词过滤。
func (m openAIModel) supportsTextChat() bool {
	hasChat := false
	var endpoints []string
	if json.Unmarshal(m.Endpoints, &endpoints) == nil && len(endpoints) > 0 {
		if !slices.ContainsFunc(endpoints, func(e string) bool { return strings.HasSuffix(e, "/chat/completions") }) {
			return false
		}
		hasChat = true
	}

	// 用指针区分「没有声明」和「明确为 false」
	var ext struct {
		SupportsChat *bool `json:"supports_chat"`
	}
	if json.Unmarshal(m.TrustedRouter, &ext) == nil && ext.SupportsChat != nil {
		if !*ext.SupportsChat {
			return false
		}
		hasChat = true
	}

	var arch map[string]json.RawMessage
	_ = json.Unmarshal(m.Architecture, &arch)
	if input := modalities(arch["input_modalities"]); len(input) > 0 && !slices.Contains(input, "text") {
		return false
	}
	if output := modalities(arch["output_modalities"]); len(output) > 0 {
		return slices.Contains(output, "text")
	}
	return hasChat || len(filterChatModels([]string{m.ID})) > 0
}

// modalities 解析输入/输出类型列表；缺失或不是字符串数组时返回 nil
func modalities(raw json.RawMessage) []string {
	var list []string
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	return list
}

func (p *openAICompatProvider) Chat(ctx context.Context, req ChatRequest, apiKey string, httpClient *http.Client) (string, error) {
	if httpClient == nil {
		httpClient = defaultHTTPClient()
	}

	body := openAIChatRequest{
		Model:       req.Model,
		Messages:    []openAIChatMessage{{Role: "user", Content: req.Prompt}},
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	}
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("请求构建失败: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("请求创建失败: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("响应读取失败: %w", err)
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		return "", errors.New("[UPSTREAM_429] 模型服务繁忙")
	}

	var chatResp openAIChatResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil {
		return "", fmt.Errorf("响应解析失败: %w", err)
	}
	if chatResp.Error != nil {
		return "", fmt.Errorf("API 错误: %s", chatResp.Error.Message)
	}
	if len(chatResp.Choices) == 0 {
		return "", errors.New("模型未返回结果")
	}
	return chatResp.Choices[0].Message.Content, nil
}

func (p *openAICompatProvider) ListModels(ctx context.Context, apiKey string, httpClient *http.Client) ([]string, error) {
	if httpClient == nil {
		httpClient = defaultHTTPClient()
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var listResp openAIModelListResponse
	if err := json.Unmarshal(respBytes, &listResp); err != nil {
		return nil, fmt.Errorf("响应解析失败: %w", err)
	}
	models := make([]string, 0, len(listResp.Data))
	for _, m := range listResp.Data {
		if m.ID != "" && m.supportsTextChat() {
			models = append(models, m.ID)
		}
	}
	return models, nil
}
