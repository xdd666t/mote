package background

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/feature/aihub"
	"mote/backend/internal/feature/vision"
)

func (g *RuntimeGraph) registerAIHubRPC() {
	reg := g.RPCServer.Register

	reg("aihub.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.Snapshot(), nil
	})
	reg("aihub.upsertAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.AccountUpsertInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertAccount(ctx, p)
	})
	reg("aihub.deleteAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteAccount(ctx, p.ID)
	})
	reg("aihub.reorderAccounts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			OrderedIDs []string `json:"orderedIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ReorderAccounts(ctx, p.OrderedIDs)
	})
	reg("aihub.activateAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ActivateAccount(ctx, p.ID)
	})
	reg("aihub.captureCurrentCLI", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Target string `json:"target"`
			Name   string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.CaptureCurrentCLI(ctx, p.Target, p.Name)
	})
	reg("aihub.probeQuota", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ProbeAccountQuota(ctx, p.ID)
	})
	reg("aihub.upsertMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.MCPServerSpec](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertMCPServer(ctx, p)
	})
	reg("aihub.deleteMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteMCPServer(ctx, p.ID)
	})
	reg("aihub.syncMCPToTarget", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Target string `json:"target"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.SyncMCPToTarget(ctx, p.Target)
	})
	reg("aihub.restoreSnapshot", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ SnapshotID string `json:"snapshotId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.RestoreSnapshot(ctx, p.SnapshotID)
	})
	reg("aihub.usageStats", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.ScanLocalUsage(), nil
	})
	reg("aihub.previewSwitchDiff", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.PreviewSwitchDiff(p.ID)
	})
	reg("aihub.readRawConfig", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Target string `json:"target"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ReadRawCLIConfig(p.Target)
	})
	reg("aihub.saveRawConfig", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Target  string `json:"target"`
			Content string `json:"content"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.SaveRawCLIConfig(ctx, p.Target, p.Content)
	})
	reg("aihub.testMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.MCPServerSpec](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.TestMCPServer(ctx, p), nil
	})
	reg("aihub.listGlobalRules", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"rules": g.AIHubRuntime.ListGlobalRules()}, nil
	})
	reg("aihub.saveGlobalRule", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			RuleID  string `json:"ruleId"`
			Content string `json:"content"`
		}](raw)
		if err != nil {
			return nil, err
		}
		rules, err := g.AIHubRuntime.SaveGlobalRule(ctx, p.RuleID, p.Content)
		return map[string]any{"rules": rules}, err
	})
}

