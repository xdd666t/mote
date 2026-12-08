package cli

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type githubReleaseAsset struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type githubReleaseResponse struct {
	ID        int64                `json:"id"`
	HTMLURL   string               `json:"html_url"`
	UploadURL string               `json:"upload_url"`
	Assets    []githubReleaseAsset `json:"assets"`
}

func newGitHubHTTPClients() (apiClient *http.Client, uploadClient *http.Client) {
	apiClient = &http.Client{Timeout: 60 * time.Second}

	// 资产上传客户端强制使用 HTTP/1.1，禁用 HTTP/2 多路复用，规避 uploads.github.com 大文件流式上传时的 RST_STREAM / unexpected EOF。
	uploadTransport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		TLSNextProto:          make(map[string]func(string, *tls.Conn) http.RoundTripper),
		ResponseHeaderTimeout: 300 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}
	uploadClient = &http.Client{
		Transport: uploadTransport,
		Timeout:   15 * time.Minute,
	}
	return apiClient, uploadClient
}

func fetchGitHubReleaseAssets(client *http.Client, owner, repo string, releaseID int64, token string) ([]githubReleaseAsset, error) {
	reqURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/%d/assets?per_page=100", owner, repo, releaseID)
	var assets []githubReleaseAsset
	if err := doGitHubJSONRequest(client, http.MethodGet, reqURL, token, nil, &assets); err != nil {
		return nil, err
	}
	return assets, nil
}

func deleteGitHubReleaseAsset(client *http.Client, owner, repo string, assetID int64, token string) error {
	delURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/assets/%d", owner, repo, assetID)
	return doGitHubJSONRequest(client, http.MethodDelete, delURL, token, nil, nil)
}

func upsertGitHubRelease(
	client *http.Client,
	owner, repo, token, tag, name, body, targetCommitish string,
	draft, prerelease bool,
) (*githubReleaseResponse, error) {
	byTagURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", owner, repo, url.PathEscape(tag))
	var existing githubReleaseResponse
	if err := doGitHubJSONRequest(client, http.MethodGet, byTagURL, token, nil, &existing); err == nil && existing.ID > 0 {
		patchURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/%d", owner, repo, existing.ID)
		payload := map[string]any{
			"tag_name":   tag,
			"name":       name,
			"body":       body,
			"draft":      draft,
			"prerelease": prerelease,
		}
		var updated githubReleaseResponse
		if err := doGitHubJSONRequest(client, http.MethodPatch, patchURL, token, payload, &updated); err != nil {
			return nil, err
		}
		return &updated, nil
	}

	createURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases", owner, repo)
	payload := buildCreateReleasePayload(tag, name, body, targetCommitish, draft, prerelease)
	var created githubReleaseResponse
	if err := doGitHubJSONRequest(client, http.MethodPost, createURL, token, payload, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// buildCreateReleasePayload 构造创建 Release 的请求体；targetCommitish 非空时显式指定 tag 落点提交，
// 避免 GitHub 默认把新 tag 打在远端默认分支的旧 HEAD 上（封版提交尚未推送时 tag 与 version.properties 不一致，触发云端 Release 流水线版本校验失败）。
func buildCreateReleasePayload(tag, name, body, targetCommitish string, draft, prerelease bool) map[string]any {
	payload := map[string]any{
		"tag_name":   tag,
		"name":       name,
		"body":       body,
		"draft":      draft,
		"prerelease": prerelease,
	}
	if c := strings.TrimSpace(targetCommitish); c != "" {
		payload["target_commitish"] = c
	}
	return payload
}

func doGitHubJSONRequest(client *http.Client, method, reqURL, token string, payload any, out any) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, reqURL, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

func uploadGitHubReleaseAssetWithRetry(
	apiClient *http.Client,
	uploadClient *http.Client,
	owner, repo string,
	releaseID int64,
	uploadURLTemplate, token, filePath string,
	overwriteExisting bool,
) error {
	baseUploadURL := uploadURLTemplate
	if idx := strings.Index(baseUploadURL, "{"); idx > 0 {
		baseUploadURL = baseUploadURL[:idx]
	}
	fileName := filepath.Base(filePath)
	fullURL := fmt.Sprintf("%s?name=%s", baseUploadURL, url.QueryEscape(fileName))

	stat, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	expectedSize := stat.Size()

	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		assets, listErr := fetchGitHubReleaseAssets(apiClient, owner, repo, releaseID, token)
		if listErr == nil {
			for _, a := range assets {
				if a.Name == fileName {
					if !overwriteExisting && a.Size == expectedSize {
						fmt.Printf("[publish-release] 资产 %s 已完整存在于 GitHub (大小一致: %d 字节)，跳过重复传输\n", fileName, expectedSize)
						return nil
					}
					_ = deleteGitHubReleaseAsset(apiClient, owner, repo, a.ID, token)
					time.Sleep(500 * time.Millisecond)
					break
				}
			}
		}

		f, oErr := os.Open(filePath)
		if oErr != nil {
			return oErr
		}
		req, rErr := http.NewRequest(http.MethodPost, fullURL, f)
		if rErr != nil {
			_ = f.Close()
			return rErr
		}
		req.ContentLength = expectedSize
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		req.Header.Set("Content-Type", "application/octet-stream")

		resp, doErr := uploadClient.Do(req)
		_ = f.Close()

		if doErr == nil {
			respBytes, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
			doErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}

		if freshAssets, aErr := fetchGitHubReleaseAssets(apiClient, owner, repo, releaseID, token); aErr == nil {
			for _, fa := range freshAssets {
				if fa.Name == fileName && fa.Size == expectedSize {
					fmt.Printf("[publish-release] 资产 %s 经远端核验已完整接收 (%d 字节)\n", fileName, expectedSize)
					return nil
				}
			}
		}

		if attempt < maxAttempts {
			backoff := time.Duration(attempt*2) * time.Second
			fmt.Printf("[publish-release] 上传 %s 遇到网络波动 (%v)，等待 %v 后第 %d/%d 次重试...\n", fileName, doErr, backoff, attempt+1, maxAttempts)
			time.Sleep(backoff)
		} else {
			return fmt.Errorf("上传资产 %s 失败 (已重试 %d 次): %w", fileName, maxAttempts, doErr)
		}
	}
	return nil
}
