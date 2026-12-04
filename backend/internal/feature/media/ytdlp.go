package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/process"
)

type YTDLPFormatOption struct {
	FormatID      string  `json:"formatId"`
	Ext           string  `json:"ext"`
	Resolution    string  `json:"resolution"`
	Height        int     `json:"height"`
	FPS           float64 `json:"fps"`
	VCodec        string  `json:"vcodec"`
	ACodec        string  `json:"acodec"`
	FilesizeBytes int64   `json:"filesizeBytes"`
	TBR           float64 `json:"tbr"`
	Note          string  `json:"note"`
	HasVideo      bool    `json:"hasVideo"`
	HasAudio      bool    `json:"hasAudio"`
}

type YTDLPPlaylistItem struct {
	Index       int     `json:"index"`
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	DurationSec float64 `json:"durationSec"`
	URL         string  `json:"url"`
}

type YTDLPProbeRequest struct {
	URL            string `json:"url"`
	CookiesBrowser string `json:"cookiesBrowser"` // "" | "edge" | "chrome" | "firefox"
	ProxyURL       string `json:"proxyUrl"`
}

type YTDLPProbeResult struct {
	URL             string              `json:"url"`
	Title           string              `json:"title"`
	Uploader        string              `json:"uploader"`
	DurationSec     float64             `json:"durationSec"`
	Thumbnail       string              `json:"thumbnail"`
	WebpageURL      string              `json:"webpageUrl"`
	IsPlaylist      bool                `json:"isPlaylist"`
	Formats         []YTDLPFormatOption `json:"formats"`
	Subtitles       []string            `json:"subtitles"`
	PlaylistEntries []YTDLPPlaylistItem `json:"playlistEntries"`
}

type YTDLPDownloadRequest struct {
	URL            string `json:"url"`
	OutputDir      string `json:"outputDir"`
	Mode           string `json:"mode"`     // "best_video" | "1080p" | "720p" | "audio_mp3" | "audio_flac" | "custom_format"
	FormatID       string `json:"formatId"` // 当指定具体清晰度流时自动与最佳音频合流
	PlaylistItems  string `json:"playlistItems"`
	CookiesBrowser string `json:"cookiesBrowser"`
	ProxyURL       string `json:"proxyUrl"`
	Subtitles      bool   `json:"subtitles"`
	EmbedThumbnail bool   `json:"embedThumbnail"`
}

// ProbeYTDLP 真实解析视频封面、清晰度格式矩阵、字幕语种与播放列表分集。
func (r *Runtime) ProbeYTDLP(ctx context.Context, req YTDLPProbeRequest) (YTDLPProbeResult, error) {
	ytBin, ok := r.lookup("yt-dlp")
	if !ok {
		return YTDLPProbeResult{}, fmt.Errorf("尚未安装 yt-dlp 引擎，请前往引擎中心一键拉取")
	}
	trimmed := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return YTDLPProbeResult{}, fmt.Errorf("请输入合法的 http/https 视频链接")
	}

	args := []string{"--dump-single-json", "--flat-playlist", "--no-warnings"}
	if b := normalizeCookiesBrowser(req.CookiesBrowser); b != "" {
		args = append(args, "--cookies-from-browser", b)
	}
	if p := strings.TrimSpace(req.ProxyURL); p != "" {
		args = append(args, "--proxy", p)
	}
	args = append(args, trimmed)

	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := process.RunOneShot(c, process.StartOptions{
		Name:       "yt-dlp-probe",
		Executable: ytBin,
		Args:       args,
	})
	if err != nil {
		return YTDLPProbeResult{}, fmt.Errorf("解析视频链接失败: %w (%s)", err, tailLine(out))
	}

	var payload struct {
		Type       string  `json:"_type"`
		Title      string  `json:"title"`
		Uploader   string  `json:"uploader"`
		Channel    string  `json:"channel"`
		Duration   float64 `json:"duration"`
		Thumbnail  string  `json:"thumbnail"`
		WebpageURL string  `json:"webpage_url"`
		Formats    []struct {
			FormatID       string  `json:"format_id"`
			Ext            string  `json:"ext"`
			Resolution     string  `json:"resolution"`
			Height         int     `json:"height"`
			FPS            float64 `json:"fps"`
			VCodec         string  `json:"vcodec"`
			ACodec         string  `json:"acodec"`
			Filesize       int64   `json:"filesize"`
			FilesizeApprox int64   `json:"filesize_approx"`
			TBR            float64 `json:"tbr"`
			FormatNote     string  `json:"format_note"`
		} `json:"formats"`
		Subtitles map[string]any `json:"subtitles"`
		Entries   []struct {
			ID       string  `json:"id"`
			Title    string  `json:"title"`
			Duration float64 `json:"duration"`
			URL      string  `json:"url"`
		} `json:"entries"`
	}
	if unmarshalErr := json.Unmarshal([]byte(out), &payload); unmarshalErr != nil {
		return YTDLPProbeResult{}, fmt.Errorf("解析 yt-dlp JSON 响应失败: %w", unmarshalErr)
	}

	formats := make([]YTDLPFormatOption, 0, len(payload.Formats))
	for _, f := range payload.Formats {
		hasV := f.VCodec != "" && f.VCodec != "none"
		hasA := f.ACodec != "" && f.ACodec != "none"
		if !hasV && !hasA {
			continue
		}
		sz := f.Filesize
		if sz <= 0 {
			sz = f.FilesizeApprox
		}
		resLabel := f.Resolution
		if !hasV {
			resLabel = "纯音频"
		} else if resLabel == "" && f.Height > 0 {
			resLabel = fmt.Sprintf("%dp", f.Height)
		}
		formats = append(formats, YTDLPFormatOption{
			FormatID:      f.FormatID,
			Ext:           f.Ext,
			Resolution:    resLabel,
			Height:        f.Height,
			FPS:           f.FPS,
			VCodec:        f.VCodec,
			ACodec:        f.ACodec,
			FilesizeBytes: sz,
			TBR:           f.TBR,
			Note:          f.FormatNote,
			HasVideo:      hasV,
			HasAudio:      hasA,
		})
	}
	sort.Slice(formats, func(i, j int) bool {
		if formats[i].HasVideo != formats[j].HasVideo {
			return formats[i].HasVideo
		}
		if formats[i].Height != formats[j].Height {
			return formats[i].Height > formats[j].Height
		}
		return formats[i].TBR > formats[j].TBR
	})

	subs := make([]string, 0, len(payload.Subtitles))
	for lang := range payload.Subtitles {
		subs = append(subs, lang)
	}
	sort.Strings(subs)

	entries := make([]YTDLPPlaylistItem, 0, len(payload.Entries))
	for idx, ent := range payload.Entries {
		entries = append(entries, YTDLPPlaylistItem{
			Index:       idx + 1,
			ID:          ent.ID,
			Title:       ent.Title,
			DurationSec: ent.Duration,
			URL:         ent.URL,
		})
	}
	uploader := payload.Uploader
	if uploader == "" {
		uploader = payload.Channel
	}
	return YTDLPProbeResult{
		URL:             trimmed,
		Title:           payload.Title,
		Uploader:        uploader,
		DurationSec:     payload.Duration,
		Thumbnail:       payload.Thumbnail,
		WebpageURL:      payload.WebpageURL,
		IsPlaylist:      payload.Type == "playlist" || len(entries) > 1,
		Formats:         formats,
		Subtitles:       subs,
		PlaylistEntries: entries,
	}, nil
}

