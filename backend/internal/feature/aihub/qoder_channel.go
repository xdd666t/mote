package aihub

import (
	"errors"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	qoderCNWebsite           = "https://qoder.cn"
	qoderGlobalWebsite       = "https://qoder.com"
	qoderCNOpenAPI           = "https://openapi.qoder.com.cn"
	qoderGlobalOpenAPI       = "https://openapi.qoder.sh"
	qoderCNClientID          = "732aef47-9cf2-46a2-95fe-4cebb5d0d1fa"
	qoderIDERedirectURI      = "qoder-ide://aicoding.aicoding-agent/login-success"
	qoderPlatformMismatchErr = "QODER_PLATFORM_MISMATCH"
)

type qoderChannelSpec struct {
	Channel      string
	DisplayName  string
	Website      string
	OpenAPIBase  string
	DesktopDir   string
	CLIDir       string
	Marker       string
	SupportsIDE  bool
	WindowsExes  []string
	IsCN         bool
}

var allQoderChannels = []string{QoderChannelCN, QoderChannelGlobal}

func qoderSpecForChannel(ch string) qoderChannelSpec {
	if normalizeQoderChannel(ch) == QoderChannelCN {
		return qoderChannelSpec{
			Channel:     QoderChannelCN,
			DisplayName: "Qoder CN",
			Website:     qoderCNWebsite,
			OpenAPIBase: qoderCNOpenAPI,
			DesktopDir:  "com.qodercn.app.stable",
			CLIDir:      ".qoder-cn",
			Marker:      "qoder_cn",
			SupportsIDE: false,
			WindowsExes: []string{"Qoder CN.exe", "QoderCN.exe"},
			IsCN:        true,
		}
	}
	return qoderChannelSpec{
		Channel:     QoderChannelGlobal,
		DisplayName: "Qoder",
		Website:     qoderGlobalWebsite,
		OpenAPIBase: qoderGlobalOpenAPI,
		DesktopDir:  "com.qoder.app.stable",
		CLIDir:      ".qoder",
		Marker:      "qoder",
		SupportsIDE: true,
		WindowsExes: []string{"Qoder.exe"},
		IsCN:        false,
	}
}

func (r *Runtime) qoderOpenAPIBase(ch string) string {
	spec := qoderSpecForChannel(ch)
	if spec.IsCN && r.qoderCNAPIBase != "" {
		return strings.TrimRight(r.qoderCNAPIBase, "/")
	}
	if !spec.IsCN && r.qoderGlobalAPIBase != "" {
		return strings.TrimRight(r.qoderGlobalAPIBase, "/")
	}
	return spec.OpenAPIBase
}

func (r *Runtime) qoderDesktopDir(ch string) string {
	spec := qoderSpecForChannel(ch)
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(r.homeDir, "Library", "Application Support", spec.DesktopDir)
	case "linux":
		return filepath.Join(r.homeDir, ".config", spec.DesktopDir)
	default:
		return filepath.Join(r.appDataDir, spec.DesktopDir)
	}
}

func (r *Runtime) qoderCLIDir(ch string) string {
	spec := qoderSpecForChannel(ch)
	return filepath.Join(r.homeDir, spec.CLIDir, ".auth")
}

func (r *Runtime) qoderIDEDataRoot() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(r.homeDir, "Library", "Application Support", "Qoder")
	case "linux":
		return filepath.Join(r.homeDir, ".config", "Qoder")
	default:
		return filepath.Join(r.appDataDir, "Qoder")
	}
}

func (r *Runtime) qoderIDEStateDBPath() string {
	return filepath.Join(r.qoderIDEDataRoot(), "User", "globalStorage", "state.vscdb")
}

// validateQoderChannelMarker 强制渠道隔离：带显式 login_source 标记的账号绝不允许跨区混入。
func validateQoderChannelMarker(info, plan map[string]any, expectedChannel string) error {
	expected := qoderSpecForChannel(expectedChannel).Marker
	mInfo := strings.ToLower(strings.TrimSpace(firstString(info, "login_source")))
	mPlan := strings.ToLower(strings.TrimSpace(firstString(plan, "login_source")))
	if mInfo != "" && mPlan != "" && mInfo != mPlan {
		return errors.New(qoderPlatformMismatchErr)
	}
	marker := nonEmptyOr(mInfo, mPlan)
	if marker == "" {
		return nil
	}
	switch expected {
	case "qoder_cn":
		if marker != "qoder_cn" {
			return errors.New(qoderPlatformMismatchErr)
		}
	case "qoder":
		if marker == "qoder_cn" {
			return errors.New(qoderPlatformMismatchErr)
		}
	}
	return nil
}

func detectQoderChannelFromMaps(hint string, info, plan map[string]any) string {
	mInfo := strings.ToLower(strings.TrimSpace(firstString(info, "login_source")))
	mPlan := strings.ToLower(strings.TrimSpace(firstString(plan, "login_source")))
	marker := nonEmptyOr(mInfo, mPlan)
	if marker == "qoder_cn" {
		return QoderChannelCN
	}
	if marker == "qoder" {
		return QoderChannelGlobal
	}
	return normalizeQoderChannel(hint)
}

func buildQoderSignInURL(ch, nonce, challenge string) string {
	spec := qoderSpecForChannel(ch)
	if spec.IsCN {
		cb, _ := url.Parse(spec.Website + "/device/selectAccounts")
		q := cb.Query()
		q.Set("nonce", nonce)
		q.Set("challenge", challenge)
		q.Set("challenge_method", "S256")
		q.Set("client_id", qoderCNClientID)
		cb.RawQuery = q.Encode()

		u, _ := url.Parse(spec.Website + "/users/sign-in")
		sq := u.Query()
		sq.Set("biz_variant", "qoder")
		sq.Set("oauth_callback", cb.String())
		u.RawQuery = sq.Encode()
		return u.String()
	}
	u, _ := url.Parse(spec.Website + "/device/selectAccounts")
	q := u.Query()
	q.Set("nonce", nonce)
	q.Set("challenge", challenge)
	q.Set("challenge_method", "S256")
	q.Set("redirect_uri", qoderIDERedirectURI)
	u.RawQuery = q.Encode()
	return u.String()
}
