package media

import "testing"

func TestFFprobeAndTranscodeArgMapping(t *testing.T) {
	sampleJSON := `{
		"format": {"format_name": "mov,mp4", "duration": "125.4", "bit_rate": "2400000"},
		"streams": [
			{"codec_type": "video", "codec_name": "h264", "width": 1920, "height": 1080},
			{"codec_type": "audio", "codec_name": "aac"}
		]
	}`
	res := parseFFprobeJSON("/tmp/demo.mp4", 35000000, sampleJSON)
	if res.Width != 1920 || res.Height != 1080 || res.VideoCodec != "h264" || res.AudioCodec != "aac" || res.BitrateKbps != 2400 {
		t.Fatalf("unexpected ffprobe parse result: %+v", res)
	}

	ext, args := resolveTranscodeArgs("mp3", 23, true)
	if ext != ".mp3" || len(args) < 4 {
		t.Fatalf("unexpected mp3 args: ext=%s args=%v", ext, args)
	}
}
