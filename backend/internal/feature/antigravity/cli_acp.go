package antigravity

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

const agCLIAcpTimeout = 20 * time.Second

type agyACPModel struct {
	ID   string
	Name string
}

type agyACPMetadata struct {
	SubscriptionTier string
	TierID           string
	Models           []agyACPModel
}

func (p *Plugin) fetchACPMetadataViaCLI(
	ctx context.Context,
	binary string,
	tmpHome string,
	credBytes []byte,
	proxyEnv, removeEnv []string,
	expectedEmail string,
) *agyACPMetadata {
	acpHome := filepath.Join(tmpHome, "acp")
	acpProfileDir := filepath.Join(acpHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(acpProfileDir, 0o700); err != nil {
		return nil
	}
	if err := persistence.AtomicWriteFile(filepath.Join(acpProfileDir, agCLISessionFileName), credBytes, 0o600); err != nil {
		return nil
	}

	extraEnv := []string{
		"HOME=" + acpHome, "USERPROFILE=" + acpHome, "TMPDIR=" + acpHome, "TMP=" + acpHome, "TEMP=" + acpHome,
		"GEMINI_HOME=" + filepath.Join(acpHome, ".gemini"),
		agDesktopForceEnv + "=1", agCLIForceProfileEnv + "=1",
		"AGY_CLI_NONINTERACTIVE_HEADLESS=1", "AGY_CLI_DISABLE_AUTO_UPDATE=true",
	}
	extraEnv = append(extraEnv, proxyEnv...)

	acpLogFile := filepath.Join(acpProfileDir, "cli.log")
	resetRunCLILog(acpProfileDir)
	acpArgs := []string{"acp", "--stdio", "--log-file", acpLogFile}

	acpCtx, acpCancel := context.WithTimeout(ctx, agCLIAcpTimeout)
	defer acpCancel()

	var res process.CaptureResult
	var err error
	if p.AgyRunner != nil {
		res, err = p.AgyRunner(acpCtx, binary, acpArgs, acpHome, extraEnv, removeEnv)
	} else {
		stdinPayload := buildACPProbeStdin(acpHome)
		res, err = process.RunCaptured(acpCtx, process.CaptureOptions{
			Name:           "agy-acp",
			Executable:     binary,
			Args:           acpArgs,
			WorkDir:        acpHome,
			ExtraEnv:       extraEnv,
			RemoveEnvKeys:  removeEnv,
			Stdin:          stdinPayload,
			KeepStdinOpen:  true,
			StopWhenStdout: hasACPSessionNewResponse,
			MaxOutputBytes: 512 * 1024,
		})
	}
	if err != nil || (res.ExitCode != 0 && len(res.Stdout) == 0) {
		return nil
	}
	if p.AgyRunner == nil && !verifyAgyCLIProfileIdentity(acpProfileDir, expectedEmail) {
		return nil
	}
	return parseAGACPSessionNewOutput(res.Stdout)
}

func buildACPProbeStdin(workDir string) []byte {
	initMsg := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": 1,
			"clientCapabilities": map[string]any{
				"_meta": map[string]any{
					"antigravity": map[string]any{
						"tier": true,
					},
				},
			},
		},
	}
	sessMsg := map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "session/new",
		"params": map[string]any{
			"cwd":        workDir,
			"mcpServers": []any{},
		},
	}
	b1, _ := json.Marshal(initMsg)
	b2, _ := json.Marshal(sessMsg)
	var buf bytes.Buffer
	buf.Write(b1)
	buf.WriteByte('\n')
	buf.Write(b2)
	buf.WriteByte('\n')
	return buf.Bytes()
}

func hasACPSessionNewResponse(stdout []byte) bool {
	lastNL := bytes.LastIndexByte(stdout, '\n')
	if lastNL < 0 {
		return false
	}
	for _, rawLine := range bytes.Split(stdout[:lastNL], []byte{'\n'}) {
		trimmed := bytes.TrimSpace(rawLine)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			continue
		}
		var hdr struct {
			ID *int `json:"id"`
		}
		if json.Unmarshal(trimmed, &hdr) == nil && hdr.ID != nil && *hdr.ID == 2 {
			return true
		}
	}
	return false
}

