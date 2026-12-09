package geminidesktop

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const robinResponseLimit = 1024 * 1024

func tierCodeToName(code int) string {
	switch code {
	case 1:
		return "Free"
	case 2:
		return "Pro"
	case 3:
		return "Ultra"
	case 4:
		return "Plus"
	case 5:
		return "Neon"
	default:
		if code > 0 {
			return fmt.Sprintf("TIER_%d", code)
		}
		return ""
	}
}

func parseProtoTimestampMs(b []byte) (int64, error) {
	flds, err := parseProtoFields(b)
	if err != nil {
		return 0, err
	}
	var sec int64
	for _, f := range flds {
		if f.Number == 1 {
			if v, ok := f.asUint64(); ok {
				sec = int64(v)
			}
		}
	}
	if sec <= 0 {
		return 0, nil
	}
	return sec * 1000, nil
}

func normalizePctUsed(raw float32) float64 {
	if math.IsNaN(float64(raw)) || math.IsInf(float64(raw), 0) {
		return 0
	}
	v := math.Max(0, float64(raw))
	if v <= 1.0 {
		v *= 100.0
	} else if v > 100.0 {
		v = 100.0
	}
	return math.Round(v*10000.0) / 10000.0
}

func parseTooltip(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	flds, err := parseProtoFields(b)
	if err == nil {
		var title string
		var sections []string
		parsedAny := false
		for _, f := range flds {
			switch {
			case f.Number == 1 && f.Wire == 2:
				if s, sErr := f.asString(); sErr == nil && strings.TrimSpace(s) != "" {
					title = strings.TrimSpace(s)
					parsedAny = true
				}
			case f.Number == 2 && f.Wire == 2:
				sub, sErr := parseProtoFields(f.Value)
				if sErr != nil {
					continue
				}
				var heading, desc string
				for _, sf := range sub {
					if sf.Number == 1 && sf.Wire == 2 {
						heading, _ = sf.asString()
					} else if sf.Number == 2 && sf.Wire == 2 {
						desc, _ = sf.asString()
					}
				}
				heading = strings.TrimSpace(heading)
				desc = strings.TrimSpace(desc)
				switch {
				case heading != "" && desc != "":
					sections = append(sections, heading+": "+desc)
					parsedAny = true
				case heading != "":
					sections = append(sections, heading)
					parsedAny = true
				case desc != "":
					sections = append(sections, desc)
					parsedAny = true
				}
			}
		}
		if parsedAny {
			parts := make([]string, 0, 1+len(sections))
			if title != "" {
				parts = append(parts, title)
			}
			parts = append(parts, sections...)
			if len(parts) > 0 {
				return strings.Join(parts, " · ")
			}
		}
	}
	return strings.TrimSpace(string(b))
}

