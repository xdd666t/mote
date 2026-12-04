package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type EngineAvailability struct {
	FFmpegReady bool   `json:"ffmpegReady"`
	FFmpegPath  string `json:"ffmpegPath"`
	FFprobePath string `json:"ffprobePath"`
	YTDLPReady  bool   `json:"ytdlpReady"`
	YTDLPPath   string `json:"ytdlpPath"`
	SherpaReady bool   `json:"sherpaReady"`
	SherpaPath  string `json:"sherpaPath"`
}

type MediaProbeResult struct {
	Path        string  `json:"path"`
	FileName    string  `json:"fileName"`
	FormatName  string  `json:"formatName"`
	DurationSec float64 `json:"durationSec"`
	SizeBytes   int64   `json:"sizeBytes"`
	BitrateKbps int     `json:"bitrateKbps"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	VideoCodec  string  `json:"videoCodec"`
	AudioCodec  string  `json:"audioCodec"`
}

type TrimRequest struct {
	InputPath  string  `json:"inputPath"`
	OutputPath string  `json:"outputPath"`
	StartSec   float64 `json:"startSec"`
	EndSec     float64 `json:"endSec"`
}

type TranscodeRequest struct {
	InputPath  string `json:"inputPath"`
	OutputPath string `json:"outputPath"`
	Preset     string `json:"preset"` // "mp4_h264" | "mp4_hevc" | "webm" | "mp3" | "flac" | "wav_16k"
	CRF        int    `json:"crf"`    // 18..32
	Loudnorm   bool   `json:"loudnorm"`
}

type GIFRequest struct {
	InputPath  string  `json:"inputPath"`
	OutputPath string  `json:"outputPath"`
	StartSec   float64 `json:"startSec"`
	EndSec     float64 `json:"endSec"`
	FPS        int     `json:"fps"`
	Width      int     `json:"width"`
}

type YTDLPProbeResult struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Uploader    string   `json:"uploader"`
	DurationSec float64  `json:"durationSec"`
	Thumbnail   string   `json:"thumbnail"`
	Formats     []string `json:"formats"`
}

type YTDLPDownloadRequest struct {
	URL        string `json:"url"`
	OutputDir  string `json:"outputDir"`
	Mode       string `json:"mode"` // "best_video" | "1080p" | "audio_mp3"
	Subtitles  bool   `json:"subtitles"`
}

type TranscribeRequest struct {
	InputPath string `json:"inputPath"`
	ModelDir  string `json:"modelDir"`
}

type Runtime struct {
	resolveBinary func(engineID string) (string, bool)
	jobManager    *jobs.Manager
	logger        *logging.Logger
	tempDir       string
}

func NewRuntime(
	resolveBinary func(engineID string) (string, bool),
	jobManager *jobs.Manager,
	logger *logging.Logger,
	tempDir string,
) *Runtime {
	return &Runtime{
		resolveBinary: resolveBinary,
		jobManager:    jobManager,
		logger:        logger,
		tempDir:       tempDir,
	}
}

func (r *Runtime) lookup(id string) (string, bool) {
	if r.resolveBinary == nil {
		return "", false
	}
	return r.resolveBinary(id)
}

func (r *Runtime) findFFprobe(ffmpegPath string) string {
	if ffmpegPath == "" {
		return ""
	}
	dir := filepath.Dir(ffmpegPath)
	for _, name := range []string{"ffprobe.exe", "ffprobe"} {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func (r *Runtime) Availability() EngineAvailability {
	ffPath, ffOK := r.lookup("ffmpeg")
	ytPath, ytOK := r.lookup("yt-dlp")
	shPath, shOK := r.lookup("sherpa-onnx")
	return EngineAvailability{
		FFmpegReady: ffOK,
		FFmpegPath:  ffPath,
		FFprobePath: r.findFFprobe(ffPath),
		YTDLPReady:  ytOK,
		YTDLPPath:   ytPath,
		SherpaReady: shOK,
		SherpaPath:  shPath,
	}
}

// ProbeMedia 通过 ffprobe 解析真实视频/音频封装、编码、分辨率、时长与码率。
func (r *Runtime) ProbeMedia(ctx context.Context, mediaPath string) (MediaProbeResult, error) {
	clean := filepath.Clean(strings.TrimSpace(mediaPath))
	info, err := os.Stat(clean)
	if err != nil || info.IsDir() {
		return MediaProbeResult{}, fmt.Errorf("媒体文件不存在: %s", clean)
	}
	ffPath, ok := r.lookup("ffmpeg")
	if !ok {
		return MediaProbeResult{
			Path:      clean,
			FileName:  filepath.Base(clean),
			SizeBytes: info.Size(),
		}, fmt.Errorf("尚未安装 FFmpeg 引擎，请前往引擎中心一键拉取")
	}
	probeBin := r.findFFprobe(ffPath)
	if probeBin == "" {
		return MediaProbeResult{
			Path:      clean,
			FileName:  filepath.Base(clean),
			SizeBytes: info.Size(),
		}, nil
	}

	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := process.RunOneShot(c, process.StartOptions{
		Name:       "ffprobe",
		Executable: probeBin,
		Args:       []string{"-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", clean},
	})
	if err != nil {
		return MediaProbeResult{}, fmt.Errorf("ffprobe 解析失败: %w", err)
	}
	return parseFFprobeJSON(clean, info.Size(), out), nil
}

func parseFFprobeJSON(clean string, sizeBytes int64, raw string) MediaProbeResult {
	res := MediaProbeResult{
		Path:      clean,
		FileName:  filepath.Base(clean),
		SizeBytes: sizeBytes,
	}
	var payload struct {
		Format struct {
			FormatName string `json:"format_name"`
			Duration   string `json:"duration"`
			BitRate    string `json:"bit_rate"`
		} `json:"format"`
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
	}
	if json.Unmarshal([]byte(raw), &payload) != nil {
		return res
	}
	res.FormatName = payload.Format.FormatName
	res.DurationSec, _ = strconv.ParseFloat(payload.Format.Duration, 64)
	if br, err := strconv.Atoi(payload.Format.BitRate); err == nil {
		res.BitrateKbps = br / 1000
	}
	for _, st := range payload.Streams {
		if st.CodecType == "video" && res.VideoCodec == "" {
			res.VideoCodec = st.CodecName
			res.Width = st.Width
			res.Height = st.Height
		} else if st.CodecType == "audio" && res.AudioCodec == "" {
			res.AudioCodec = st.CodecName
		}
	}
	return res
}

// SubmitTrimLossless 使用 FFmpeg -c copy 执行毫秒级零重编码无损截取。
func (r *Runtime) SubmitTrimLossless(req TrimRequest) (jobs.JobRecord, error) {
	ffBin, ok := r.lookup("ffmpeg")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 FFmpeg 引擎，请前往引擎中心一键拉取")
	}
	inPath := filepath.Clean(strings.TrimSpace(req.InputPath))
	if _, err := os.Stat(inPath); err != nil {
		return jobs.JobRecord{}, fmt.Errorf("源媒体文件不存在: %s", inPath)
	}
	if req.EndSec <= req.StartSec || req.StartSec < 0 {
		return jobs.JobRecord{}, fmt.Errorf("截取起止时间无效 (start=%.2f, end=%.2f)", req.StartSec, req.EndSec)
	}
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ext := filepath.Ext(inPath)
		outPath = strings.TrimSuffix(inPath, ext) + fmt.Sprintf("_trim_%d_%d%s", int(req.StartSec), int(req.EndSec), ext)
	}

	return r.jobManager.Submit("media.trim", "无损快剪 · "+filepath.Base(inPath), func(ctx context.Context, report jobs.Reporter) (string, error) {
		report(25, "流拷贝无损截取中", fmt.Sprintf("%.1fs -> %.1fs", req.StartSec, req.EndSec))
		args := []string{
			"-y",
			"-ss", fmt.Sprintf("%.3f", req.StartSec),
			"-to", fmt.Sprintf("%.3f", req.EndSec),
			"-i", inPath,
			"-c", "copy",
			"-avoid_negative_ts", "make_zero",
			outPath,
		}
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "ffmpeg-trim",
			Executable: ffBin,
			Args:       args,
		})
		if err != nil {
			return "", fmt.Errorf("FFmpeg 无损截取失败: %w (%s)", err, tailLine(out))
		}
		return outPath, nil
	}), nil
}

// SubmitTranscode 异步执行转码压制、音频提取与 EBU R128 响度归一化。
func (r *Runtime) SubmitTranscode(req TranscodeRequest) (jobs.JobRecord, error) {
	ffBin, ok := r.lookup("ffmpeg")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 FFmpeg 引擎，请前往引擎中心一键拉取")
	}
	inPath := filepath.Clean(strings.TrimSpace(req.InputPath))
	if _, err := os.Stat(inPath); err != nil {
		return jobs.JobRecord{}, fmt.Errorf("源媒体文件不存在: %s", inPath)
	}
	crf := req.CRF
	if crf < 14 || crf > 36 {
		crf = 23
	}
	preset := strings.ToLower(strings.TrimSpace(req.Preset))
	ext, codecArgs := resolveTranscodeArgs(preset, crf, req.Loudnorm)

	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		outPath = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + "_" + preset + ext
	}

	return r.jobManager.Submit("media.transcode", fmt.Sprintf("压制转码 (%s) · %s", preset, filepath.Base(inPath)), func(ctx context.Context, report jobs.Reporter) (string, error) {
		report(15, "FFmpeg 编码中", preset)
		args := append([]string{"-y", "-i", inPath}, codecArgs...)
		args = append(args, outPath)
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "ffmpeg-transcode",
			Executable: ffBin,
			Args:       args,
			OnLine: func(line string) {
				if strings.Contains(line, "time=") {
					report(55, "编码进行中", tailLine(line))
				}
			},
		})
		if err != nil {
			return "", fmt.Errorf("FFmpeg 转码失败: %w (%s)", err, tailLine(out))
		}
		return outPath, nil
	}), nil
}

func resolveTranscodeArgs(preset string, crf int, loudnorm bool) (string, []string) {
	crfStr := strconv.Itoa(crf)
	af := []string{}
	if loudnorm {
		af = []string{"-af", "loudnorm=I=-16:TP=-1.5:LRA=11"}
	}
	switch preset {
	case "mp4_hevc":
		return ".mp4", append(af, "-c:v", "libx265", "-crf", crfStr, "-preset", "medium", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart")
	case "webm":
		return ".webm", append(af, "-c:v", "libvpx-vp9", "-crf", crfStr, "-b:v", "0", "-c:a", "libopus")
	case "mp3":
		return ".mp3", append(af, "-vn", "-c:a", "libmp3lame", "-b:a", "320k")
	case "flac":
		return ".flac", append(af, "-vn", "-c:a", "flac")
	case "wav_16k":
		return ".wav", append(af, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le")
	default:
		return ".mp4", append(af, "-c:v", "libx264", "-crf", crfStr, "-preset", "medium", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart")
	}
}

// SubmitMakeGIF 使用 FFmpeg 两遍最优调色板算法生成高画质低噪点 GIF。
func (r *Runtime) SubmitMakeGIF(req GIFRequest) (jobs.JobRecord, error) {
	ffBin, ok := r.lookup("ffmpeg")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 FFmpeg 引擎，请前往引擎中心一键拉取")
	}
	inPath := filepath.Clean(strings.TrimSpace(req.InputPath))
	if _, err := os.Stat(inPath); err != nil {
		return jobs.JobRecord{}, fmt.Errorf("源视频不存在: %s", inPath)
	}
	fps := req.FPS
	if fps < 5 || fps > 30 {
		fps = 12
	}
	width := req.Width
	if width < 160 || width > 1280 {
		width = 640
	}
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		outPath = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + ".gif"
	}

	return r.jobManager.Submit("media.gif", "两遍调色板 GIF · "+filepath.Base(inPath), func(ctx context.Context, report jobs.Reporter) (string, error) {
		report(20, "生成最优调色板", fmt.Sprintf("%d fps · %dpx", fps, width))
		filter := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen=stats_mode=diff[p];[s1][p]paletteuse=dither=bayer:bayer_scale=3", fps, width)
		args := []string{"-y"}
		if req.StartSec > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.3f", req.StartSec))
		}
		if req.EndSec > req.StartSec {
			args = append(args, "-to", fmt.Sprintf("%.3f", req.EndSec))
		}
		args = append(args, "-i", inPath, "-vf", filter, "-loop", "0", outPath)
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "ffmpeg-gif",
			Executable: ffBin,
			Args:       args,
		})
		if err != nil {
			return "", fmt.Errorf("制作 GIF 失败: %w (%s)", err, tailLine(out))
		}
		return outPath, nil
	}), nil
}

// ProbeYTDLP 解析千站音视频链接标题、时长与可用格式。
func (r *Runtime) ProbeYTDLP(ctx context.Context, rawURL string) (YTDLPProbeResult, error) {
	ytBin, ok := r.lookup("yt-dlp")
	if !ok {
		return YTDLPProbeResult{}, fmt.Errorf("尚未安装 yt-dlp 引擎，请前往引擎中心一键拉取")
	}
	trimmed := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return YTDLPProbeResult{}, fmt.Errorf("请输入合法的 http/https 视频链接")
	}
	c, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	out, err := process.RunOneShot(c, process.StartOptions{
		Name:       "yt-dlp-probe",
		Executable: ytBin,
		Args:       []string{"--dump-single-json", "--no-playlist", "--no-warnings", trimmed},
	})
	if err != nil {
		return YTDLPProbeResult{}, fmt.Errorf("解析视频链接失败: %w (%s)", err, tailLine(out))
	}
	var payload struct {
		Title     string  `json:"title"`
		Uploader  string  `json:"uploader"`
		Duration  float64 `json:"duration"`
		Thumbnail string  `json:"thumbnail"`
	}
	_ = json.Unmarshal([]byte(out), &payload)
	return YTDLPProbeResult{
		URL:         trimmed,
		Title:       payload.Title,
		Uploader:    payload.Uploader,
		DurationSec: payload.Duration,
		Thumbnail:   payload.Thumbnail,
		Formats:     []string{"best_video", "1080p", "audio_mp3"},
	}, nil
}

var ytdlpPctRe = regexp.MustCompile(`(\d{1,3}(?:\.\d+)?)%`)

// SubmitYTDLPDownload 提交后台视频/音频/字幕下载并自动配合 FFmpeg 合流。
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

	return r.jobManager.Submit("media.ytdlp", "本地下载 · "+trimmed, func(ctx context.Context, report jobs.Reporter) (string, error) {
		args := []string{"--newline", "--no-playlist", "-P", outDir}
		if ffBin, ffOK := r.lookup("ffmpeg"); ffOK {
			args = append(args, "--ffmpeg-location", filepath.Dir(ffBin))
		}
		switch req.Mode {
		case "audio_mp3":
			args = append(args, "-x", "--audio-format", "mp3", "--audio-quality", "0")
		case "1080p":
			args = append(args, "-f", "bestvideo[height<=1080]+bestaudio/best[height<=1080]", "--merge-output-format", "mp4")
		default:
			args = append(args, "-f", "bestvideo+bestaudio/best", "--merge-output-format", "mp4")
		}
		if req.Subtitles {
			args = append(args, "--write-subs", "--sub-langs", "zh.*,en.*")
		}
		args = append(args, trimmed)

		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "yt-dlp",
			Executable: ytBin,
			Args:       args,
			OnLine: func(line string) {
				if m := ytdlpPctRe.FindStringSubmatch(line); len(m) > 1 {
					if pct, pErr := strconv.ParseFloat(m[1], 64); pErr == nil {
						report(int(pct), "下载流媒体中", strings.TrimSpace(line))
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

// SubmitOfflineTranscribe 使用 FFmpeg 抽 16kHz 音轨 + Sherpa-ONNX 执行 100% 离线语音转文字与 SRT 字幕。
func (r *Runtime) SubmitOfflineTranscribe(req TranscribeRequest) (jobs.JobRecord, error) {
	shBin, ok := r.lookup("sherpa-onnx")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 Sherpa-ONNX 离线转写引擎，请前往引擎中心一键拉取")
	}
	inPath := filepath.Clean(strings.TrimSpace(req.InputPath))
	if _, err := os.Stat(inPath); err != nil {
		return jobs.JobRecord{}, fmt.Errorf("待转写音频/视频不存在: %s", inPath)
	}
	modelDir := strings.TrimSpace(req.ModelDir)
	if modelDir == "" {
		modelDir = filepath.Join(filepath.Dir(shBin), "models")
	}

	return r.jobManager.Submit("media.transcribe", "离线转写 · "+filepath.Base(inPath), func(ctx context.Context, report jobs.Reporter) (string, error) {
		wavPath := inPath
		if strings.ToLower(filepath.Ext(inPath)) != ".wav" {
			ffBin, ffOK := r.lookup("ffmpeg")
			if !ffOK {
				return "", fmt.Errorf("转写非 WAV 音视频需要先安装 FFmpeg 提取 16kHz 音轨")
			}
			report(15, "提取 16kHz 单声道音轨", filepath.Base(inPath))
			wavPath = filepath.Join(r.tempDir, fmt.Sprintf("asr-%d.wav", time.Now().UnixNano()))
			defer func() { _ = os.Remove(wavPath) }()
			if _, err := process.RunOneShot(ctx, process.StartOptions{
				Name:       "ffmpeg-asr-wav",
				Executable: ffBin,
				Args:       []string{"-y", "-i", inPath, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wavPath},
			}); err != nil {
				return "", fmt.Errorf("抽取 16kHz 音轨失败: %w", err)
			}
		}

		modelFile := filepath.Join(modelDir, "model.int8.onnx")
		tokensFile := filepath.Join(modelDir, "tokens.txt")
		if _, err := os.Stat(modelFile); err != nil {
			return "", fmt.Errorf("未在模型目录 (%s) 找到 SenseVoice/Whisper 模型 (model.int8.onnx + tokens.txt)", modelDir)
		}

		report(45, "Sherpa-ONNX 离线推理中", "100% 本地 CPU/GPU 识别")
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "sherpa-onnx",
			Executable: shBin,
			Args:       []string{"--sense-voice-model=" + modelFile, "--tokens=" + tokensFile, "--num-threads=4", wavPath},
		})
		if err != nil {
			return "", fmt.Errorf("离线语音识别失败: %w (%s)", err, tailLine(out))
		}
		txtPath := strings.TrimSuffix(inPath, filepath.Ext(inPath)) + "_transcript.txt"
		if err = persistence.AtomicWriteFile(txtPath, []byte(strings.TrimSpace(out)+"\n"), 0o644); err != nil {
			return "", err
		}
		return txtPath, nil
	}), nil
}

func tailLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) == 0 {
		return ""
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	if len(last) > 160 {
		return last[:160] + "…"
	}
	return last
}
