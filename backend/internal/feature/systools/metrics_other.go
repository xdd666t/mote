//go:build !windows && !darwin && !linux

package systools

import (
	"time"

	"mote/backend/internal/core/contract"
)

type NetworkAdapterInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Up          bool   `json:"up"`
	Physical    bool   `json:"physical"`
	SpeedMbps   uint64 `json:"speedMbps"`
}

type metricsCollector struct{}

func newMetricsCollector() *metricsCollector { return &metricsCollector{} }

func (c *metricsCollector) ListAdapters() []NetworkAdapterInfo {
	return []NetworkAdapterInfo{}
}

func (c *metricsCollector) Sample(adapterName string) contract.SystemMetricsSample {
	if adapterName == "" {
		adapterName = "自动聚合"
	}
	return contract.SystemMetricsSample{
		AdapterName: adapterName,
		TimestampMs: time.Now().UnixMilli(),
	}
}
