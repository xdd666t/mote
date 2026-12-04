package media

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type ConcatRequest struct {
	InputPaths []string `json:"inputPaths"`
	OutputPath string   `json:"outputPath"`
	Reencode   bool     `json:"reencode"`
}

type BurnSubtitleRequest struct {
	VideoPath    string `json:"videoPath"`
	SubtitlePath string `json:"subtitlePath"`
	SRTContent   string `json:"srtContent"`
	OutputPath   string `json:"outputPath"`
	HardBurn     bool   `json:"hardBurn"` // true 硬烧录, false 软封装 mov_text
}

// ExtractTimelinePreview 快速提取时间轴缩略图帧（最多 10 帧）与 72 段归一化音频波形振幅。
func (r *Runtime) ExtractTimelinePreview(ctx context.Context, mediaPath string) (TimelinePreviewResult, error) {
	ffBin, ok := r.lookup("ffmpeg")
	if !ok {
		return TimelinePreviewResult{}, fmt.Errorf("尚未安装 FFmpeg 引擎")
	}
	probe, err := r.ProbeMedia(ctx, mediaPath)
	if err != nil {
		return TimelinePreviewResult{}, err
	}
	res := TimelinePreviewResult{
		Path:        probe.Path,
		DurationSec: probe.DurationSec,
		Frames:      []string{},
		Waveform:    []float64{},
	}

	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	if probe.VideoCodec != "" && probe.DurationSec > 0 {
		frameDir, mkErr := os.MkdirTemp(r.tempDir, "mote-frames-*")
		if mkErr == nil {
			defer func() { _ = os.RemoveAll(frameDir) }()
			fpsRate := 10.0 / math.Max(probe.DurationSec, 1.0)
			outPattern := filepath.Join(frameDir, "f_%02d.jpg")
			_, _ = process.RunOneShot(c, process.StartOptions{
				Name:       "ffmpeg-filmstrip",
				Executable: ffBin,
				Args: []string{
					"-hide_banner", "-loglevel", "error", "-y",
					"-i", probe.Path,
					"-vf", fmt.Sprintf("fps=%.5f,scale=160:-1", fpsRate),
					"-frames:v", "10", "-q:v", "8",
					outPattern,
				},
			})
			matches, _ := filepath.Glob(filepath.Join(frameDir, "f_*.jpg"))
			sort.Strings(matches)
			for _, fp := range matches {
				if raw, readErr := os.ReadFile(fp); readErr == nil && len(raw) > 0 {
					res.Frames = append(res.Frames, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(raw))
				}
			}
		}
	}

	if probe.AudioCodec != "" {
		pcmPath := filepath.Join(r.tempDir, fmt.Sprintf("mote-wave-%d.pcm", time.Now().UnixNano()))
		defer func() { _ = os.Remove(pcmPath) }()
		_, pcmErr := process.RunOneShot(c, process.StartOptions{
			Name:       "ffmpeg-waveform",
			Executable: ffBin,
			Args: []string{
				"-hide_banner", "-loglevel", "error", "-y",
				"-i", probe.Path, "-vn", "-ac", "1", "-ar", "4000", "-f", "s16le", pcmPath,
			},
		})
		if pcmErr == nil {
			res.Waveform = computeWaveformBins(pcmPath, 72)
		}
	}
	return res, nil
}

func computeWaveformBins(pcmPath string, bins int) []float64 {
	raw, err := os.ReadFile(pcmPath)
	if err != nil || len(raw) < 4 || bins <= 0 {
		return []float64{}
	}
	totalSamples := len(raw) / 2
	if totalSamples == 0 {
		return []float64{}
	}
	step := max(1, totalSamples/bins)
	peaks := make([]float64, 0, bins)
	var maxPeak float64 = 1
	for i := 0; i < bins; i++ {
		start := i * step
		end := min(totalSamples, start+step)
		if start >= totalSamples {
			break
		}
		var top float64
		for s := start; s < end; s++ {
			v := int16(binary.LittleEndian.Uint16(raw[s*2 : s*2+2]))
			if f := math.Abs(float64(v)); f > top {
				top = f
			}
		}
		if top > maxPeak {
			maxPeak = top
		}
		peaks = append(peaks, top)
	}
	for i := range peaks {
		peaks[i] = math.Round((peaks[i]/maxPeak)*100) / 100
	}
	return peaks
}

