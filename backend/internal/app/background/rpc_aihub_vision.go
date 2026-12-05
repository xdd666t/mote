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
	reg("aihub.updateSettings", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.SettingsPatchInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpdateSettings(ctx, p)
	})
	reg("aihub.importLocal", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ImportLocal(ctx, p.Platform)
	})
	reg("aihub.importTokens", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
			Raw      string `json:"raw"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, cnt, err := g.AIHubRuntime.ImportTokens(ctx, p.Platform, p.Raw)
		return map[string]any{"snapshot": snap, "importedCount": cnt}, err
	})
	reg("aihub.startOAuth", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform        string `json:"platform"`
			Mode            string `json:"mode"`
			ReauthAccountID string `json:"reauthAccountId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.StartOAuth(ctx, p.Platform, p.Mode, p.ReauthAccountID)
	})
	reg("aihub.submitOAuthCallback", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform    string `json:"platform"`
			LoginID     string `json:"loginId"`
			CallbackURL string `json:"callbackUrl"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.SubmitOAuthCallback(ctx, p.Platform, p.LoginID, p.CallbackURL)
	})
	reg("aihub.cancelOAuth", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			LoginID string `json:"loginId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.CancelOAuth(p.LoginID), nil
	})
	reg("aihub.upsertCodexApiKey", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.CodexAPIKeyInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertCodexAPIKey(ctx, p)
	})
	reg("aihub.deleteAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteAccount(ctx, p.Platform, p.ID)
	})
	reg("aihub.reorderAccounts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform   string   `json:"platform"`
			OrderedIDs []string `json:"orderedIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ReorderAccounts(ctx, p.Platform, p.OrderedIDs)
	})
	reg("aihub.updateAccountMeta", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string   `json:"platform"`
			ID       string   `json:"id"`
			Notes    string   `json:"notes"`
			Tags     []string `json:"tags"`
			GroupID  *string  `json:"groupId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpdateAccountMeta(ctx, p.Platform, p.ID, p.Notes, p.Tags, p.GroupID)
	})
	reg("aihub.refreshAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Force    bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.RefreshAccount(ctx, p.Platform, p.ID, p.Force)
	})
	reg("aihub.refreshAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Scope string `json:"scope"`
			Force bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.RefreshAll(ctx, p.Scope, p.Force)
	})
	reg("aihub.switchAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform      string `json:"platform"`
			ID            string `json:"id"`
			RestartClient *bool  `json:"restartClient"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.SwitchAccount(ctx, p.Platform, p.ID, p.RestartClient)
	})
	reg("aihub.workbuddyCheckinStatus", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.GetWorkBuddyCheckinStatus(ctx, p.ID)
	})
	reg("aihub.workbuddyCheckin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, state, err := g.AIHubRuntime.PerformWorkBuddyCheckin(ctx, p.ID)
		return map[string]any{"snapshot": snap, "state": state}, err
	})
	reg("aihub.exportAccounts", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		content, err := g.AIHubRuntime.ExportAccounts(p.Platform)
		return map[string]any{"content": content}, err
	})
	g.registerAIHubTransferRPC()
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