func parseAGACPSessionNewOutput(stdout []byte) *agyACPMetadata {
	for _, rawLine := range bytes.Split(stdout, []byte{'\n'}) {
		trimmed := bytes.TrimSpace(rawLine)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			continue
		}
		var msg struct {
			ID     *int `json:"id"`
			Result *struct {
				Models *struct {
					AvailableModels []struct {
						ModelID string `json:"modelId"`
						Name    string `json:"name"`
					} `json:"availableModels"`
				} `json:"models"`
				Meta *struct {
					Antigravity *struct {
						Tier *struct {
							ID   string `json:"id"`
							Name string `json:"name"`
						} `json:"tier"`
					} `json:"antigravity"`
				} `json:"_meta"`
			} `json:"result"`
		}
		if json.Unmarshal(trimmed, &msg) != nil || msg.ID == nil || *msg.ID != 2 || msg.Result == nil {
			continue
		}
		meta := &agyACPMetadata{}
		if msg.Result.Meta != nil && msg.Result.Meta.Antigravity != nil && msg.Result.Meta.Antigravity.Tier != nil {
			t := msg.Result.Meta.Antigravity.Tier
			meta.TierID = strings.TrimSpace(t.ID)
			meta.SubscriptionTier = normalizeACPTier(meta.TierID, t.Name)
		}
		if msg.Result.Models != nil {
			for _, m := range msg.Result.Models.AvailableModels {
				mid := strings.TrimSpace(m.ModelID)
				if mid == "" {
					continue
				}
				meta.Models = append(meta.Models, agyACPModel{
					ID:   mid,
					Name: spi.NonEmptyOr(strings.TrimSpace(m.Name), mid),
				})
			}
		}
		return meta
	}
	return nil
}

func normalizeACPTier(tierID, tierName string) string {
	idNorm := normalizeSubscriptionTier(tierID)
	switch idNorm {
	case "FREE", "PRO", "ULTRA", "ULTRA LITE":
		return idNorm
	}
	nameNorm := normalizeSubscriptionTier(tierName)
	switch nameNorm {
	case "FREE", "PRO", "ULTRA", "ULTRA LITE":
		return nameNorm
	}
	return spi.NonEmptyOr(idNorm, nameNorm)
}

func applyACPMetadataToQuota(q *Quota, meta *agyACPMetadata) {
	if q == nil || meta == nil {
		return
	}
	if meta.TierID != "" {
		q.TierID = meta.TierID
	}
	if meta.SubscriptionTier != "" {
		q.SubscriptionTier = meta.SubscriptionTier
	}
	if len(meta.Models) == 0 {
		return
	}
	models := make([]ModelQuota, 0, len(meta.Models))
	for _, m := range meta.Models {
		pool := eventPoolKey(m.ID + " " + m.Name)
		matched, hasBucket := pickModelQuotaBucket(q.Buckets, pool)
		mq := ModelQuota{
			Name:        m.ID,
			DisplayName: m.Name,
			Percentage:  100,
		}
		if hasBucket {
			mq.Percentage = matched.Percentage
			mq.ResetAt = matched.ResetAt
			mq.ResetRaw = matched.ResetRaw
		}
		models = append(models, mq)
	}
	q.Models = models
}

func pickModelQuotaBucket(buckets []QuotaBucket, pool string) (QuotaBucket, bool) {
	var fallback *QuotaBucket
	for i := range buckets {
		b := &buckets[i]
		if pool != "" && bucketPoolKey(b.Group, b.Key) != pool {
			continue
		}
		if normalizeBucketPeriod(*b) == "5h" {
			return *b, true
		}
		if fallback == nil {
			fallback = b
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return QuotaBucket{}, false
}
