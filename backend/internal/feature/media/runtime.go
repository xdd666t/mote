package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/process"
)

type EngineAvailability struct {
	FFmpegReady     bool     `json:"ffmpegReady"`
	FFmpegPath      string   `json:"ffmpegPath"`
	FFprobePath     string   `json:"ffprobePath"`
	HWEncoders      []string `json:"hwEncoders"`
	YTDLPReady      bool     `json:"ytdlpReady"`
	YTDLPPath       string   `json:"ytdlpPath"`
	SherpaReady     bool     `json:"sherpaReady"`
	SherpaPath      string   `json:"sherpaPath"`
	SenseVoiceReady bool     `json:"senseVoiceReady"`
	SenseVoiceDir   string   `json:"senseVoiceDir"`
	SileroVADReady  bool     `json:"sileroVadReady"`
	SileroVADPath   string   `json:"sileroVadPath"`
}

type MediaTrack struct {
	Index    int    `json:"index"`
	Type     string `json:"type"` // "video" | "audio" | "subtitle"
	Codec    string `json:"codec"`
	Language string `json:"language"`
	Title    string `json:"title"`
}

type MediaProbeResult struct {
	Path           string       `json:"path"`
	FileName       string       `json:"fileName"`
	FormatName     string       `json:"formatName"`
	DurationSec    float64      `json:"durationSec"`
	SizeBytes      int64        `json:"sizeBytes"`
	BitrateKbps    int          `json:"bitrateKbps"`
	Width          int          `json:"width"`
	Height         int          `json:"height"`
	FPS            float64      `json:"fps"`
	VideoCodec     string       `json:"videoCodec"`
	AudioCodec     string       `json:"audioCodec"`
	SampleRate     int          `json:"sampleRate"`
	Channels       int          `json:"channels"`
	AudioTracks    []MediaTrack `json:"audioTracks"`
	SubtitleTracks []MediaTrack `json:"subtitleTracks"`
}

type TimelinePreviewResult struct {
	Path        string    `json:"path"`
	DurationSec float64   `json:"durationSec"`
	Frames      []string  `json:"frames"`   // data:image/jpeg;base64,...
	Waveform    []float64 `json:"waveform"` // 0..1 normalized peaks
}

type Runtime struct {
	resolveBinary   func(engineID string) (string, bool)
	resolveModelDir func(modelID string) (string, bool)
	jobManager      *jobs.Manager
	logger          *logging.Logger
	tempDir         string

	hwMu        sync.Mutex
	hwProbedFor string
	hwEncoders  []string
}

func NewRuntime(
	resolveBinary func(engineID string) (string, bool),
	resolveModelDir func(modelID string) (string, bool),
	jobManager *jobs.Manager,
	logger *logging.Logger,
	tempDir string,
) *Runtime {
	return &Runtime{
		resolveBinary:   resolveBinary,
		resolveModelDir: resolveModelDir,
		jobManager:      jobManager,
		logger:          logger,
		tempDir:         tempDir,
	}
}

func (r *Runtime) lookup(id string) (string, bool) {
	if r.resolveBinary == nil {
		return "", false
	}
	return r.resolveBinary(id)
}

func (r *Runtime) lookupModel(id string) (string, bool) {
	if r.resolveModelDir == nil {
		return "", false
	}
	return r.resolveModelDir(id)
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
	svDir, svOK := r.lookupModel("sherpa-sensevoice-zh-en")
	vadDir, vadOK := r.lookupModel("sherpa-silero-vad")
	vadPath := ""
	if vadOK {
		vadPath = filepath.Join(vadDir, "silero_vad.onnx")
	}
	hw := r.detectHWEncoders(ffPath)
	return EngineAvailability{
		FFmpegReady:     ffOK,
		FFmpegPath:      ffPath,
		FFprobePath:     r.findFFprobe(ffPath),
		HWEncoders:      hw,
		YTDLPReady:      ytOK,
		YTDLPPath:       ytPath,
		SherpaReady:     shOK,
		SherpaPath:      shPath,
		SenseVoiceReady: svOK,
		SenseVoiceDir:   svDir,
		SileroVADReady:  vadOK,
		SileroVADPath:   vadPath,
	}
}

