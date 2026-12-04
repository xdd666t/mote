package background

import (
	"context"
	"encoding/json"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/feature/doc"
	"mote/backend/internal/feature/media"
)

func (g *RuntimeGraph) registerDocRPC() {
	reg := g.RPCServer.Register

	reg("doc.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.DocRuntime.Availability(), nil
	})
	reg("doc.inspectPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.InspectPDF(ctx, p.Path)
	})
	reg("doc.mergePDFs", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPaths []string `json:"inputPaths"`
			OutputPath string   `json:"outputPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.MergePDFs(ctx, p.InputPaths, p.OutputPath)
	})
	reg("doc.splitPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath string `json:"inputPath"`
			OutDir    string `json:"outDir"`
			Span      int    `json:"span"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.SplitPDF(ctx, p.InputPath, p.OutDir, p.Span)
	})
	reg("doc.extractPages", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			PageRanges string `json:"pageRanges"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ExtractPages(ctx, p.InputPath, p.OutputPath, p.PageRanges)
	})
	reg("doc.rotatePDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Rotation   int    `json:"rotation"`
			PageRanges string `json:"pageRanges"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.RotatePDF(ctx, p.InputPath, p.OutputPath, p.Rotation, p.PageRanges)
	})
	reg("doc.watermarkPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string  `json:"inputPath"`
			OutputPath string  `json:"outputPath"`
			Text       string  `json:"text"`
			Opacity    float64 `json:"opacity"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.WatermarkPDF(ctx, p.InputPath, p.OutputPath, p.Text, p.Opacity)
	})
	reg("doc.watermarkPDFImage", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string  `json:"inputPath"`
			OutputPath string  `json:"outputPath"`
			PNGBase64  string  `json:"pngBase64"`
			Opacity    float64 `json:"opacity"`
			Scale      float64 `json:"scale"`
			Rotation   int     `json:"rotation"`
			PageRanges string  `json:"pageRanges"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.WatermarkPDFWithImage(ctx, p.InputPath, p.OutputPath, p.PNGBase64, p.Opacity, p.Scale, p.Rotation, p.PageRanges)
	})
	reg("doc.encryptPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			UserPW     string `json:"userPw"`
			OwnerPW    string `json:"ownerPw"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.EncryptPDF(ctx, p.InputPath, p.OutputPath, p.UserPW, p.OwnerPW)
	})
	reg("doc.decryptPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Password   string `json:"password"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.DecryptPDF(ctx, p.InputPath, p.OutputPath, p.Password)
	})
	reg("doc.optimizePDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.OptimizePDF(ctx, p.InputPath, p.OutputPath)
	})
	reg("doc.imagesToPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ImagePaths []string `json:"imagePaths"`
			OutputPath string   `json:"outputPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ImagesToPDF(ctx, p.ImagePaths, p.OutputPath)
	})
	reg("doc.extractPDFImages", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath string `json:"inputPath"`
			OutDir    string `json:"outDir"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ExtractPDFImages(ctx, p.InputPath, p.OutDir)
	})
	reg("doc.inspectOfficeMeta", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return doc.InspectOfficeMetadata(p.Path)
	})
	reg("doc.scrubOfficeMeta", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		out, err := doc.ScrubOfficeMetadata(p.Path)
		return map[string]any{"outputPath": out}, err
	})
	reg("doc.runOCR", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ImagePath string `json:"imagePath"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.RunOfflineOCR(ctx, p.ImagePath)
	})
	reg("doc.runOCRBatch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ImagePaths []string `json:"imagePaths"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.RunOCRBatch(ctx, p.ImagePaths)
	})
	reg("doc.convertDocument", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[doc.ConvertDocRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ConvertDocument(ctx, p)
	})
	reg("doc.compileTypstPreview", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Source string `json:"source"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.CompileTypstPreview(ctx, p.Source)
	})
	reg("doc.saveBlob", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[doc.SaveDocBlobRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.SaveBlob(p)
	})
}

func (g *RuntimeGraph) registerMediaRPC() {
	reg := g.RPCServer.Register

	reg("media.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.MediaRuntime.Availability(), nil
	})
	reg("media.probe", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.ProbeMedia(ctx, p.Path)
	})
	reg("media.extractTimeline", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.ExtractTimelinePreview(ctx, p.Path)
	})
	reg("media.trimLossless", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.TrimRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitTrimLossless(p)
	})
	reg("media.transcode", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.TranscodeRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitTranscode(p)
	})
	reg("media.makeGIF", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.GIFRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitMakeGIF(p)
	})
	reg("media.concatVideos", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.ConcatRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitConcatVideos(p)
	})
	reg("media.burnSubtitle", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.BurnSubtitleRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitBurnSubtitle(p)
	})
	reg("media.probeYTDLP", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.YTDLPProbeRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.ProbeYTDLP(ctx, p)
	})
	reg("media.downloadYTDLP", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.YTDLPDownloadRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitYTDLPDownload(p)
	})
	reg("media.transcribeOffline", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.TranscribeRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitOfflineTranscribe(p)
	})
	reg("media.readTranscript", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return media.ReadTranscript(p.Path)
	})
	reg("media.exportTranscript", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			OutputPath string                    `json:"outputPath"`
			Format     string                    `json:"format"`
			Segments   []media.TranscriptSegment `json:"segments"`
		}](raw)
		if err != nil {
			return nil, err
		}
		out, err := media.ExportTranscript(p.OutputPath, p.Format, p.Segments)
		return map[string]any{"outputPath": out}, err
	})
}
