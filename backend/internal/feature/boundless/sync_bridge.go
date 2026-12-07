package boundless

import (
	"context"
	"reflect"
	"sort"
	"strings"
)

// PortableConfig 描述可跨机同步的无界扩展偏好配置（不强制篡改本机安装态）。
type PortableConfig struct {
	Mode             string   `json:"mode,omitempty"`
	SourcePath       string   `json:"sourcePath,omitempty"`
	RemoteURL        string   `json:"remoteUrl,omitempty"`
	EnabledWorkshops []string `json:"enabledWorkshops,omitempty"`
	AutoStart        bool     `json:"autoStart"`
}

func normalizePortableConfig(in PortableConfig) PortableConfig {
	out := PortableConfig{
		Mode:       strings.TrimSpace(in.Mode),
		SourcePath: strings.TrimSpace(in.SourcePath),
		RemoteURL:  strings.TrimSpace(in.RemoteURL),
		AutoStart:  in.AutoStart,
	}
	if len(in.EnabledWorkshops) > 0 {
		seen := make(map[string]struct{}, len(in.EnabledWorkshops))
		clean := make([]string, 0, len(in.EnabledWorkshops))
		for _, w := range in.EnabledWorkshops {
			id := strings.TrimSpace(w)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			clean = append(clean, id)
		}
		sort.Strings(clean)
		out.EnabledWorkshops = clean
	}
	return out
}

// ExportPortableConfig 返回可同步的无界扩展偏好配置副本。
func (r *Runtime) ExportPortableConfig() PortableConfig {
	r.mu.Lock()
	cfg := r.cfg
	r.mu.Unlock()
	return normalizePortableConfig(PortableConfig{
		Mode:             cfg.Mode,
		SourcePath:       cfg.SourcePath,
		RemoteURL:        cfg.RemoteURL,
		EnabledWorkshops: cfg.EnabledWorkshops,
		AutoStart:        cfg.AutoStart,
	})
}

// DiffPortableConfig 预测无界扩展偏好配置的同步差异。
func (r *Runtime) DiffPortableConfig(incoming PortableConfig) (updated, keptLocal int) {
	local := r.ExportPortableConfig()
	normIn := normalizePortableConfig(incoming)
	if reflect.DeepEqual(local, normIn) {
		return 0, 1
	}
	return 1, 0
}

// ApplyPortableConfig 将同步或备份中的无界扩展偏好安全合入本机，保留本机实际安装态与二进制路径。
func (r *Runtime) ApplyPortableConfig(ctx context.Context, incoming PortableConfig, mode string) error {
	normIn := normalizePortableConfig(incoming)
	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")

	r.mu.Lock()
	r.cfg.AutoStart = normIn.AutoStart
	if len(normIn.EnabledWorkshops) > 0 || isReplace {
		r.cfg.EnabledWorkshops = append([]string(nil), normIn.EnabledWorkshops...)
	}
	if normIn.RemoteURL != "" || isReplace {
		r.cfg.RemoteURL = normIn.RemoteURL
	}
	if normIn.SourcePath != "" && (isReplace || strings.TrimSpace(r.cfg.SourcePath) == "") {
		r.cfg.SourcePath = normIn.SourcePath
	}
	err := r.saveConfigLocked(ctx)
	r.mu.Unlock()
	if err == nil {
		r.emitSnapshot()
	}
	return err
}
