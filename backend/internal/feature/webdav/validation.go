package webdav

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var backupFileNameRe = regexp.MustCompile(`^mote-backup-(\d{4})-(\d{2})-(\d{2})_(\d{2})-(\d{2})-(\d{2})\.enc\.zip$`)

// WebdavRequestError 携带 HTTP 状态码与服务端响应片段以映射友好中文错误信息。
type WebdavRequestError struct {
	Message      string
	Status       int
	StatusText   string
	ResponseBody string
}

func (e *WebdavRequestError) Error() string {
	return e.Message
}

func isForbiddenIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return true
	}
	a, b, c := v4[0], v4[1], v4[2]
	if a == 0 || a == 10 || a == 127 || a >= 224 {
		return true
	}
	if a == 100 && b >= 64 && b <= 127 {
		return true
	}
	if a == 169 && b == 254 {
		return true
	}
	if a == 172 && b >= 16 && b <= 31 {
		return true
	}
	if a == 192 && b == 0 && (c == 0 || c == 2) {
		return true
	}
	if a == 192 && b == 168 {
		return true
	}
	if a == 198 && (b == 18 || b == 19) {
		return true
	}
	if a == 198 && b == 51 && c == 100 {
		return true
	}
	if a == 203 && b == 0 && c == 113 {
		return true
	}
	return false
}

// isTunnelFakeIP 识别 Clash/Mihomo 等 TUN 虚拟网卡分配的 198.18.0.0/15 假 IP。
func isTunnelFakeIP(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	return v4[0] == 198 && (v4[1] == 18 || v4[1] == 19)
}

func isForbiddenIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return isForbiddenIPv4(v4)
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	// fc00::/7 Unique Local IPv6
	if len(ip) == net.IPv6len && (ip[0]&0xfe) == 0xfc {
		return true
	}
	// 64:ff9b::/96 NAT64, 100::/64 Discard, 2001:db8::/32 Docs
	if len(ip) == net.IPv6len {
		if ip[0] == 0x00 && ip[1] == 0x64 && ip[2] == 0xff && ip[3] == 0x9b {
			return true
		}
		if ip[0] == 0x01 && ip[1] == 0x00 && ip[2] == 0x00 && ip[3] == 0x00 {
			return true
		}
		if ip[0] == 0x20 && ip[1] == 0x01 && ip[2] == 0x0d && ip[3] == 0xb8 {
			return true
		}
	}
	return false
}

// IsPrivateOrLocalHost 判断主机名或 IP 字面量是否指向本机、局域网或保留地址。
func IsPrivateOrLocalHost(hostname string) bool {
	clean := strings.TrimSpace(strings.ToLower(hostname))
	clean = strings.TrimPrefix(clean, "[")
	clean = strings.TrimSuffix(clean, "]")
	if idx := strings.IndexByte(clean, '%'); idx != -1 {
		clean = clean[:idx]
	}
	clean = strings.TrimRight(clean, ".")
	if clean == "" {
		return true
	}
	if clean == "localhost" ||
		strings.HasSuffix(clean, ".localhost") ||
		strings.HasSuffix(clean, ".local") ||
		strings.HasSuffix(clean, ".internal") ||
		strings.HasSuffix(clean, ".localdomain") ||
		strings.HasSuffix(clean, ".home.arpa") {
		return true
	}
	if ip := net.ParseIP(clean); ip != nil {
		return isForbiddenIP(ip)
	}
	return false
}