func parseUsageWindow(pool uint32, b []byte) (*UsageWindow, error) {
	flds, err := parseProtoFields(b)
	if err != nil {
		return nil, err
	}
	w := &UsageWindow{PoolType: pool, RemainingPct: 100}
	var hasPct bool
	for _, f := range flds {
		switch {
		case f.Number == 1 && f.Wire == 2:
			tsMs, tsErr := parseProtoTimestampMs(f.Value)
			if tsErr != nil {
				return nil, tsErr
			}
			w.RefreshesAtMs = tsMs
		case f.Number == 2 && f.Wire == 5 && len(f.Value) == 4:
			bits := binary.LittleEndian.Uint32(f.Value)
			w.PctUsed = normalizePctUsed(math.Float32frombits(bits))
			hasPct = true
		case f.Number == 3 && f.Wire == 2:
			w.Title, err = f.asString()
		case f.Number == 4 && f.Wire == 2:
			w.Tooltip = parseTooltip(f.Value)
		case f.Number == 5 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				iv := int64(v)
				w.Remaining = &iv
			}
		case f.Number == 6 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				iv := int64(v)
				w.Cap = &iv
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if hasPct {
		rem := int(math.Round(100.0 - w.PctUsed))
		if rem < 0 {
			rem = 0
		} else if rem > 100 {
			rem = 100
		}
		w.RemainingPct = rem
	} else if w.Remaining != nil && w.Cap != nil && *w.Cap > 0 {
		rem := int(math.Round(float64(*w.Remaining) * 100.0 / float64(*w.Cap)))
		if rem < 0 {
			rem = 0
		} else if rem > 100 {
			rem = 100
		}
		w.RemainingPct = rem
		w.PctUsed = float64(100 - rem)
	}
	return w, nil
}

func parseOverageCredits(b []byte) (*OverageCredits, error) {
	flds, err := parseProtoFields(b)
	if err != nil {
		return nil, err
	}
	c := &OverageCredits{}
	for _, f := range flds {
		switch {
		case f.Number == 1 && f.Wire == 2:
			c.ExpiresAtMs, err = parseProtoTimestampMs(f.Value)
		case f.Number == 2 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				c.CreditsRemaining = int64(v)
			}
		case f.Number == 3 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				c.UseOverage = v != 0
			}
		case f.Number == 4 && f.Wire == 2:
			c.Title, err = f.asString()
		case f.Number == 5 && f.Wire == 2:
			c.Description, err = f.asString()
		case f.Number == 6 && f.Wire == 2:
			c.LearnMoreURL, err = f.asString()
		}
		if err != nil {
			return nil, err
		}
	}
	return c, nil
}

func parseSmartModelSetting(b []byte) *bool {
	flds, err := parseProtoFields(b)
	if err != nil {
		return nil
	}
	for _, f := range flds {
		if f.Number == 2 && f.Wire == 2 {
			sub, sErr := parseProtoFields(f.Value)
			if sErr != nil {
				continue
			}
			for _, sf := range sub {
				if sf.Number == 1 && sf.Wire == 0 {
					if v, ok := sf.asUint64(); ok {
						enabled := v != 0
						return &enabled
					}
				}
			}
		}
	}
	return nil
}

// ParseUsageInfoResponse 解码 RobinService/GetUsageInfo 原始 Protobuf 响应。
func ParseUsageInfoResponse(raw []byte) (Quota, error) {
	flds, err := parseProtoFields(raw)
	if err != nil {
		return Quota{}, err
	}
	q := Quota{
		HasUsage:  false,
		UpdatedAt: time.Now().UnixMilli(),
	}
	for _, f := range flds {
		switch {
		case f.Number == 2 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				q.UserTierCode = int(v)
				q.UserTier = tierCodeToName(q.UserTierCode)
			}
		case f.Number == 3 && f.Wire == 2:
			sub, sErr := parseProtoFields(f.Value)
			if sErr != nil {
				return Quota{}, sErr
			}
			var pool uint64
			var winBytes, credBytes []byte
			for _, sf := range sub {
				switch {
				case sf.Number == 1 && sf.Wire == 0:
					pool, _ = sf.asUint64()
				case sf.Number == 2 && sf.Wire == 2:
					winBytes = sf.Value
				case sf.Number == 3 && sf.Wire == 2:
					credBytes = sf.Value
				}
			}
			switch pool {
			case 1:
				if len(winBytes) > 0 {
					q.FiveHour, err = parseUsageWindow(1, winBytes)
				}
			case 2:
				if len(winBytes) > 0 {
					q.Weekly, err = parseUsageWindow(2, winBytes)
				}
			case 3:
				if len(credBytes) > 0 {
					q.OverageCredits, err = parseOverageCredits(credBytes)
				}
			}
			if err != nil {
				return Quota{}, err
			}
		case f.Number == 5 && f.Wire == 2:
			q.SmartModelSelection = parseSmartModelSetting(f.Value)
		}
	}
	rem := 100
	hasWin := false
	if q.FiveHour != nil {
		rem = q.FiveHour.RemainingPct
		hasWin = true
	}
	if q.Weekly != nil {
		if !hasWin || q.Weekly.RemainingPct < rem {
			rem = q.Weekly.RemainingPct
		}
		hasWin = true
	}
	if hasWin {
		q.HasUsage = true
		q.RemainingPercent = rem
	}
	return q, nil
}

