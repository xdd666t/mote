package media

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/process"
)

type TrimRequest struct {
	InputPath  string  `json:"inputPath"`
	OutputPath string  `json:"outputPath"`
	StartSec   float64 `json:"startSec"`
	EndSec     float64 `json:"endSec"`
	Accurate   bool    `json:"accurate"`
	Encoder    string  `json:"encoder"`
}

type TranscodeRequest struct {
	InputPath    string   `json:"inputPath"`
	InputPaths   []string `json:"inputPaths"`
	OutputPath   string   `json:"outputPath"`
	OutputDir    string   `json:"outputDir"`
	Preset       string   `json:"preset"`
	Encoder      string   `json:"encoder"`
	CRF          int      `json:"crf"`
	TargetSizeMB float64  `json:"targetSizeMB"`
	ScaleHeight  int      `json:"scaleHeight"`
	FPS          int      `json:"fps"`
	AudioBitrate int      `json:"audioBitrate"`
	Loudnorm     bool     `json:"loudnorm"`
	MuteAudio    bool     `json:"muteAudio"`
	Speed        float64  `json:"speed"`
	Rotate       int      `json:"rotate"`
}

type GIFRequest struct {
	InputPath  string  `json:"inputPath"`
	OutputPath string  `json:"outputPath"`
	StartSec   float64 `json:"startSec"`
	EndSec     float64 `json:"endSec"`
	FPS        int     `json:"fps"`
	Width      int     `json:"width"`
}

// ParseFFmpegProgressLine 解析 `-progress pipe:1` 输出中的 `out_time_us=` 与 `speed=`，计算真实 0..100 进度。
func ParseFFmpegProgressLine(line string, totalSec float64, lastSpeed *string) (pct int, detail string, matched bool) {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "speed=") {
		*lastSpeed = strings.TrimSpace(strings.TrimPrefix(trimmed, "speed="))
		return 0, "", false
	}
	if strings.HasPrefix(trimmed, "out_time_us=") {
		usStr := strings.TrimSpace(strings.TrimPrefix(trimmed, "out_time_us="))
		if us, err := strconv.ParseInt(usStr, 10, 64); err == nil && us >= 0 {
			sec := float64(us) / 1_000_000.0
			if totalSec > 0 {
				p := int(math.Min(98, math.Max(1, (sec/totalSec)*100.0)))
				sp := *lastSpeed
				if sp == "" {
					sp = "1.0x"
				}
				return p, fmt.Sprintf("%.1fs / %.1fs · 速度 %s", sec, totalSec, sp), true
			}
			return 50, fmt.Sprintf("已处理 %.1fs", sec), true
		}
	}
	return 0, "", false
}

// SubmitTrimLossless 支持关键帧毫秒无损 (-c copy) 与帧精准重编码双模式裁剪。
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
	clipDur := req.EndSec - req.StartSec
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ext := filepath.Ext(inPath)
		tag := "trim"
		if req.Accurate {
			tag = "cut_acc"
		}
		outPath = strings.TrimSuffix(inPath, ext) + fmt.Sprintf("_%s_%d_%d%s", tag, int(req.StartSec), int(req.EndSec), ext)
	}

	title := "无损快剪 · " + filepath.Base(inPath)
	if req.Accurate {
		title = "帧精准裁剪 · " + filepath.Base(inPath)
	}
	hwList := r.detectHWEncoders(ffBin)

	return r.jobManager.Submit("media.trim", title, func(ctx context.Context, report jobs.Reporter) (string, error) {
		report(5, "准备截取音视频", fmt.Sprintf("%.2fs -> %.2fs", req.StartSec, req.EndSec))
		args := []string{
			"-y", "-hide_banner", "-progress", "pipe:1", "-nostats",
			"-ss", fmt.Sprintf("%.3f", req.StartSec),
			"-to", fmt.Sprintf("%.3f", req.EndSec),
			"-i", inPath,
		}
		if req.Accurate {
			vCodec := pickVideoEncoder("mp4_h264", req.Encoder, hwList)
			args = append(args, "-c:v", vCodec)
			if vCodec == "libx264" {
				args = append(args, "-crf", "20", "-preset", "fast")
			}
			args = append(args, "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", outPath)
		} else {
			args = append(args, "-c", "copy", "-avoid_negative_ts", "make_zero", outPath)
		}

		speed := ""
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "ffmpeg-trim",
			Executable: ffBin,
			Args:       args,
			OnLine: func(line string) {
				if pct, detail, hit := ParseFFmpegProgressLine(line, clipDur, &speed); hit {
					report(pct, "FFmpeg 裁剪中", detail)
				}
			},
		})
		if err != nil {
			return "", fmt.Errorf("FFmpeg 裁剪失败: %w (%s)", err, tailLine(out))
		}
		return outPath, nil
	}), nil
}

