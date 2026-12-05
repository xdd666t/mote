package background

import (
	"fmt"
	"strings"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub"
	"mote/backend/internal/feature/doc"
	"mote/backend/internal/feature/media"
	"mote/backend/internal/feature/sysgeek"
	"mote/backend/internal/feature/systools"
	"mote/backend/internal/feature/vision"
)

// WorkshopFeatureContracts 返回全部自治业务工坊的静态契约清单。
// 每个工坊仅占 1 行；日常在各工坊内新增/修改 RPC、Event 或 OperationTrace 均无需改动本文件。
func WorkshopFeatureContracts() []contract.FeatureContract {
	return []contract.FeatureContract{
		aihub.Contract(),
		vision.Contract(),
		doc.Contract(),
		media.Contract(),
		systools.Contract(),
		sysgeek.Contract(),
	}
}

// AllRPCSchemas 汇聚平台核心与全部业务工坊的 JSON-RPC 契约（保序）。
func AllRPCSchemas() []contract.RPCSchemaEntry {
	out := make([]contract.RPCSchemaEntry, 0, len(desktopipc.RPCSchemaCatalog)+160)
	out = append(out, desktopipc.RPCSchemaCatalog...)
	for _, fc := range WorkshopFeatureContracts() {
		out = append(out, fc.RPCSchemas...)
	}
	return out
}

// AllEventTopics 汇聚平台核心与全部业务工坊的广播事件主题（保序）。
func AllEventTopics() []contract.EventTopicEntry {
	out := make([]contract.EventTopicEntry, 0, len(desktopipc.EventTopicCatalog)+16)
	out = append(out, desktopipc.EventTopicCatalog...)
	for _, fc := range WorkshopFeatureContracts() {
		out = append(out, fc.EventTopics...)
	}
	return out
}

// AllTraceDefaults 汇聚平台核心与全部业务工坊的 OperationTrace 默认值表。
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

// ValidateFeatureContracts 校验各业务工坊契约的命名空间前缀归属与全仓唯一性。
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
				errs = append(errs, fmt.Sprintf("工坊 %s 声明了越界 RPC 方法 %q（合法前缀: %v）", fc.ID, entry.Method, fc.RPCPrefixes))
			}
			if prev, dup := seenMethods[entry.Method]; dup {
				errs = append(errs, fmt.Sprintf("RPC 方法重复声明 (%s): %s 与 %s", entry.Method, prev, fc.ID))
			}
			seenMethods[entry.Method] = fc.ID
		}
		for _, ev := range fc.EventTopics {
			if !hasAnyPrefix(ev.Topic, fc.RPCPrefixes) {
				errs = append(errs, fmt.Sprintf("工坊 %s 声明了越界 Event 主题 %q（合法前缀: %v）", fc.ID, ev.Topic, fc.RPCPrefixes))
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
					errs = append(errs, fmt.Sprintf("工坊 %s 声明了越界 OperationTrace 键 %q（合法前缀: %q）", fc.ID, k, wantPrefix))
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