// ParseUserStatusDetails 解码 RobinService/GetUserStatus 响应中的 Workspace 标记与 field 21 订阅等级码。
func ParseUserStatusDetails(raw []byte) (*bool, *int, error) {
	flds, err := parseProtoFields(raw)
	if err != nil {
		return nil, nil, err
	}
	var workspace *bool
	var subTier *int
	for _, f := range flds {
		switch {
		case f.Number == 2 && f.Wire == 2:
			sub, sErr := parseProtoFields(f.Value)
			if sErr != nil {
				return nil, nil, sErr
			}
			for _, sf := range sub {
				if sf.Number == 1 && sf.Wire == 0 {
					if v, ok := sf.asUint64(); ok {
						b := v != 0
						workspace = &b
					}
				}
			}
		case f.Number == 21 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				code := int(v)
				subTier = &code
			}
		}
	}
	return workspace, subTier, nil
}

// ParseUserStatusResponse 解码 RobinService/GetUserStatus 响应中的 Workspace 标记。
func ParseUserStatusResponse(raw []byte) (*bool, error) {
	ws, _, err := ParseUserStatusDetails(raw)
	return ws, err
}

var (
	errRobinAuthRequired  = errors.New("GEMINI_USAGE_AUTH_REQUIRED")
	errRobinForbidden     = errors.New("GEMINI_USAGE_FORBIDDEN")
	errRobinUnimplemented = errors.New("GEMINI_USAGE_UNIMPLEMENTED")
	errRobinRateLimited   = errors.New("GEMINI_USAGE_RATE_LIMITED")
)

func frameGRPCMessage(payload []byte) []byte {
	out := make([]byte, 5+len(payload))
	out[0] = 0
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[5:], payload)
	return out
}

func unframeGRPCMessage(body []byte, gzipEncoded bool) ([]byte, error) {
	if len(body) < 5 {
		return nil, errors.New("gRPC 帧头长度不足")
	}
	msgLen := int(binary.BigEndian.Uint32(body[1:5]))
	if msgLen < 0 || msgLen > robinResponseLimit || 5+msgLen != len(body) {
		return nil, errors.New("gRPC 帧长度与响应体不匹配")
	}
	raw := body[5:]
	switch body[0] {
	case 0:
		return raw, nil
	case 1:
		if !gzipEncoded {
			return nil, errors.New("gRPC 帧声明压缩但缺少 grpc-encoding: gzip")
		}
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		decoded, err := io.ReadAll(io.LimitReader(zr, robinResponseLimit+1))
		if err != nil {
			return nil, err
		}
		if len(decoded) > robinResponseLimit {
			return nil, errors.New("gRPC 解压响应超出安全上限")
		}
		return decoded, nil
	default:
		return nil, fmt.Errorf("未知 gRPC 压缩标志: %d", body[0])
	}
}

func checkRobinGRPCStatus(method, rawStatus string) error {
	gs := strings.TrimSpace(rawStatus)
	if gs == "" || gs == "0" {
		return nil
	}
	code, err := strconv.Atoi(gs)
	if err != nil {
		return fmt.Errorf("RobinService/%s 返回无效 gRPC 状态 %s", method, gs)
	}
	switch code {
	case 0:
		return nil
	case 16:
		return errRobinAuthRequired
	case 7:
		return fmt.Errorf("%w: RobinService/%s 拒绝访问 (gRPC 7)", errRobinForbidden, method)
	case 8:
		return fmt.Errorf("%w: RobinService/%s 触发限流 (gRPC 8)", errRobinRateLimited, method)
	case 12:
		return errRobinUnimplemented
	default:
		return fmt.Errorf("RobinService/%s 返回 gRPC 状态 %d", method, code)
	}
}

