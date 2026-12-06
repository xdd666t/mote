package boundless

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

const (
	defaultBoundlessReleaseAPI  = "https://api.github.com/repos/xdd666t/boundless/releases/latest"
	defaultBoundlessReleasePage = "https://github.com/xdd666t/boundless/releases/latest"
	defaultBoundlessDownloadDir = "https://github.com/xdd666t/boundless/releases/download"
)

type releaseAssetInfo struct {
	DownloadURL  string
	SHA256       string
	TagName      string
	Version      string
	ReleaseNotes string
	ReleaseURL   string
	PublishedAt  string
	SizeBytes    int64
}

func candidateDownloadURLs(rawURL, mirrorPrefix string) []string {
	clean := strings.TrimSpace(rawURL)
	if clean == "" {
		return nil
	}
	prefix := strings.TrimRight(strings.TrimSpace(mirrorPrefix), "/")
	if prefix != "" && strings.HasPrefix(clean, "https://github.com/") {
		return []string{prefix + "/" + clean, clean}
	}
	return []string{clean}
}

func resolveLatestReleaseAsset(ctx context.Context, client *http.Client, mirrorPrefix string) (releaseAssetInfo, error) {
	customAPI := strings.TrimSpace(os.Getenv("BOUNDLESS_RELEASE_API"))
	apiURL := customAPI
	if apiURL == "" {
		apiURL = defaultBoundlessReleaseAPI
	}
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}

	info, statusCode, apiErr := fetchReleaseFromAPI(ctx, client, apiURL, mirrorPrefix)
	if apiErr == nil {
		return info, nil
	}
	// 当未指定自定义测试 API 且 GitHub API 遭遇限流 (403/429) 或直连网络受限时，回退至 releases/latest 跳转探测（免 API 限流且兼容镜像）。
	if customAPI == "" && (statusCode == http.StatusForbidden || statusCode == http.StatusTooManyRequests || statusCode == 0) {
		if fbInfo, fbErr := fetchReleaseFromRedirect(ctx, client, mirrorPrefix); fbErr == nil {
			return fbInfo, nil
		}
	}
	return releaseAssetInfo{}, apiErr
}

func fetchReleaseFromAPI(ctx context.Context, client *http.Client, apiURL, mirrorPrefix string) (releaseAssetInfo, int, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return releaseAssetInfo{}, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Mote-Boundless-Installer/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return releaseAssetInfo{}, 0, fmt.Errorf("查询无界最新发行版失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return releaseAssetInfo{}, resp.StatusCode, fmt.Errorf("远程 GitHub Releases 尚未发布无界正式资产")
	}
	if resp.StatusCode != http.StatusOK {
		return releaseAssetInfo{}, resp.StatusCode, fmt.Errorf("查询无界发行版失败 (HTTP %d)", resp.StatusCode)
	}
	var payload struct {
		TagName     string `json:"tag_name"`
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&payload); err != nil {
		return releaseAssetInfo{}, resp.StatusCode, fmt.Errorf("解析无界发行版清单失败: %w", err)
	}

	targetSuffix := strings.ToLower(fmt.Sprintf("-%s-%s.zip", runtime.GOOS, runtime.GOARCH))
	var zipName, zipURL, shaURL string
	var zipSize int64
	for _, asset := range payload.Assets {
		lower := strings.ToLower(strings.TrimSpace(asset.Name))
		if strings.HasPrefix(lower, "boundless-pack-") && strings.HasSuffix(lower, targetSuffix) {
			zipName = asset.Name
			zipURL = strings.TrimSpace(asset.BrowserDownloadURL)
			zipSize = asset.Size
			break
		}
	}
	if zipURL == "" {
		return releaseAssetInfo{}, resp.StatusCode, fmt.Errorf("无界发行版 %s 缺少当前平台 (%s/%s) 扩展包", payload.TagName, runtime.GOOS, runtime.GOARCH)
	}
	wantShaName := strings.ToLower(zipName + ".sha256")
	for _, asset := range payload.Assets {
		if strings.ToLower(strings.TrimSpace(asset.Name)) == wantShaName {
			shaURL = strings.TrimSpace(asset.BrowserDownloadURL)
			break
		}
	}
	expectedSHA := fetchSHA256FromURLs(reqCtx, client, candidateDownloadURLs(shaURL, mirrorPrefix))
	return releaseAssetInfo{
		DownloadURL:  zipURL,
		SHA256:       expectedSHA,
		TagName:      payload.TagName,
		Version:      normalizeSemver(payload.TagName),
		ReleaseNotes: strings.TrimSpace(payload.Body),
		ReleaseURL:   strings.TrimSpace(payload.HTMLURL),
		PublishedAt:  strings.TrimSpace(payload.PublishedAt),
		SizeBytes:    zipSize,
	}, resp.StatusCode, nil
}

func fetchReleaseFromRedirect(ctx context.Context, baseClient *http.Client, mirrorPrefix string) (releaseAssetInfo, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	noRedirect := &http.Client{
		Transport: baseClient.Transport,
		Timeout:   12 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	releasePage := strings.TrimSpace(os.Getenv("BOUNDLESS_RELEASE_PAGE"))
	if releasePage == "" {
		releasePage = defaultBoundlessReleasePage
	}
	downloadBase := strings.TrimRight(strings.TrimSpace(os.Getenv("BOUNDLESS_DOWNLOAD_BASE")), "/")
	if downloadBase == "" {
		downloadBase = defaultBoundlessDownloadDir
	}

	var tag string
	for _, candidate := range candidateDownloadURLs(releasePage, mirrorPrefix) {
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, candidate, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mote-Boundless-Installer/1.0")
		resp, err := noRedirect.Do(req)
		if err != nil {
			continue
		}
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		_ = resp.Body.Close()
		if idx := strings.LastIndex(loc, "/releases/tag/"); idx >= 0 {
			tag = strings.Trim(loc[idx+len("/releases/tag/"):], "/ ")
			if q := strings.IndexByte(tag, '?'); q >= 0 {
				tag = tag[:q]
			}
			if tag != "" {
				break
			}
		}
	}
	if tag == "" {
		return releaseAssetInfo{}, errors.New("无法通过重定向识别无界最新发行版标签")
	}

	ver := normalizeSemver(tag)
	zipName := fmt.Sprintf("boundless-pack-%s-%s-%s.zip", ver, runtime.GOOS, runtime.GOARCH)
	zipURL := fmt.Sprintf("%s/%s/%s", downloadBase, url.PathEscape(tag), zipName)
	shaURL := zipURL + ".sha256"
	expectedSHA := fetchSHA256FromURLs(reqCtx, baseClient, candidateDownloadURLs(shaURL, mirrorPrefix))
	return releaseAssetInfo{
		DownloadURL: zipURL,
		SHA256:      expectedSHA,
		TagName:     tag,
		Version:     ver,
		ReleaseURL:  fmt.Sprintf("https://github.com/xdd666t/boundless/releases/tag/%s", url.PathEscape(tag)),
	}, nil
}

func fetchSHA256FromURLs(ctx context.Context, client *http.Client, urls []string) string {
	for _, u := range urls {
		if strings.TrimSpace(u) == "" {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mote-Boundless-Installer/1.0")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		var sha string
		if resp.StatusCode == http.StatusOK {
			if body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024)); readErr == nil {
				fields := strings.Fields(string(body))
				if len(fields) > 0 && len(fields[0]) == 64 {
					sha = strings.ToLower(fields[0])
				}
			}
		}
		_ = resp.Body.Close()
		if sha != "" {
			return sha
		}
	}
	return ""
}
