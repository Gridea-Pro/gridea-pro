package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const seeAPIBase = "https://s.ee/api/v1"

// imageHostingClient 带超时：默认客户端没有超时，网络卡住时编辑器的插图会一直挂着。
var imageHostingClient = &http.Client{Timeout: 60 * time.Second}

type ImageHostingService struct {
	repo domain.ImageHostingRepository
	// baseURL 仅供测试替换为本地假服务；为空时用 S.EE
	baseURL string
}

func (s *ImageHostingService) apiBase() string {
	if s.baseURL != "" {
		return s.baseURL
	}
	return seeAPIBase
}

func NewImageHostingService(repo domain.ImageHostingRepository) *ImageHostingService {
	return &ImageHostingService{repo: repo}
}

func (s *ImageHostingService) GetSetting() (*domain.ImageHostingSetting, error) {
	return s.repo.GetSetting()
}

func (s *ImageHostingService) SaveSetting(setting *domain.ImageHostingSetting) error {
	return s.repo.SaveSetting(setting)
}

// Enabled 是否开启了图床且配置了密钥——两者都满足时，编辑器插入的图片改传图床。
func (s *ImageHostingService) Enabled() bool {
	setting, err := s.repo.GetSetting()
	return err == nil && setting != nil && setting.Enabled && setting.APIKey != ""
}

// Upload 上传本地文件到图床。
func (s *ImageHostingService) Upload(filePath string) (*domain.ImageHostingFile, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer file.Close()
	return s.UploadReader(filepath.Base(filePath), file)
}

// UploadReader 上传图片数据到图床（粘贴、拖拽的图片没有文件路径）。
//
// 成功的判定必须同时满足：HTTP 2xx、响应体是合法 JSON、接口没有报错、返回的网址非空。
// 任一不满足都返回带原因的错误，杜绝把零值结果当成功、在正文里插入空图片。
func (s *ImageHostingService) UploadReader(name string, r io.Reader) (*domain.ImageHostingFile, error) {
	setting, err := s.repo.GetSetting()
	if err != nil {
		return nil, err
	}
	if setting.APIKey == "" {
		return nil, fmt.Errorf("API 密钥未配置")
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(part, r); err != nil {
		return nil, fmt.Errorf("读取图片失败: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", s.apiBase()+"/file/upload", body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", setting.APIKey)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := imageHostingClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("上传请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取图床响应失败: %w", err)
	}

	var result domain.ImageHostingUploadResponse
	jsonErr := json.Unmarshal(respBody, &result)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		if jsonErr == nil && result.Message != "" {
			return nil, fmt.Errorf("图床返回错误（HTTP %d）: %s", resp.StatusCode, result.Message)
		}
		return nil, fmt.Errorf("图床返回错误（HTTP %d）", resp.StatusCode)
	}
	if jsonErr != nil {
		return nil, fmt.Errorf("图床响应无法解析: %w", jsonErr)
	}
	// 接口用 code=200 或 success=true 表示成功；两者都没有、或 code 是其他值即为失败
	if !(result.Code == 200 || (result.Code == 0 && result.Success)) {
		msg := result.Message
		if msg == "" {
			msg = fmt.Sprintf("错误码 %d", result.Code)
		}
		return nil, fmt.Errorf("上传失败: %s", msg)
	}
	if result.Data.URL == "" {
		return nil, fmt.Errorf("上传失败: 图床没有返回图片网址")
	}
	return &result.Data, nil
}

func (s *ImageHostingService) List(page int) (*domain.ImageHostingListResponse, error) {
	setting, err := s.repo.GetSetting()
	if err != nil {
		return nil, err
	}
	if setting.APIKey == "" {
		return nil, fmt.Errorf("API 密钥未配置")
	}

	url := s.apiBase() + "/files"
	if page > 0 {
		url += "?page=" + strconv.Itoa(page)
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", setting.APIKey)

	resp, err := imageHostingClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取文件列表失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result domain.ImageHostingListResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, err
	}

	if !result.Success && result.Code != 0 && result.Code != 200 {
		return nil, fmt.Errorf("获取失败: %s", result.Message)
	}

	return &result, nil
}

func (s *ImageHostingService) Delete(hash string) error {
	setting, err := s.repo.GetSetting()
	if err != nil {
		return err
	}
	if setting.APIKey == "" {
		return fmt.Errorf("API 密钥未配置")
	}

	req, err := http.NewRequest("GET", s.apiBase()+"/file/delete/"+hash, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", setting.APIKey)

	resp, err := imageHostingClient.Do(req)
	if err != nil {
		return fmt.Errorf("删除请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var result domain.ImageHostingDeleteResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return err
	}

	if !result.Success {
		return fmt.Errorf("删除失败: %s", result.Message)
	}

	return nil
}

func (s *ImageHostingService) UploadFromFrontend(files []domain.UploadedFile) ([]string, error) {
	var urls []string
	for _, f := range files {
		result, err := s.Upload(f.Path)
		if err != nil {
			return nil, fmt.Errorf("上传 %s 失败: %w", f.Name, err)
		}
		urls = append(urls, result.URL)
	}
	return urls, nil
}
