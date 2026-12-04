package media

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestFFprobeProgressGPUAndSRTRoundtrip(t *testing.T) {
	sampleJSON := `{
		"format": {"format_name": "mov,mp4", "duration": "125.4", "bit_rate": "2400000"},
		"streams": [
			{"index": 0, "codec_type": "video", "codec_name": "h264", "width": 1920, "height": 1080, "avg_frame_rate": "60000/1001"},
			{"index": 1, "codec_type": "audio", "codec_name": "aac", "sample_rate": "48000", "channels": 2, "tags": {"language": "zh"}},
			{"index": 2, "codec_type": "subtitle", "codec_name": "mov_text", "tags": {"language": "en", "title": "English"}}
		]
	}`
	res := parseFFprobeJSON("/tmp/demo.mp4", 35000000, sampleJSON)
	if res.Width != 1920 || res.Height != 1080 || res.FPS < 59.9 || len(res.AudioTracks) != 1 || len(res.SubtitleTracks) != 1 {
		t.Fatalf("unexpected ffprobe parse result: %+v", res)
	}

	// GPU 硬编选择 & 目标体积码率反推
	if enc := pickVideoEncoder("mp4_h264", "auto", []string{"h264_nvenc"}); enc != "h264_nvenc" {
		t.Fatalf("expected h264_nvenc, got %s", enc)
	}
	ext, args := resolveTranscodeArgsPro("mp4_h264", TranscodeRequest{
		TargetSizeMB: 10,
		ScaleHeight:  720,
		Loudnorm:     true,
		Encoder:      "cpu",
	}, 23, 60, nil)
	joined := strings.Join(args, " ")
	if ext != ".mp4" || !strings.Contains(joined, "-b:v") || !strings.Contains(joined, "scale=-2:720") || !strings.Contains(joined, "loudnorm") {
		t.Fatalf("unexpected transcode args: ext=%s args=%s", ext, joined)
	}

	// 真实进度解析器
	sp := ""
	ParseFFmpegProgressLine("speed=3.5x", 100, &sp)
	pct, detail, hit := ParseFFmpegProgressLine("out_time_us=42000000", 100, &sp)
	if !hit || pct != 42 || !strings.Contains(detail, "3.5x") {
		t.Fatalf("unexpected progress parse: pct=%d detail=%q hit=%v", pct, detail, hit)
	}

	// SRT / VTT / 文件导出往返
	segs := []TranscriptSegment{
		{Index: 1, StartSec: 1.25, EndSec: 4.5, Text: "你好，这是 Mote 离线转写测试。"},
		{Index: 2, StartSec: 5.0, EndSec: 9.75, Text: "支持时间轴精准校对与字幕烧录。"},
	}
	srt := FormatSRT(segs)
	parsed := ParseSRT(srt)
	if len(parsed) != 2 || parsed[0].Text != segs[0].Text || parsed[1].EndSec != 9.75 {
		t.Fatalf("SRT roundtrip mismatch: %+v", parsed)
	}
	outVTT := filepath.Join(t.TempDir(), "sub.vtt")
	if _, err := ExportTranscript(outVTT, "vtt", segs); err != nil {
		t.Fatalf("ExportTranscript vtt failed: %v", err)
	}
}