// SubmitConcatVideos 将多段视频/音频按序无损拼接或统一重编码合并。
func (r *Runtime) SubmitConcatVideos(req ConcatRequest) (jobs.JobRecord, error) {
	ffBin, ok := r.lookup("ffmpeg")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 FFmpeg 引擎")
	}
	if len(req.InputPaths) < 2 {
		return jobs.JobRecord{}, fmt.Errorf("拼接合并至少需要 2 个音视频文件")
	}
	cleaned := make([]string, 0, len(req.InputPaths))
	for _, p := range req.InputPaths {
		cp := filepath.Clean(strings.TrimSpace(p))
		if _, err := os.Stat(cp); err != nil {
			return jobs.JobRecord{}, fmt.Errorf("找不到待拼接文件: %s", cp)
		}
		cleaned = append(cleaned, cp)
	}
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ext := filepath.Ext(cleaned[0])
		if req.Reencode {
			ext = ".mp4"
		}
		outPath = filepath.Join(filepath.Dir(cleaned[0]), fmt.Sprintf("merged_%d%s", time.Now().Unix(), ext))
	}
	hwList := r.detectHWEncoders(ffBin)

	return r.jobManager.Submit("media.concat", fmt.Sprintf("视频拼接 (%d 段)", len(cleaned)), func(ctx context.Context, report jobs.Reporter) (string, error) {
		listFile := filepath.Join(r.tempDir, fmt.Sprintf("mote-concat-%d.txt", time.Now().UnixNano()))
		var sb strings.Builder
		for _, p := range cleaned {
			escaped := strings.ReplaceAll(filepath.ToSlash(p), "'", "'\\''")
			sb.WriteString(fmt.Sprintf("file '%s'\n", escaped))
		}
		if err := persistence.AtomicWriteFile(listFile, []byte(sb.String()), 0o600); err != nil {
			return "", err
		}
		defer func() { _ = os.Remove(listFile) }()

		report(15, "合并分段流", fmt.Sprintf("%d 个片段", len(cleaned)))
		args := []string{"-y", "-hide_banner", "-f", "concat", "-safe", "0", "-i", listFile}
		if req.Reencode {
			vEnc := pickVideoEncoder("mp4_h264", "auto", hwList)
			args = append(args, "-c:v", vEnc, "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", outPath)
		} else {
			args = append(args, "-c", "copy", outPath)
		}
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "ffmpeg-concat",
			Executable: ffBin,
			Args:       args,
		})
		if err != nil {
			return "", fmt.Errorf("拼接失败（若编码参数不同请勾选「统一重编码合并」）: %w (%s)", err, tailLine(out))
		}
		return outPath, nil
	}), nil
}

// SubmitBurnSubtitle 支持将 SRT/VTT 字幕硬烧录或软封装进视频。
func (r *Runtime) SubmitBurnSubtitle(req BurnSubtitleRequest) (jobs.JobRecord, error) {
	ffBin, ok := r.lookup("ffmpeg")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 FFmpeg 引擎")
	}
	vidPath := filepath.Clean(strings.TrimSpace(req.VideoPath))
	if _, err := os.Stat(vidPath); err != nil {
		return jobs.JobRecord{}, fmt.Errorf("源视频不存在: %s", vidPath)
	}
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		outPath = strings.TrimSuffix(vidPath, filepath.Ext(vidPath)) + "_subbed.mp4"
	}
	hwList := r.detectHWEncoders(ffBin)

	return r.jobManager.Submit("media.burnSubtitle", "压制字幕 · "+filepath.Base(vidPath), func(ctx context.Context, report jobs.Reporter) (string, error) {
		subPath := strings.TrimSpace(req.SubtitlePath)
		if subPath == "" && strings.TrimSpace(req.SRTContent) != "" {
			tmpSub := filepath.Join(r.tempDir, fmt.Sprintf("mote-sub-%d.srt", time.Now().UnixNano()))
			if err := persistence.AtomicWriteFile(tmpSub, []byte(req.SRTContent), 0o644); err != nil {
				return "", err
			}
			defer func() { _ = os.Remove(tmpSub) }()
			subPath = tmpSub
		}
		if _, err := os.Stat(subPath); err != nil {
			return "", fmt.Errorf("字幕文件不存在")
		}
		probe, _ := r.ProbeMedia(ctx, vidPath)
		report(10, "嵌入字幕轨", filepath.Base(vidPath))

		var args []string
		if req.HardBurn {
			escapedSub := strings.ReplaceAll(filepath.ToSlash(subPath), ":", `\:`)
			vEnc := pickVideoEncoder("mp4_h264", "auto", hwList)
			args = []string{
				"-y", "-hide_banner", "-progress", "pipe:1", "-nostats",
				"-i", vidPath, "-vf", fmt.Sprintf("subtitles='%s'", escapedSub),
				"-c:v", vEnc, "-c:a", "copy", "-movflags", "+faststart", outPath,
			}
		} else {
			args = []string{
				"-y", "-hide_banner", "-progress", "pipe:1", "-nostats",
				"-i", vidPath, "-i", subPath,
				"-c:v", "copy", "-c:a", "copy", "-c:s", "mov_text", outPath,
			}
		}
		speed := ""
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "ffmpeg-sub",
			Executable: ffBin,
			Args:       args,
			OnLine: func(line string) {
				if pct, detail, hit := ParseFFmpegProgressLine(line, probe.DurationSec, &speed); hit {
					report(pct, "压制字幕中", detail)
				}
			},
		})
		if err != nil {
			return "", fmt.Errorf("字幕压制失败: %w (%s)", err, tailLine(out))
		}
		return outPath, nil
	}), nil
}