var ytdlpPctRe = regexp.MustCompile(`(\d{1,3}(?:\.\d+)?)%`)

// SubmitYTDLPDownload 提交后台视频/音频/播放列表/字幕下载，支持浏览器 Cookie 与代理，自动配合 FFmpeg 合流。
func (r *Runtime) SubmitYTDLPDownload(req YTDLPDownloadRequest) (jobs.JobRecord, error) {
	ytBin, ok := r.lookup("yt-dlp")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 yt-dlp 引擎，请前往引擎中心一键拉取")
	}
	trimmed := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return jobs.JobRecord{}, fmt.Errorf("请输入合法的 http/https 链接")
	}
	outDir := strings.TrimSpace(req.OutputDir)
	if outDir == "" {
		home, _ := os.UserHomeDir()
		outDir = filepath.Join(home, "Downloads")
	}
	_ = os.MkdirAll(outDir, 0o755)

	return r.jobManager.Submit("media.ytdlp", "yt-dlp 下载 · "+trimmed, func(ctx context.Context, report jobs.Reporter) (string, error) {
		args := []string{"--newline", "-P", outDir}
		if strings.TrimSpace(req.PlaylistItems) != "" {
			args = append(args, "--playlist-items", strings.TrimSpace(req.PlaylistItems))
		} else {
			args = append(args, "--no-playlist")
		}
		if ffBin, ffOK := r.lookup("ffmpeg"); ffOK {
			args = append(args, "--ffmpeg-location", filepath.Dir(ffBin))
		}
		if b := normalizeCookiesBrowser(req.CookiesBrowser); b != "" {
			args = append(args, "--cookies-from-browser", b)
		}
		if p := strings.TrimSpace(req.ProxyURL); p != "" {
			args = append(args, "--proxy", p)
		}

		if fid := strings.TrimSpace(req.FormatID); fid != "" && req.Mode == "custom_format" {
			args = append(args, "-f", fid+"+bestaudio/"+fid, "--merge-output-format", "mp4")
		} else {
			switch req.Mode {
			case "audio_mp3":
				args = append(args, "-x", "--audio-format", "mp3", "--audio-quality", "0")
			case "audio_flac":
				args = append(args, "-x", "--audio-format", "flac")
			case "720p":
				args = append(args, "-f", "bestvideo[height<=720]+bestaudio/best[height<=720]", "--merge-output-format", "mp4")
			case "1080p":
				args = append(args, "-f", "bestvideo[height<=1080]+bestaudio/best[height<=1080]", "--merge-output-format", "mp4")
			default:
				args = append(args, "-f", "bestvideo+bestaudio/best", "--merge-output-format", "mp4")
			}
		}
		if req.Subtitles {
			args = append(args, "--write-subs", "--sub-langs", "zh.*,en.*")
		}
		if req.EmbedThumbnail {
			args = append(args, "--embed-thumbnail")
		}
		args = append(args, trimmed)

		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "yt-dlp",
			Executable: ytBin,
			Args:       args,
			OnLine: func(line string) {
				if m := ytdlpPctRe.FindStringSubmatch(line); len(m) > 1 {
					if pct, pErr := strconv.ParseFloat(m[1], 64); pErr == nil {
						report(min(98, int(pct)), "流媒体下载中", strings.TrimSpace(line))
					}
				}
			},
		})
		if err != nil {
			return "", fmt.Errorf("yt-dlp 下载失败: %w (%s)", err, tailLine(out))
		}
		return outDir, nil
	}), nil
}

func normalizeCookiesBrowser(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "edge", "chrome", "firefox", "brave", "chromium":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}