func (p *Plugin) callRobinTransport(ctx context.Context, accessToken, method string, useGRPC bool) ([]byte, error) {
	origin := strings.TrimRight(p.RobinOrigin, "/")
	if origin == "" {
		origin = robinServiceOrigin
	}
	prefix := "/$rpc"
	var reqBody []byte
	if useGRPC {
		prefix = ""
		reqBody = frameGRPCMessage(nil)
	}
	endpoint := fmt.Sprintf("%s%s/%s/%s", origin, prefix, robinServiceName, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.ContentLength = int64(len(reqBody))
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	req.Header.Set("x-ios-bundle-identifier", macBundleID)
	req.Header.Set("Accept-Language", "zh-CN")
	if useGRPC {
		req.Header.Set("Content-Type", "application/grpc+proto")
		req.Header.Set("TE", "trailers")
		req.Header.Set("grpc-accept-encoding", "gzip")
	} else {
		req.Header.Set("Content-Type", "application/x-protobuf")
	}

	client := http.DefaultClient
	if p.svc.Host != nil && p.svc.Host.HTTPClient() != nil {
		client = p.svc.Host.HTTPClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 RobinService/%s 失败: %w", method, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, errRobinAuthRequired
	case http.StatusForbidden:
		return nil, fmt.Errorf("%w: RobinService/%s 返回 HTTP 403", errRobinForbidden, method)
	case http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: RobinService/%s 返回 HTTP 429", errRobinRateLimited, method)
	case http.StatusNotFound, http.StatusNotImplemented:
		return nil, errRobinUnimplemented
	case http.StatusOK:
	default:
		return nil, fmt.Errorf("RobinService/%s 返回 HTTP %d", method, resp.StatusCode)
	}
	hdrStatus := strings.TrimSpace(resp.Header.Get("grpc-status"))
	if err := checkRobinGRPCStatus(method, hdrStatus); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, robinResponseLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > robinResponseLimit {
		return nil, errors.New("RobinService 响应体超出安全上限")
	}
	trlStatus := strings.TrimSpace(resp.Trailer.Get("grpc-status"))
	if err := checkRobinGRPCStatus(method, trlStatus); err != nil {
		return nil, err
	}
	if useGRPC {
		if hdrStatus == "" && trlStatus == "" {
			return nil, fmt.Errorf("RobinService/%s gRPC 响应缺少 grpc-status 状态头/尾", method)
		}
		gzipEnc := strings.EqualFold(strings.TrimSpace(resp.Header.Get("grpc-encoding")), "gzip")
		return unframeGRPCMessage(body, gzipEnc)
	}
	return body, nil
}

func (p *Plugin) callRobinMethod(ctx context.Context, accessToken, method string) ([]byte, error) {
	body, err := p.callRobinTransport(ctx, accessToken, method, false)
	if errors.Is(err, errRobinUnimplemented) {
		return p.callRobinTransport(ctx, accessToken, method, true)
	}
	return body, err
}

func (p *Plugin) fetchRobinUsage(ctx context.Context, accessToken string) (Quota, error) {
	raw, err := p.callRobinMethod(ctx, accessToken, "GetUsageInfo")
	var q Quota
	var usageErr error
	if err != nil {
		usageErr = err
	} else {
		q, usageErr = ParseUsageInfoResponse(raw)
	}
	if usageErr != nil && !errors.Is(usageErr, errRobinUnimplemented) {
		return Quota{}, usageErr
	}
	if statusRaw, sErr := p.callRobinMethod(ctx, accessToken, "GetUserStatus"); sErr == nil && len(statusRaw) > 0 {
		if ws, subCode, pErr := ParseUserStatusDetails(statusRaw); pErr == nil {
			if ws != nil {
				q.IsWorkspace = ws
			}
			if (q.UserTierCode == 0 || q.UserTier == "") && subCode != nil && *subCode > 0 {
				q.UserTierCode = *subCode
				q.UserTier = tierCodeToName(*subCode)
			}
			if usageErr != nil && (ws != nil || (subCode != nil && *subCode > 0)) {
				q.UpdatedAt = time.Now().UnixMilli()
				return q, nil
			}
		}
	}
	if usageErr != nil {
		return Quota{}, usageErr
	}
	return q, nil
}