func (r *Runtime) detectHWEncoders(ffPath string) []string {
	if ffPath == "" {
		return []string{}
	}
	r.hwMu.Lock()
	if r.hwProbedFor == ffPath && r.hwEncoders != nil {
		out := append([]string(nil), r.hwEncoders...)
		r.hwMu.Unlock()
		return out
	}
	r.hwMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := process.RunOneShot(ctx, process.StartOptions{
		Name:       "ffmpeg-encoders",
		Executable: ffPath,
		Args:       []string{"-hide_banner", "-encoders"},
	})
	detected := []string{}
	if err == nil && raw != "" {
		candidates := []string{"h264_nvenc", "hevc_nvenc", "h264_qsv", "hevc_qsv", "h264_amf", "hevc_amf"}
		for _, enc := range candidates {
			if strings.Contains(raw, enc) {
				detected = append(detected, enc)
			}
		}
	}
	r.hwMu.Lock()
	r.hwProbedFor = ffPath
	r.hwEncoders = detected
	r.hwMu.Unlock()
	return append([]string(nil), detected...)
}

// ProbeMedia 通过 ffprobe 解析真实视频/音频封装、编码、分辨率、帧率、多音轨/字幕轨与时长。
func (r *Runtime) ProbeMedia(ctx context.Context, mediaPath string) (MediaProbeResult, error) {
	clean := filepath.Clean(strings.TrimSpace(mediaPath))
	info, err := os.Stat(clean)
	if err != nil || info.IsDir() {
		return MediaProbeResult{}, fmt.Errorf("媒体文件不存在: %s", clean)
	}
	ffPath, ok := r.lookup("ffmpeg")
	if !ok {
		return MediaProbeResult{
			Path:           clean,
			FileName:       filepath.Base(clean),
			SizeBytes:      info.Size(),
			AudioTracks:    []MediaTrack{},
			SubtitleTracks: []MediaTrack{},
		}, fmt.Errorf("尚未安装 FFmpeg 引擎，请前往引擎中心一键拉取")
	}
	probeBin := r.findFFprobe(ffPath)
	if probeBin == "" {
		return MediaProbeResult{
			Path:           clean,
			FileName:       filepath.Base(clean),
			SizeBytes:      info.Size(),
			AudioTracks:    []MediaTrack{},
			SubtitleTracks: []MediaTrack{},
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
		Path:           clean,
		FileName:       filepath.Base(clean),
		SizeBytes:      sizeBytes,
		AudioTracks:    []MediaTrack{},
		SubtitleTracks: []MediaTrack{},
	}
	var payload struct {
		Format struct {
			FormatName string `json:"format_name"`
			Duration   string `json:"duration"`
			BitRate    string `json:"bit_rate"`
		} `json:"format"`
		Streams []struct {
			Index        int               `json:"index"`
			CodecType    string            `json:"codec_type"`
			CodecName    string            `json:"codec_name"`
			Width        int               `json:"width"`
			Height       int               `json:"height"`
			AvgFrameRate string            `json:"avg_frame_rate"`
			SampleRate   string            `json:"sample_rate"`
			Channels     int               `json:"channels"`
			Tags         map[string]string `json:"tags"`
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
		switch st.CodecType {
		case "video":
			if res.VideoCodec == "" {
				res.VideoCodec = st.CodecName
				res.Width = st.Width
				res.Height = st.Height
				res.FPS = parseFFprobeFraction(st.AvgFrameRate)
			}
		case "audio":
			if res.AudioCodec == "" {
				res.AudioCodec = st.CodecName
				res.SampleRate, _ = strconv.Atoi(st.SampleRate)
				res.Channels = st.Channels
			}
			res.AudioTracks = append(res.AudioTracks, MediaTrack{
				Index:    st.Index,
				Type:     "audio",
				Codec:    st.CodecName,
				Language: st.Tags["language"],
				Title:    st.Tags["title"],
			})
		case "subtitle":
			res.SubtitleTracks = append(res.SubtitleTracks, MediaTrack{
				Index:    st.Index,
				Type:     "subtitle",
				Codec:    st.CodecName,
				Language: st.Tags["language"],
				Title:    st.Tags["title"],
			})
		}
	}
	return res
}

func parseFFprobeFraction(raw string) float64 {
	numStr, denStr, ok := strings.Cut(strings.TrimSpace(raw), "/")
	if !ok {
		v, _ := strconv.ParseFloat(raw, 64)
		return v
	}
	num, err1 := strconv.ParseFloat(numStr, 64)
	den, err2 := strconv.ParseFloat(denStr, 64)
	if err1 != nil || err2 != nil || den <= 0 {
		return 0
	}
	return float64(int(num/den*100+0.5)) / 100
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
