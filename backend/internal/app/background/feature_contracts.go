package background

import (
	"fmt"
	"strings"

	airuntime "mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/antigravity"
	"mote/backend/internal/feature/codebuddy"
	"mote/backend/internal/feature/codex"
	"mote/backend/internal/feature/copilot"
	"mote/backend/internal/feature/cursor"
	"mote/backend/internal/feature/freebies"
	"mote/backend/internal/feature/geminidesktop"
	"mote/backend/internal/feature/grok"
	"mote/backend/internal/feature/kiro"
	"mote/backend/internal/feature/minimaxcode"
	"mote/backend/internal/feature/qoder"
	"mote/backend/internal/feature/systools"
	"mote/backend/internal/feature/t3code"
	"mote/backend/internal/feature/trae"
	"mote/backend/internal/feature/windsurf"
	"mote/backend/internal/feature/workbuddy"
	"mote/backend/internal/feature/zcode"
	"mote/backend/internal/feature/zed"
)

// defaultAIPlugins 是全仓唯一的 AI 平台插件注册表：新增平台仅在此追加 1 行，核心与外围模块零改动。
func defaultAIPlugins() []spi.PlatformPlugin {
	return []spi.PlatformPlugin{
		codex.New(),
		antigravity.New(),
		workbuddy.New(),
		trae.New(),
		qoder.New(),
		kiro.New(),
		cursor.New(),
		copilot.New(),
		windsurf.New(),
		zed.New(),
		grok.New(),
		codebuddy.New(),
		zcode.New(),
		minimaxcode.New(),
		t3code.New(),
		geminidesktop.New(),
	}
}

// WorkshopFeatureContracts 返回全部自治业务模块与 AI 平台的静态契约清单。
func WorkshopFeatureContracts() []contract.FeatureContract {
	out := make([]contract.FeatureContract, 0, 12)
	out = append(out, airuntime.AllContracts(defaultAIPlugins())...)
	out = append(out, systools.Contract(), freebies.Contract())
	return out
}

// AllRPCSchemas 汇聚平台核心与全部业务模块的 JSON-RPC 契约（保序）。
func AllRPCSchemas() []contract.RPCSchemaEntry {
	out := make([]contract.RPCSchemaEntry, 0, len(desktopipc.RPCSchemaCatalog)+160)
	out = append(out, desktopipc.RPCSchemaCatalog...)
	for _, fc := range WorkshopFeatureContracts() {
		out = append(out, fc.RPCSchemas...)
	}
	return out
}

// AllEventTopics 汇聚平台核心与全部业务模块的广播事件主题（保序）。
func AllEventTopics() []contract.EventTopicEntry {
	out := make([]contract.EventTopicEntry, 0, len(desktopipc.EventTopicCatalog)+16)
	out = append(out, desktopipc.EventTopicCatalog...)
	for _, fc := range WorkshopFeatureContracts() {
		out = append(out, fc.EventTopics...)
	}
	return out
}

// AllTraceDefaults 汇聚平台核心与全部业务模块的 OperationTrace 默认值表。
func AllTraceDefaults() map[string]string {
	out := make(map[string]string, len(persistence.DefaultOperationTraceValues)+100)
	for k, v := range persistence.DefaultOperationTraceValues {
		out[k] = v
	}
	for _, fc := range WorkshopFeatureContracts() {
		if fc.Trace == nil {
			continue
		}
		for k, v := range fc.Trace.Defaults {
			out[k] = v
		}
	}
	return out
}

// ValidateFeatureContracts 校验各业务模块契约的命名空间前缀归属与全仓唯一性。
func ValidateFeatureContracts() []string {
	var errs []string
	seenMethods := make(map[string]string, len(desktopipc.RPCSchemaCatalog)+160)
	seenTopics := make(map[string]string, len(desktopipc.EventTopicCatalog)+16)
	seenTraces := make(map[string]string, len(persistence.DefaultOperationTraceValues)+100)

	for _, entry := range desktopipc.RPCSchemaCatalog {
		if prev, dup := seenMethods[entry.Method]; dup {
			errs = append(errs, fmt.Sprintf("RPC 方法重复声明 (%s): %s 与 core", entry.Method, prev))
		}
		seenMethods[entry.Method] = "core"
	}
	for _, ev := range desktopipc.EventTopicCatalog {
		if prev, dup := seenTopics[ev.Topic]; dup {
			errs = append(errs, fmt.Sprintf("Event 主题重复声明 (%s): %s 与 core", ev.Topic, prev))
		}
		seenTopics[ev.Topic] = "core"
	}
	for k := range persistence.DefaultOperationTraceValues {
		seenTraces[k] = "core"
	}

	for _, fc := range WorkshopFeatureContracts() {
		for _, entry := range fc.RPCSchemas {
			if !hasAnyPrefix(entry.Method, fc.RPCPrefixes) {
				errs = append(errs, fmt.Sprintf("模块 %s 声明了越界 RPC 方法 %q（合法前缀: %v）", fc.ID, entry.Method, fc.RPCPrefixes))
			}
			if prev, dup := seenMethods[entry.Method]; dup {
				errs = append(errs, fmt.Sprintf("RPC 方法重复声明 (%s): %s 与 %s", entry.Method, prev, fc.ID))
			}
			seenMethods[entry.Method] = fc.ID
		}
		for _, ev := range fc.EventTopics {
			if !hasAnyPrefix(ev.Topic, fc.RPCPrefixes) {
				errs = append(errs, fmt.Sprintf("模块 %s 声明了越界 Event 主题 %q（合法前缀: %v）", fc.ID, ev.Topic, fc.RPCPrefixes))
			}
			if prev, dup := seenTopics[ev.Topic]; dup {
				errs = append(errs, fmt.Sprintf("Event 主题重复声明 (%s): %s 与 %s", ev.Topic, prev, fc.ID))
			}
			seenTopics[ev.Topic] = fc.ID
		}
		if fc.Trace != nil {
			wantPrefix := fc.Trace.Prefix + "."
			for k := range fc.Trace.Defaults {
				if !strings.HasPrefix(k, wantPrefix) {
					errs = append(errs, fmt.Sprintf("模块 %s 声明了越界 OperationTrace 键 %q（合法前缀: %q）", fc.ID, k, wantPrefix))
				}
				if prev, dup := seenTraces[k]; dup {
					errs = append(errs, fmt.Sprintf("OperationTrace 键重复声明 (%s): %s 与 %s", k, prev, fc.ID))
				}
				seenTraces[k] = fc.ID
			}
		}
	}
	return errs
}

func hasAnyPrefix(value string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(value, p) {
			return true
		}
	}
	return false
}
