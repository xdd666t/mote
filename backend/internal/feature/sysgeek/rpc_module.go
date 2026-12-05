package sysgeek

import (
	"context"
	"encoding/json"

	"mote/backend/internal/core/contract"
)

// Contract 返回系统高权限、隐私安全与极客工具工坊的自治契约清单。
func Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:               "sysgeek",
		RPCPrefixes:      []string{"sys."},
		FrontendPkg:      "feature/sysgeek-ui",
		TraceConstPrefix: "SysGeek",
		Trace: &contract.TraceNamespace{
			Prefix: "sysgeek",
			Defaults: map[string]string{
				"sysgeek.active_tool":        "ports",
				"sysgeek.ports_proto":        "ALL",
				"sysgeek.ports_query":        "",
				"sysgeek.ports_auto_refresh": "false",
				"sysgeek.env_query":          "",
				"sysgeek.files_subtab":       "lan",
				"sysgeek.lan_dir":            "",
				"sysgeek.lan_port":           "18330",
				"sysgeek.lan_allow_up":       "true",
				"sysgeek.rename_dir":         "",
				"sysgeek.rename_regex":       "false",
				"sysgeek.rename_seq":         "false",
				"sysgeek.rename_case":        "keep",
				"sysgeek.dedup_dir":          "",
				"sysgeek.dedup_min_kb":       "4",
				"sysgeek.archive_fmt":        "7z",
				"sysgeek.archive_level":      "5",
				"sysgeek.ripgrep_dir":        "",
				"sysgeek.ripgrep_pattern":    "",
				"sysgeek.ripgrep_glob":       "",
				"sysgeek.ripgrep_regex":      "false",
				"sysgeek.ripgrep_case":       "false",
				"sysgeek.cleanup_mode":       "duplicates",
				"sysgeek.cleanup_dir":        "",
				"sysgeek.dev_json_mode":      "jsonpath",
				"sysgeek.dev_json_expr":      "$.engines[*].id",
				"sysgeek.dev_convert_mode":   "convert",
				"sysgeek.dev_convert_src":    "json",
				"sysgeek.dev_convert_dst":    "yaml",
				"sysgeek.dev_sql_dialect":    "postgresql",
				"sysgeek.dev_jwt_sub":        "jwt",
				"sysgeek.dev_jwt_alg":        "HS256",
				"sysgeek.dev_regex_flags":    "g",
				"sysgeek.dev_cron_expr":      "0 9 * * 1-5",
				"sysgeek.dev_crypto_sub":     "hash",
				"sysgeek.dev_sm_algo":        "sm4",
				"sysgeek.dev_diff_sub":       "diff",
			},
			NonPortableKeys: []string{
				"sysgeek.lan_dir",
				"sysgeek.rename_dir",
				"sysgeek.dedup_dir",
				"sysgeek.ripgrep_dir",
				"sysgeek.cleanup_dir",
			},
		},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "sys.availability", ReqTS: "Record<string, never>", RespTS: "{ sevenZipReady: boolean; ripgrepReady: boolean; czkawkaReady: boolean }"},
			{Method: "sys.hostsSnapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "sys.upsertHostsProfile", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "sys.deleteHostsProfile", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
			{Method: "sys.composeHosts", ReqTS: "Record<string, never>", RespTS: "{ content: string }"},
			{Method: "sys.applyHosts", ReqTS: "{ content: string }", RespTS: "{ message: string }"},
			{Method: "sys.flushDNS", ReqTS: "Record<string, never>", RespTS: "{ message: string }"},
			{Method: "sys.listPorts", ReqTS: "Record<string, never>", RespTS: "{ ports: unknown[] }"},
			{Method: "sys.killProcess", ReqTS: "{ pid: number }", RespTS: "{ ok: boolean }"},
			{Method: "sys.inspectEnv", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "sys.saveUserPath", ReqTS: "{ entries: string[] }", RespTS: "{ backupPath: string }"},
			{Method: "sys.upsertUserEnv", ReqTS: "{ key: string; value: string }", RespTS: "{ backupPath: string }"},
			{Method: "sys.deleteUserEnv", ReqTS: "{ key: string }", RespTS: "{ backupPath: string }"},
			{Method: "sys.archiveList", ReqTS: "{ archivePath: string; password?: string }", RespTS: "Record<string, unknown>"},
			{Method: "sys.archiveExtract", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "sys.archiveCreate", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "sys.ripgrepSearch", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "sys.scanDiskCleanup", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "sys.trashCleanupFiles", ReqTS: "{ paths: string[] }", RespTS: "{ trashed: number }"},
			{Method: "sys.ageEncrypt", ReqTS: "{ inputPath: string; outputPath?: string; passphrase: string }", RespTS: "Record<string, unknown>"},
			{Method: "sys.ageDecrypt", ReqTS: "{ inputPath: string; outputPath?: string; passphrase: string }", RespTS: "Record<string, unknown>"},
			{Method: "sys.previewRename", ReqTS: "Record<string, unknown>", RespTS: "{ items: unknown[] }"},
			{Method: "sys.executeRename", ReqTS: "Record<string, unknown>", RespTS: "{ renamed: number }"},
			{Method: "sys.undoRename", ReqTS: "Record<string, never>", RespTS: "{ restored: number }"},
			{Method: "sys.scanDuplicates", ReqTS: "{ rootDir: string; minSizeBytes?: number }", RespTS: "Record<string, unknown>"},
			{Method: "sys.lanShareStatus", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "sys.lanShareStart", ReqTS: "{ shareDir: string; port?: number; allowUpload?: boolean }", RespTS: "Record<string, unknown>"},
			{Method: "sys.lanShareStop", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "sys.lanShareSetText", ReqTS: "{ text: string }", RespTS: "Record<string, unknown>"},
		},
	}
}