// SubmitTranscode 支持单文件或批量多文件压制、GPU 硬件加速、目标体积反推码率与 EBU R128 响度均衡。
func (r *Runtime) SubmitTranscode(req TranscodeRequest) (jobs.JobRecord, error) {
	ffBin, ok := r.lookup("ffmpeg")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 FFmpeg 引擎，请前往引擎中心一键拉取")
	}
	inputs := req.InputPaths
	if len(inputs) == 0 && strings.TrimSpace(req.InputPath) != "" {
		inputs = []string{req.InputPath}
	}
	if len(inputs) == 0 {
		return jobs.JobRecord{}, fmt.Errorf("请至少选择一个本地音视频文件")
	}
	cleaned := make([]string, 0, len(inputs))
	for _, p := range inputs {
		cp := filepath.Clean(strings.TrimSpace(p))
		if _, err := os.Stat(cp); err != nil {
			return jobs.JobRecord{}, fmt.Errorf("源媒体文件不存在: %s", cp)
		}
		cleaned = append(cleaned, cp)
	}

	crf := req.CRF
	if crf < 14 || crf > 36 {
		crf = 23
	}
	preset := strings.ToLower(strings.TrimSpace(req.Preset))
	if preset == "" {
		preset = "mp4_h264"
	}
	hwList := r.detectHWEncoders(ffBin)

	title := fmt.Sprintf("压制转码 (%s) · %s", preset, filepath.Base(cleaned[0]))
	if len(cleaned) > 1 {
		title = fmt.Sprintf("批量压制 (%d 个 · %s)", len(cleaned), preset)
	}

	return r.jobManager.Submit("media.transcode", title, func(ctx context.Context, report jobs.Reporter) (string, error) {
		var lastOut string
		for idx, inPath := range cleaned {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			probe, _ := r.ProbeMedia(ctx, inPath)
			ext, codecArgs := resolveTranscodeArgsPro(preset, req, crf, probe.DurationSec, hwList)
			outPath := strings.TrimSpace(req.OutputPath)
			if outPath == "" || len(cleaned) > 1 {
				outDir := strings.TrimSpace(req.OutputDir)
				if outDir == "" {
					outDir = filepath.Dir(inPath)
				}
				_ = os.MkdirAll(outDir, 0o755)
				outPath = filepath.Join(outDir, strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))+"_"+preset+ext)
			}
			lastOut = outPath

			basePct := idx * 100 / len(cleaned)
			spanPct := 100 / len(cleaned)
			report(max(2, basePct), fmt.Sprintf("编码 %d/%d", idx+1, len(cleaned)), filepath.Base(inPath))

			args := append([]string{"-y", "-hide_banner", "-progress", "pipe:1", "-nostats", "-i", inPath}, codecArgs...)
			args = append(args, outPath)
			speed := ""
			out, err := process.RunOneShot(ctx, process.StartOptions{
				Name:       "ffmpeg-transcode",
				Executable: ffBin,
				Args:       args,
				OnLine: func(line string) {
					if pct, detail, hit := ParseFFmpegProgressLine(line, probe.DurationSec, &speed); hit {
						overall := min(98, basePct+(pct*spanPct)/100)
						report(overall, fmt.Sprintf("编码 %d/%d", idx+1, len(cleaned)), detail)
					}
				},
			})
			if err != nil {
				return "", fmt.Errorf("FFmpeg 转码失败 (%s): %w (%s)", filepath.Base(inPath), err, tailLine(out))
			}
		}
		return lastOut, nil
	}), nil
}

func pickVideoEncoder(preset, requested string, hwList []string) string {
	want := strings.ToLower(strings.TrimSpace(requested))
	if want == "cpu" {
		if preset == "mp4_hevc" {
			return "libx265"
		}
		return "libx264"
	}
	hasHW := func(name string) bool {
		for _, h := range hwList {
			if h == name {
				return true
			}
		}
		return false
	}
	if want != "" && want != "auto" && hasHW(want) {
		return want
	}
	if preset == "mp4_hevc" {
		for _, pref := range []string{"hevc_nvenc", "hevc_qsv", "hevc_amf"} {
			if hasHW(pref) {
				return pref
			}
		}
		return "libx265"
	}
	for _, pref := range []string{"h264_nvenc", "h264_qsv", "h264_amf"} {
		if hasHW(pref) {
			return pref
		}
	}
	return "libx264"
}

