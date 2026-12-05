package updater

import (
	"context"
	"strconv"
	"strings"
)

// Status 表示自动更新检查、下载安装与重启就绪的完整可观测状态。
type Status struct {
	CurrentVersion  string  `json:"currentVersion"`
	LatestVersion   string  `json:"latestVersion"`
	HasUpdate       bool    `json:"hasUpdate"`
	ReadyToInstall  bool    `json:"readyToInstall"`
	ForceUpdate     bool    `json:"forceUpdate"`
	UpdateEnabled   bool    `json:"updateEnabled"`
	SkippedVersion  string  `json:"skippedVersion,omitempty"`
	Phase           string  `json:"phase"` // Idle | Checking | Downloading | Ready | Installing | Failed | Unsupported
	Progress        float64 `json:"progress"`
	ProgressPercent int     `json:"progressPercent"`
	DownloadedBytes int64   `json:"downloadedBytes"`
	TotalBytes      int64   `json:"totalBytes,omitempty"`
	Message         string  `json:"message"`
	UnsignedDesktop bool    `json:"unsignedDesktop"`
	ReleaseNotes    string  `json:"releaseNotes"`
}

// DesktopReleaseInfo 描述桌面宿主原生自更新器（MyGo）返回的远端版本信息与热更新安装动作。
type DesktopReleaseInfo struct {
	Version     string
	Notes       string
	ForceUpdate bool
	Install     func(ctx context.Context, onProgress func(downloaded, total int64)) error
}

// DesktopUpdateProvider 抽象桌面 GUI 框架的自更新检查、原地热更新与重启能力，使 feature/updater 保持纯无头解耦。
type DesktopUpdateProvider interface {
	Enabled() bool
	Check(ctx context.Context) (*DesktopReleaseInfo, error)
	Relaunch()
	CleanupLeftovers()
}

// NormalizeSemver 清洗版本号前缀与空白。
func NormalizeSemver(raw string) string {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "v")
	cleaned = strings.TrimPrefix(cleaned, "V")
	if idx := strings.IndexByte(cleaned, '+'); idx >= 0 {
		cleaned = cleaned[:idx]
	}
	return strings.TrimSpace(cleaned)
}

// CompareSemver 比较两个语义化版本号：-1 表示 a < b，0 表示相等，1 表示 a > b。
func CompareSemver(a, b string) int {
	na, nb := NormalizeSemver(a), NormalizeSemver(b)
	ar, apre, _ := strings.Cut(na, "-")
	br, bpre, _ := strings.Cut(nb, "-")
	if c := compareDotSegments(ar, br); c != 0 {
		return c
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	default:
		return compareDotSegments(apre, bpre)
	}
}

func compareDotSegments(a, b string) int {
	af := strings.Split(a, ".")
	bf := strings.Split(b, ".")
	for i := 0; i < len(af) || i < len(bf); i++ {
		var x, y string
		if i < len(af) {
			x = af[i]
		}
		if i < len(bf) {
			y = bf[i]
		}
		if x == y {
			continue
		}
		if x == "" {
			return -1
		}
		if y == "" {
			return 1
		}
		xn, xerr := strconv.Atoi(x)
		yn, yerr := strconv.Atoi(y)
		switch {
		case xerr == nil && yerr == nil:
			if xn < yn {
				return -1
			}
			if xn > yn {
				return 1
			}
		case xerr == nil:
			return -1
		case yerr == nil:
			return 1
		default:
			return strings.Compare(x, y)
		}
	}
	return 0
}