// NormalizeBaseURL 严格校验并标准化公网 HTTPS WebDAV 基础地址（对标 note_manager 安全红线）。
func NormalizeBaseURL(raw string, allowPrivateForTest bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("WebDAV 服务地址不能为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", errors.New("WebDAV 服务地址格式无效")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if !allowPrivateForTest && scheme != "https" {
		return "", errors.New("出于安全规范要求，WebDAV 服务地址必须使用 https://")
	}
	if allowPrivateForTest && scheme != "https" && scheme != "http" {
		return "", errors.New("WebDAV 服务地址协议无效")
	}
	if parsed.User != nil {
		return "", errors.New("WebDAV 服务地址中请勿直接嵌入用户名或密码")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("WebDAV 服务地址不应包含查询参数或锚点")
	}
	if !allowPrivateForTest && IsPrivateOrLocalHost(parsed.Hostname()) {
		return "", errors.New("出于安全规范要求，禁止连接本机或内网 WebDAV 地址，请使用公网 https:// 服务")
	}
	cleanPath := strings.TrimRight(parsed.EscapedPath(), "/")
	return fmt.Sprintf("%s://%s%s", scheme, parsed.Host, cleanPath), nil
}

// NormalizeRemoteDir 校验远端目录路径并防范目录遍历与非法字符注入。
func NormalizeRemoteDir(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		return "", nil
	}
	if strings.Contains(trimmed, `\`) {
		return "", errors.New(`远端目录路径严禁包含反斜杠 "\"`)
	}
	if strings.ContainsAny(trimmed, "\x00\r\n?#") {
		return "", errors.New("远端目录路径包含非法控制字符或查询符号")
	}
	if strings.Contains(trimmed, "//") {
		return "", errors.New(`远端目录路径严禁包含空路径段 "//"`)
	}
	decodedCheck, err := url.PathUnescape(trimmed)
	if err != nil {
		return "", errors.New("远端目录路径包含无效的 URL 编码")
	}
	if strings.Contains(decodedCheck, `\`) || strings.Contains(decodedCheck, "//") || strings.ContainsAny(decodedCheck, "\x00\r\n?#") {
		return "", errors.New("远端目录路径包含非法编码字符")
	}

	stripped := strings.Trim(trimmed, "/")
	if stripped == "" {
		return "", nil
	}
	parts := strings.Split(stripped, "/")
	segments := make([]string, 0, len(parts))
	for _, seg := range parts {
		decSeg, decErr := url.PathUnescape(seg)
		if decErr != nil {
			return "", errors.New("远端目录路径包含无效的 URL 编码")
		}
		if seg == "" || decSeg == "" || seg == "." || seg == ".." || decSeg == "." || decSeg == ".." {
			return "", errors.New(`远端目录路径严禁包含 "."、".." 或空路径段`)
		}
		if strings.ContainsAny(decSeg, `/\`) {
			return "", errors.New("远端目录路径段包含非法分隔符")
		}
		segments = append(segments, decSeg)
	}
	return strings.Join(segments, "/"), nil
}

// BuildBackupFileName 生成受控时间戳加密快照文件名。
func BuildBackupFileName(t time.Time) string {
	return fmt.Sprintf("mote-backup-%s.enc.zip", t.Format("2006-01-02_15-04-05"))
}

// IsBackupFileName 验证是否为合法的 Mote WebDAV 备份归档文件名。
func IsBackupFileName(fileName string) bool {
	m := backupFileNameRe.FindStringSubmatch(fileName)
	if len(m) != 7 {
		return false
	}
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	hour, _ := strconv.Atoi(m[4])
	minute, _ := strconv.Atoi(m[5])
	second, _ := strconv.Atoi(m[6])
	return month >= 1 && month <= 12 &&
		day >= 1 && day <= 31 &&
		hour >= 0 && hour <= 23 &&
		minute >= 0 && minute <= 59 &&
		second >= 0 && second <= 59
}

// ParseBackupFileTimestamp 从合法快照文件名提取本地 Unix 毫秒时间戳。
func ParseBackupFileTimestamp(fileName string) (int64, bool) {
	m := backupFileNameRe.FindStringSubmatch(fileName)
	if len(m) != 7 {
		return 0, false
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	hour, _ := strconv.Atoi(m[4])
	minute, _ := strconv.Atoi(m[5])
	second, _ := strconv.Atoi(m[6])
	dt := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.Local)
	return dt.UnixMilli(), true
}

// FormatWebdavError 将底层网络/HTTP/SSRF 错误映射为清晰可操作的中文排障提示。
func FormatWebdavError(err error) string {
	if err == nil {
		return ""
	}
	status := 0
	body := ""
	msg := err.Error()
	if reqErr, ok := err.(*WebdavRequestError); ok {
		status = reqErr.Status
		body = reqErr.ResponseBody
		msg = reqErr.Message
	}
	combined := strings.ToLower(msg + "\n" + body)

	switch {
	case strings.Contains(combined, "forbidden target ip") ||
		strings.Contains(combined, "forbidden local") ||
		strings.Contains(combined, "禁止连接本机或内网"):
		return "WebDAV 安全策略拦截：目标地址解析为本机或内网保留 IP（如开启代理/TUN 虚拟网卡，请将 WebDAV 域名加入直连）。"
	case status == 401 || strings.Contains(combined, "401") || strings.Contains(combined, "unauthorized"):
		return "WebDAV 鉴权失败（401）：请检查账号与应用专用密码；若使用坚果云，请在官网「账户信息 → 安全选项」生成第三方应用密码而非登录密码。"
	case strings.Contains(combined, "ancestors") || status == 405 || (status == 409 && strings.Contains(combined, "ancestor")) || strings.Contains(combined, "method not allowed"):
		return "WebDAV 无法在根目录直接创建目录（405）：请填写完整 WebDAV 子路径（例如 https://dav.jianguoyun.com/dav/），或先在网盘内手动创建目标文件夹。"
	case status == 403 || strings.Contains(combined, "403"):
		return "WebDAV 访问被拒绝（403）：请确认已使用第三方应用密码、免费流量未超限，或将远端目录填写在已有同步文件夹下（如 我的坚果云/MoteBackups）。"
	case status == 404 || strings.Contains(combined, "404"):
		return "WebDAV 路径或备份文件不存在（404）：请检查服务地址与远端目录设置。"
	case status == 409 || strings.Contains(combined, "409"):
		return "WebDAV 目录层级冲突（409）：父目录可能尚未创建，请检查远端目录配置。"
	case status == 412 || status == 423 || strings.Contains(combined, "locked"):
		return "WebDAV 资源被锁定或并发冲突（412/423），请稍后重试。"
	case status == 507 || strings.Contains(combined, "insufficient storage"):
		return "WebDAV 网盘空间不足（507），请清理远端存储空间后再试。"
	case strings.Contains(combined, "timeout") ||
		strings.Contains(combined, "deadline exceeded") ||
		strings.Contains(combined, "connection refused") ||
		strings.Contains(combined, "no such host") ||
		strings.Contains(combined, "eof"):
		return "WebDAV 网络连接失败或请求超时，请检查服务地址与当前网络环境。"
	default:
		if strings.TrimSpace(msg) != "" {
			return msg
		}
		return "WebDAV 操作失败，请检查配置与网络连接"
	}
}