func resolveTranscodeArgsPro(preset string, req TranscodeRequest, crf int, durationSec float64, hwList []string) (string, []string) {
	audioKbps := req.AudioBitrate
	if audioKbps < 64 || audioKbps > 320 {
		audioKbps = 192
	}
	var vfParts []string
	if req.ScaleHeight > 0 {
		vfParts = append(vfParts, fmt.Sprintf("scale=-2:%d", req.ScaleHeight))
	}
	switch req.Rotate {
	case 90:
		vfParts = append(vfParts, "transpose=1")
	case 180:
		vfParts = append(vfParts, "transpose=1,transpose=1")
	case 270:
		vfParts = append(vfParts, "transpose=2")
	}
	if req.Speed > 0.25 && req.Speed <= 4.0 && math.Abs(req.Speed-1.0) > 0.01 {
		vfParts = append(vfParts, fmt.Sprintf("setpts=%.4f*PTS", 1.0/req.Speed))
	}

	var afParts []string
	if req.Speed >= 0.5 && req.Speed <= 2.0 && math.Abs(req.Speed-1.0) > 0.01 {
		afParts = append(afParts, fmt.Sprintf("atempo=%.2f", req.Speed))
	}
	if req.Loudnorm {
		afParts = append(afParts, "loudnorm=I=-16:TP=-1.5:LRA=11")
	}

	audioOnly := preset == "mp3" || preset == "flac" || preset == "aac" || preset == "wav_16k"
	args := []string{}
	if !audioOnly && len(vfParts) > 0 {
		args = append(args, "-vf", strings.Join(vfParts, ","))
	}
	if !audioOnly && req.FPS > 0 {
		args = append(args, "-r", strconv.Itoa(req.FPS))
	}
	if !req.MuteAudio && len(afParts) > 0 {
		args = append(args, "-af", strings.Join(afParts, ","))
	}

	targetVideoKbps := 0
	if !audioOnly && req.TargetSizeMB > 0 && durationSec > 1 {
		totalKbps := int((req.TargetSizeMB * 8192.0) / durationSec)
		aud := audioKbps
		if req.MuteAudio {
			aud = 0
		}
		targetVideoKbps = max(250, totalKbps-aud)
	}

	switch preset {
	case "mp3":
		return ".mp3", append(args, "-vn", "-c:a", "libmp3lame", "-b:a", fmt.Sprintf("%dk", audioKbps))
	case "flac":
		return ".flac", append(args, "-vn", "-c:a", "flac")
	case "aac":
		return ".m4a", append(args, "-vn", "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps))
	case "wav_16k":
		return ".wav", append(args, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le")
	case "webm":
		args = append(args, "-c:v", "libvpx-vp9", "-crf", strconv.Itoa(crf), "-b:v", "0")
		if req.MuteAudio {
			args = append(args, "-an")
		} else {
			args = append(args, "-c:a", "libopus", "-b:a", fmt.Sprintf("%dk", min(audioKbps, 192)))
		}
		return ".webm", args
	default:
		vEnc := pickVideoEncoder(preset, req.Encoder, hwList)
		args = append(args, "-c:v", vEnc)
		if targetVideoKbps > 0 {
			args = append(args, "-b:v", fmt.Sprintf("%dk", targetVideoKbps), "-maxrate", fmt.Sprintf("%dk", int(float64(targetVideoKbps)*1.25)), "-bufsize", fmt.Sprintf("%dk", targetVideoKbps*2))
		} else if strings.HasSuffix(vEnc, "_nvenc") {
			args = append(args, "-cq", strconv.Itoa(crf), "-preset", "p4")
		} else if strings.HasSuffix(vEnc, "_qsv") {
			args = append(args, "-global_quality", strconv.Itoa(crf))
		} else if strings.HasSuffix(vEnc, "_amf") {
			args = append(args, "-qp_i", strconv.Itoa(crf), "-qp_p", strconv.Itoa(crf))
		} else {
			args = append(args, "-crf", strconv.Itoa(crf), "-preset", "medium")
		}
		if req.MuteAudio {
			args = append(args, "-an")
		} else {
			args = append(args, "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps))
		}
		return ".mp4", append(args, "-movflags", "+faststart")
	}
}

// SubmitMakeGIF 使用 FFmpeg 两遍最优调色板算法生成高画质低噪点 GIF（带真实进度）。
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
	clipDur := 0.0
	if req.EndSec > req.StartSec {
		clipDur = req.EndSec - req.StartSec
	}

	return r.jobManager.Submit("media.gif", "调色板 GIF · "+filepath.Base(inPath), func(ctx context.Context, report jobs.Reporter) (string, error) {
		report(12, "生成最优调色板", fmt.Sprintf("%d fps · %dpx", fps, width))
		filter := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen=stats_mode=diff[p];[s1][p]paletteuse=dither=bayer:bayer_scale=3", fps, width)
		args := []string{"-y", "-hide_banner", "-progress", "pipe:1", "-nostats"}
		if req.StartSec > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.3f", req.StartSec))
		}
		if req.EndSec > req.StartSec {
			args = append(args, "-to", fmt.Sprintf("%.3f", req.EndSec))
		}
		args = append(args, "-i", inPath, "-vf", filter, "-loop", "0", outPath)
		speed := ""
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "ffmpeg-gif",
			Executable: ffBin,
			Args:       args,
			OnLine: func(line string) {
				if pct, detail, hit := ParseFFmpegProgressLine(line, clipDur, &speed); hit {
					report(pct, "生成高画质 GIF", detail)
				}
			},
		})
		if err != nil {
			return "", fmt.Errorf("制作 GIF 失败: %w (%s)", err, tailLine(out))
		}
		return outPath, nil
	}), nil
}