func (g *RuntimeGraph) registerVisionRPC() {
	reg := g.RPCServer.Register

	reg("vision.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.VisionRuntime.Availability(), nil
	})
	reg("vision.inspect", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.InspectImage(ctx, p.Path)
	})
	reg("vision.processBatch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.BatchProcessRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.ProcessBatch(ctx, p)
	})
	reg("vision.scrubExif", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.ScrubExifWithEngine(ctx, p.Paths)
	})
	reg("vision.upscaleAI", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.AIUpscaleRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.SubmitAIUpscale(p)
	})
	reg("vision.upscaleBatch", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.BatchUpscaleRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.SubmitAIUpscaleBatch(p)
	})
	reg("vision.discoverUpscaleModels", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			CustomDir string `json:"customDir"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"models": g.VisionRuntime.DiscoverModels(p.CustomDir)}, nil
	})
	reg("vision.saveBlob", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.SaveBlobRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.SaveBlob(p)
	})
	reg("vision.pickSavePath", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Title       string   `json:"title"`
			DefaultName string   `json:"defaultName"`
			Extensions  []string `json:"extensions"`
		}](raw)
		if err != nil {
			return nil, err
		}
		var filters []foundation.FileFilter
		if len(p.Extensions) > 0 {
			filters = []foundation.FileFilter{{Name: "导出文件", Extensions: p.Extensions}}
		}
		dest, pickErr := foundation.SaveFileDialog(p.Title, p.DefaultName, filters)
		if pickErr != nil || strings.TrimSpace(dest) == "" {
			return map[string]any{"path": nil}, nil
		}
		return map[string]any{"path": dest}, nil
	})
	reg("vision.kvGet", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Key string `json:"key"` }](raw)
		if err != nil {
			return nil, err
		}
		payload, found, err := g.VisionRuntime.KVGet(ctx, p.Key)
		if err != nil {
			return nil, err
		}
		return map[string]any{"found": found, "payload": payload}, nil
	})
	reg("vision.kvPut", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Key     string `json:"key"`
			Payload string `json:"payload"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err := g.VisionRuntime.KVPut(ctx, p.Key, p.Payload); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	reg("vision.kvDelete", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Key string `json:"key"` }](raw)
		if err != nil {
			return nil, err
		}
		if err := g.VisionRuntime.KVDelete(ctx, p.Key); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	reg("vision.kvList", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Prefix string `json:"prefix"` }](raw)
		if err != nil {
			return nil, err
		}
		entries, err := g.VisionRuntime.KVList(ctx, p.Prefix)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": entries}, nil
	})
	reg("vision.onlineSearch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.OnlineSearchRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.Online().Search(ctx, p)
	})
	reg("vision.onlineSuggest", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Query string `json:"query"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"suggestions": g.VisionRuntime.Online().Suggest(ctx, p.Query)}, nil
	})
}

func (g *RuntimeGraph) registerVisionHTTP() {
	g.RPCServer.RegisterHTTPHandler("/api/vision/online-binary", g.handleVisionOnlineBinary)
	g.RPCServer.RegisterHTTPHandler("/api/vision/reverse-search", g.handleVisionReverseSearch)
	g.RPCServer.RegisterHTTPHandler("/api/vision/write-file", g.handleVisionWriteFile)
}

func (g *RuntimeGraph) handleVisionOnlineBinary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !g.RPCServer.CheckAuth(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	q := r.URL.Query()
	res, err := g.VisionRuntime.Online().FetchBinary(
		r.Context(),
		q.Get("token"),
		q.Get("preferThumb") == "1",
		q.Get("strictOriginal") == "1",
	)
	if err != nil {
		writeVisionJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", res.MimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Mote-Ext", res.Ext)
	w.Header().Set("X-Mote-Width", strconv.Itoa(res.Width))
	w.Header().Set("X-Mote-Height", strconv.Itoa(res.Height))
	if res.DegradedToThumb {
		w.Header().Set("X-Mote-Degraded-To-Thumb", "1")
	} else {
		w.Header().Set("X-Mote-Degraded-To-Thumb", "0")
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.Bytes)
}

func (g *RuntimeGraph) handleVisionReverseSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !g.RPCServer.CheckAuth(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	const maxBody = 8*1024*1024 + 1
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		writeVisionJSONError(w, http.StatusBadRequest, "读取查询图片失败")
		return
	}
	res, err := g.VisionRuntime.Online().ReverseSearchByImage(r.Context(), data)
	if err != nil {
		writeVisionJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (g *RuntimeGraph) handleVisionWriteFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !g.RPCServer.CheckAuth(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	const maxBody = 200*1024*1024 + 1
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		writeVisionJSONError(w, http.StatusBadRequest, "读取写入数据失败")
		return
	}
	targetPath, _ := url.QueryUnescape(strings.TrimSpace(r.Header.Get("X-Vision-Target-Path")))
	outputDir, _ := url.QueryUnescape(strings.TrimSpace(r.Header.Get("X-Vision-Dir")))
	fileName, _ := url.QueryUnescape(strings.TrimSpace(r.Header.Get("X-Vision-File-Name")))
	if fileName == "" {
		fileName = strings.TrimSpace(r.URL.Query().Get("name"))
	}

	var result vision.SaveBlobResult
	if targetPath != "" {
		result, err = g.VisionRuntime.WriteExactPath(targetPath, data)
	} else {
		result, err = g.VisionRuntime.SaveBinaryFile(data, fileName, outputDir, "")
	}
	if err != nil {
		writeVisionJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func writeVisionJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
}
