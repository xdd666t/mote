package media

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type TranscribeRequest struct {
	InputPath   string `json:"inputPath"`
	ModelDir    string `json:"modelDir"`
	ChunkSec    int    `json:"chunkSec"` // 长音频自动切片时长（默认 25 秒），精准生成 SRT 时间轴
	Language    string `json:"language"` // "auto" | "zh" | "en" | "ja" | "ko" | "yue"
	UseITN      bool   `json:"useItn"`
}

type TranscriptSegment struct {
	Index    int     `json:"index"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Text     string  `json:"text"`
}

type TranscriptDocument struct {
	SourcePath string              `json:"sourcePath"`
	SRTPath    string              `json:"srtPath"`
	JSONPath   string              `json:"jsonPath"`
	Segments   []TranscriptSegment `json:"segments"`
	PlainText  string              `json:"plainText"`
}

// SubmitOfflineTranscribe 使用 FFmpeg 抽 16kHz 音轨并按时间窗自动切片 + Sherpa-ONNX 推理，输出可编辑 SRT / VTT / JSON 时间轴。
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
		if managed, found := r.lookupModel("sherpa-sensevoice-zh-en"); found {
			modelDir = managed
		} else {
			modelDir = filepath.Join(filepath.Dir(shBin), "models")
		}
	}
	modelFile := filepath.Join(modelDir, "model.int8.onnx")
	tokensFile := filepath.Join(modelDir, "tokens.txt")
	if _, err := os.Stat(modelFile); err != nil {
		return jobs.JobRecord{}, fmt.Errorf("尚未下载 SenseVoice 离线语音模型（请点击上方「一键下载模型」或前往引擎中心模型库下载）")
	}

	chunkSec := req.ChunkSec
	if chunkSec < 8 || chunkSec > 60 {
		chunkSec = 25
	}
	lang := strings.TrimSpace(req.Language)
	if lang == "" {
		lang = "auto"
	}

	return r.jobManager.Submit("media.transcribe", "离线转写 · "+filepath.Base(inPath), func(ctx context.Context, report jobs.Reporter) (string, error) {
		ffBin, ffOK := r.lookup("ffmpeg")
		workDir, err := os.MkdirTemp(r.tempDir, "mote-asr-*")
		if err != nil {
			return "", err
		}
		defer func() { _ = os.RemoveAll(workDir) }()

		var chunkFiles []string
		var chunkStarts []float64
		var chunkEnds []float64

		if ffOK {
			probe, _ := r.ProbeMedia(ctx, inPath)
			report(10, "提取 16kHz 单声道并自动分段", filepath.Base(inPath))
			segPattern := filepath.Join(workDir, "seg_%04d.wav")
			_, segErr := process.RunOneShot(ctx, process.StartOptions{
				Name:       "ffmpeg-asr-seg",
				Executable: ffBin,
				Args: []string{
					"-y", "-hide_banner", "-loglevel", "error",
					"-i", inPath, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le",
					"-f", "segment", "-segment_time", strconv.Itoa(chunkSec),
					segPattern,
				},
			})
			if segErr != nil {
				return "", fmt.Errorf("提取分段 16kHz 音轨失败: %w", segErr)
			}
			chunkFiles, _ = filepath.Glob(filepath.Join(workDir, "seg_*.wav"))
			for i := range chunkFiles {
				s := float64(i * chunkSec)
				e := s + float64(chunkSec)
				if probe.DurationSec > 0 && e > probe.DurationSec {
					e = probe.DurationSec
				}
				chunkStarts = append(chunkStarts, s)
				chunkEnds = append(chunkEnds, e)
			}
		} else {
			if strings.ToLower(filepath.Ext(inPath)) != ".wav" {
				return "", fmt.Errorf("转写非 WAV 音视频需要先安装 FFmpeg 提取 16kHz 音轨")
			}
			chunkFiles = []string{inPath}
			chunkStarts = []float64{0}
			chunkEnds = []float64{float64(chunkSec)}
		}

		segments := make([]TranscriptSegment, 0, len(chunkFiles))
		for i, wav := range chunkFiles {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			pct := 15 + int(float64(i)/math.Max(1, float64(len(chunkFiles)))*80.0)
			report(pct, fmt.Sprintf("Sherpa-ONNX 推理 %d/%d 段", i+1, len(chunkFiles)), filepath.Base(wav))

			args := []string{
				"--sense-voice-model=" + modelFile,
				"--tokens=" + tokensFile,
				"--sense-voice-language=" + lang,
				"--num-threads=4",
			}
			if req.UseITN {
				args = append(args, "--sense-voice-use-itn=true")
			}
			args = append(args, wav)

			out, runErr := process.RunOneShot(ctx, process.StartOptions{
				Name:       "sherpa-onnx",
				Executable: shBin,
				Args:       args,
			})
			if runErr != nil {
				return "", fmt.Errorf("Sherpa-ONNX 推理失败: %w (%s)", runErr, tailLine(out))
			}
			txt := extractSherpaRecognizedText(out)
			if txt != "" {
				segments = append(segments, TranscriptSegment{
					Index:    len(segments) + 1,
					StartSec: chunkStarts[i],
					EndSec:   chunkEnds[i],
					Text:     txt,
				})
			}
		}

		base := strings.TrimSuffix(inPath, filepath.Ext(inPath))
		srtPath := base + ".srt"
		jsonPath := base + ".mote-transcript.json"
		doc := TranscriptDocument{
			SourcePath: inPath,
			SRTPath:    srtPath,
			JSONPath:   jsonPath,
			Segments:   segments,
			PlainText:  joinSegmentText(segments),
		}
		if err = persistence.AtomicWriteFile(srtPath, []byte(FormatSRT(segments)), 0o644); err != nil {
			return "", err
		}
		if rawJSON, mErr := json.MarshalIndent(doc, "", "  "); mErr == nil {
			_ = persistence.AtomicWriteFile(jsonPath, rawJSON, 0o644)
		}
		return srtPath, nil
	}), nil
}

// ReadTranscript 从 .mote-transcript.json 或标准 .srt 文件加载结构化字幕片段供前端交互编辑。
func ReadTranscript(filePath string) (TranscriptDocument, error) {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	raw, err := os.ReadFile(clean)
	if err != nil {
		return TranscriptDocument{}, err
	}
	if strings.HasSuffix(strings.ToLower(clean), ".json") {
		var doc TranscriptDocument
		if err = json.Unmarshal(raw, &doc); err != nil {
			return TranscriptDocument{}, err
		}
		if doc.Segments == nil {
			doc.Segments = []TranscriptSegment{}
		}
		return doc, nil
	}
	segs := ParseSRT(string(raw))
	return TranscriptDocument{
		SRTPath:   clean,
		Segments:  segs,
		PlainText: joinSegmentText(segs),
	}, nil
}

// ExportTranscript 将用户在前端校对后的字幕片段原子写入为 .srt / .vtt / .txt / .md。
func ExportTranscript(outputPath, format string, segments []TranscriptSegment) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(outputPath))
	if clean == "" || clean == "." {
		return "", fmt.Errorf("导出路径不能为空")
	}
	var content string
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "vtt":
		content = FormatVTT(segments)
	case "txt":
		content = joinSegmentText(segments) + "\n"
	case "md", "markdown":
		var b strings.Builder
		for _, s := range segments {
			b.WriteString(fmt.Sprintf("- **[%s]** %s\n", formatClockShort(s.StartSec), strings.TrimSpace(s.Text)))
		}
		content = b.String()
	default:
		content = FormatSRT(segments)
	}
	if err := persistence.AtomicWriteFile(clean, []byte(content), 0o644); err != nil {
		return "", err
	}
	return clean, nil
}

func extractSherpaRecognizedText(raw string) string {
	// Sherpa-ONNX 输出常在日志后带 JSON {"text": "..."} 或最后一行识别文本
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "{") && strings.Contains(trimmed, `"text"`) {
			var obj struct {
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(trimmed), &obj) == nil && strings.TrimSpace(obj.Text) != "" {
				return strings.TrimSpace(obj.Text)
			}
		}
	}
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t != "" && !strings.HasPrefix(t, "----") && !strings.HasPrefix(t, "Elapsed") && !strings.Contains(t, ".wav") {
			return t
		}
	}
	return ""
}

func FormatSRT(segments []TranscriptSegment) string {
	var b strings.Builder
	for i, s := range segments {
		b.WriteString(fmt.Sprintf("%d\n%s --> %s\n%s\n\n", i+1, formatSRTTimestamp(s.StartSec), formatSRTTimestamp(s.EndSec), strings.TrimSpace(s.Text)))
	}
	return b.String()
}

func FormatVTT(segments []TranscriptSegment) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, s := range segments {
		b.WriteString(fmt.Sprintf("%s --> %s\n%s\n\n", formatVTTTimestamp(s.StartSec), formatVTTTimestamp(s.EndSec), strings.TrimSpace(s.Text)))
	}
	return b.String()
}

var srtTimeRe = regexp.MustCompile(`(\d{2}):(\d{2}):(\d{2})[,.](\d{3})\s*-->\s*(\d{2}):(\d{2}):(\d{2})[,.](\d{3})`)

func ParseSRT(raw string) []TranscriptSegment {
	blocks := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n\n")
	segs := make([]TranscriptSegment, 0, len(blocks))
	for _, blk := range blocks {
		lines := strings.Split(strings.TrimSpace(blk), "\n")
		for idx, l := range lines {
			m := srtTimeRe.FindStringSubmatch(l)
			if len(m) == 9 {
				start := hmsToSec(m[1], m[2], m[3], m[4])
				end := hmsToSec(m[5], m[6], m[7], m[8])
				text := strings.TrimSpace(strings.Join(lines[idx+1:], "\n"))
				if text != "" {
					segs = append(segs, TranscriptSegment{Index: len(segs) + 1, StartSec: start, EndSec: end, Text: text})
				}
				break
			}
		}
	}
	return segs
}

func hmsToSec(h, m, s, ms string) float64 {
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	ss, _ := strconv.Atoi(s)
	milli, _ := strconv.Atoi(ms)
	return float64(hh*3600+mm*60+ss) + float64(milli)/1000.0
}

func formatSRTTimestamp(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	totalMs := int(math.Round(sec * 1000))
	h := totalMs / 3600000
	m := (totalMs % 3600000) / 60000
	s := (totalMs % 60000) / 1000
	ms := totalMs % 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

func formatVTTTimestamp(sec float64) string {
	return strings.ReplaceAll(formatSRTTimestamp(sec), ",", ".")
}

func formatClockShort(sec float64) string {
	t := int(math.Max(0, sec))
	return fmt.Sprintf("%02d:%02d", t/60, t%60)
}

func joinSegmentText(segs []TranscriptSegment) string {
	parts := make([]string, 0, len(segs))
	for _, s := range segs {
		if t := strings.TrimSpace(s.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}