// RegisterRPC 自治注册系统极客工坊全部 RPC 方法。
func (r *Runtime) RegisterRPC(reg contract.RPCRegistrar) {
	bind := reg.Register

	bind("sys.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.Availability(), nil
	})
	bind("sys.hostsSnapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.HostsSnapshot(), nil
	})
	bind("sys.upsertHostsProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[HostsProfile](raw)
		if err != nil {
			return nil, err
		}
		return r.UpsertHostsProfile(ctx, p)
	})
	bind("sys.deleteHostsProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteHostsProfile(ctx, p.ID)
	})
	bind("sys.composeHosts", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"content": r.ComposeEnabledHosts()}, nil
	})
	bind("sys.applyHosts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Content string `json:"content"` }](raw)
		if err != nil {
			return nil, err
		}
		msg, err := r.ApplyHostsContent(ctx, p.Content)
		return map[string]any{"message": msg}, err
	})
	bind("sys.flushDNS", func(ctx context.Context, _ json.RawMessage) (any, error) {
		msg, err := r.FlushDNS(ctx)
		return map[string]any{"message": msg}, err
	})
	bind("sys.archiveList", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ArchivePath string `json:"archivePath"`
			Password    string `json:"password"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.ListArchive(ctx, p.ArchivePath, p.Password)
	})
	bind("sys.archiveExtract", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[ArchiveExtractRequest](raw)
		if err != nil {
			return nil, err
		}
		return r.ExtractArchive(ctx, p)
	})
	bind("sys.archiveCreate", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[ArchiveCreateRequest](raw)
		if err != nil {
			return nil, err
		}
		return r.CreateArchive(ctx, p)
	})
	bind("sys.ripgrepSearch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[RipgrepSearchRequest](raw)
		if err != nil {
			return nil, err
		}
		return r.RipgrepSearch(ctx, p)
	})
	bind("sys.scanDiskCleanup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[CleanupScanRequest](raw)
		if err != nil {
			return nil, err
		}
		return r.ScanDiskCleanup(ctx, p)
	})
	bind("sys.trashCleanupFiles", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
		if err != nil {
			return nil, err
		}
		n, err := r.TrashCleanupFiles(p.Paths)
		return map[string]any{"trashed": n}, err
	})
	bind("sys.listPorts", func(ctx context.Context, _ json.RawMessage) (any, error) {
		list, err := r.ListListeningPorts(ctx)
		if list == nil {
			list = []PortEntry{}
		}
		return map[string]any{"ports": list}, err
	})
	bind("sys.killProcess", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ PID int `json:"pid"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, r.KillProcessByPID(ctx, p.PID)
	})
	bind("sys.inspectEnv", func(_ context.Context, _ json.RawMessage) (any, error) {
		return InspectEnvironment(), nil
	})
	bind("sys.saveUserPath", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Entries []string `json:"entries"` }](raw)
		if err != nil {
			return nil, err
		}
		bak, err := r.SaveUserPath(ctx, p.Entries)
		return map[string]any{"backupPath": bak}, err
	})
	bind("sys.upsertUserEnv", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}](raw)
		if err != nil {
			return nil, err
		}
		bak, err := r.UpsertUserEnvVar(ctx, p.Key, p.Value)
		return map[string]any{"backupPath": bak}, err
	})
	bind("sys.deleteUserEnv", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Key string `json:"key"` }](raw)
		if err != nil {
			return nil, err
		}
		bak, err := r.DeleteUserEnvVar(ctx, p.Key)
		return map[string]any{"backupPath": bak}, err
	})
	bind("sys.ageEncrypt", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Passphrase string `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return EncryptFileAge(p.InputPath, p.OutputPath, p.Passphrase)
	})
	bind("sys.ageDecrypt", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Passphrase string `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return DecryptFileAge(p.InputPath, p.OutputPath, p.Passphrase)
	})
	bind("sys.previewRename", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[RenamePlanRequest](raw)
		if err != nil {
			return nil, err
		}
		items, err := PreviewBatchRename(p)
		if items == nil {
			items = []RenamePreviewItem{}
		}
		return map[string]any{"items": items}, err
	})
	bind("sys.executeRename", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[RenamePlanRequest](raw)
		if err != nil {
			return nil, err
		}
		n, err := r.ExecuteBatchRename(p)
		return map[string]any{"renamed": n}, err
	})
	bind("sys.undoRename", func(_ context.Context, _ json.RawMessage) (any, error) {
		n, err := r.UndoLastRename()
		return map[string]any{"restored": n}, err
	})
	bind("sys.scanDuplicates", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			RootDir      string `json:"rootDir"`
			MinSizeBytes int64  `json:"minSizeBytes"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return ScanDuplicates(ctx, p.RootDir, p.MinSizeBytes)
	})
	bind("sys.lanShareStatus", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.LANShareStatus(), nil
	})
	bind("sys.lanShareStart", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ShareDir    string `json:"shareDir"`
			Port        int    `json:"port"`
			AllowUpload bool   `json:"allowUpload"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.StartLANShare(p.ShareDir, p.Port, p.AllowUpload)
	})
	bind("sys.lanShareStop", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.StopLANShare(ctx), nil
	})
	bind("sys.lanShareSetText", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Text string `json:"text"` }](raw)
		if err != nil {
			return nil, err
		}
		return r.SetLANSharedText(p.Text), nil
	})
}
