package aihub

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// localProxyBridge 在 127.0.0.1:<ephemeral> 提供零明文凭据的 HTTP CONNECT / HTTP 转发桥，
// 上游透明对接 HTTP/HTTPS（含 Basic 鉴权）与 SOCKS5/SOCKS5H（含 RFC 1929 鉴权及 ATYP=0x03 远程域名解析）。
type localProxyBridge struct {
	listener net.Listener
	upstream resolvedProxySpec
	addr     string // "127.0.0.1:<port>"
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	closeOnce sync.Once
}

func startLocalProxyBridge(upstream resolvedProxySpec) (*localProxyBridge, error) {
	if upstream.Mode != ProxyModeCustom || upstream.Host == "" || upstream.Port <= 0 {
		return nil, errors.New("上游代理配置不完整，无法启动本地转发桥")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("监听本地回环代理桥失败: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &localProxyBridge{
		listener: ln,
		upstream: upstream,
		addr:     ln.Addr().String(),
		cancel:   cancel,
	}
	b.wg.Add(1)
	go b.acceptLoop(ctx)
	return b, nil
}

func (b *localProxyBridge) ProxyURL() string {
	return "http://" + b.addr
}

func (b *localProxyBridge) Close() {
	if b == nil {
		return
	}
	b.closeOnce.Do(func() {
		b.cancel()
		_ = b.listener.Close()
		b.wg.Wait()
	})
}

func (b *localProxyBridge) acceptLoop(ctx context.Context) {
	defer b.wg.Done()
	for {
		conn, err := b.listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		b.wg.Add(1)
		go func(c net.Conn) {
			defer b.wg.Done()
			b.handleClient(ctx, c)
		}(conn)
	}
}

func (b *localProxyBridge) handleClient(ctx context.Context, clientConn net.Conn) {
	defer clientConn.Close()
	stopClient := context.AfterFunc(ctx, func() {
		_ = clientConn.Close()
	})
	defer stopClient()
	_ = clientConn.SetReadDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReaderSize(clientConn, 16*1024)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	_ = clientConn.SetReadDeadline(time.Time{})

	if strings.EqualFold(req.Method, http.MethodConnect) {
		targetAddr := req.Host
		if !strings.Contains(targetAddr, ":") {
			targetAddr += ":443"
		}
		upConn, dialErr := b.dialTargetThroughUpstream(ctx, targetAddr)
		if dialErr != nil {
			_, _ = io.WriteString(clientConn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			return
		}
		defer upConn.Close()
		stopUp := context.AfterFunc(ctx, func() {
			_ = upConn.Close()
		})
		defer stopUp()
		_, _ = io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		pipeBidirectional(clientConn, br, upConn)
		return
	}

	// 普通明文 HTTP 代理请求
	if !req.URL.IsAbs() {
		_, _ = io.WriteString(clientConn, "HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	b.forwardPlainHTTP(ctx, clientConn, req)
}

func (b *localProxyBridge) forwardPlainHTTP(ctx context.Context, clientConn net.Conn, req *http.Request) {
	req.RequestURI = ""
	req.Close = true
	req.Header.Set("Connection", "close")
	req.Header.Del("Proxy-Connection")
	req.Header.Del("Proxy-Authorization")

	if strings.HasPrefix(b.upstream.Scheme, "socks5") {
		targetHost := req.URL.Host
		if !strings.Contains(targetHost, ":") {
			if strings.EqualFold(req.URL.Scheme, "https") {
				targetHost += ":443"
			} else {
				targetHost += ":80"
			}
		}
		upConn, err := dialViaSOCKS5(ctx, b.upstream, targetHost)
		if err != nil {
			_, _ = io.WriteString(clientConn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			return
		}
		defer upConn.Close()
		stopUp := context.AfterFunc(ctx, func() {
			_ = upConn.Close()
		})
		defer stopUp()
		if err = req.Write(upConn); err != nil {
			return
		}
		_, _ = io.Copy(clientConn, upConn)
		return
	}

	// 上游 HTTP/HTTPS 代理：注入上游认证头后转发完整请求
	upConn, err := dialUpstreamProxyConn(ctx, b.upstream)
	if err != nil {
		_, _ = io.WriteString(clientConn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	defer upConn.Close()
	stopUp := context.AfterFunc(ctx, func() {
		_ = upConn.Close()
	})
	defer stopUp()
	if b.upstream.hasAuth() {
		cred := base64.StdEncoding.EncodeToString([]byte(b.upstream.Username + ":" + b.upstream.Password))
		req.Header.Set("Proxy-Authorization", "Basic "+cred)
	}
	if err = req.WriteProxy(upConn); err != nil {
		return
	}
	_, _ = io.Copy(clientConn, upConn)
}

func (b *localProxyBridge) dialTargetThroughUpstream(ctx context.Context, targetAddr string) (net.Conn, error) {
	if strings.HasPrefix(b.upstream.Scheme, "socks5") {
		return dialViaSOCKS5(ctx, b.upstream, targetAddr)
	}
	return dialViaHTTPConnect(ctx, b.upstream, targetAddr)
}

func dialUpstreamProxyConn(ctx context.Context, upstream resolvedProxySpec) (net.Conn, error) {
	addr := net.JoinHostPort(upstream.Host, strconv.Itoa(upstream.Port))
	dialer := &net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if upstream.Scheme == "https" {
		tlsConn := tls.Client(rawConn, &tls.Config{
			ServerName:         upstream.Host,
			MinVersion:         tls.VersionTLS12,
			ClientSessionCache: nil,
		})
		if err = tlsConn.HandshakeContext(ctx); err != nil {
			_ = rawConn.Close()
			return nil, err
		}
		return tlsConn, nil
	}
	return rawConn, nil
}

func dialViaHTTPConnect(ctx context.Context, upstream resolvedProxySpec, targetAddr string) (net.Conn, error) {
	conn, err := dialUpstreamProxyConn(ctx, upstream)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	var sb strings.Builder
	sb.WriteString("CONNECT ")
	sb.WriteString(targetAddr)
	sb.WriteString(" HTTP/1.1\r\nHost: ")
	sb.WriteString(targetAddr)
	sb.WriteString("\r\nProxy-Connection: Keep-Alive\r\n")
	if upstream.hasAuth() {
		cred := base64.StdEncoding.EncodeToString([]byte(upstream.Username + ":" + upstream.Password))
		sb.WriteString("Proxy-Authorization: Basic ")
		sb.WriteString(cred)
		sb.WriteString("\r\n")
	}
	sb.WriteString("\r\n")
	if _, err = io.WriteString(conn, sb.String()); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = conn.Close()
		return nil, fmt.Errorf("上游 HTTP 代理 CONNECT 失败: %s", resp.Status)
	}
	_ = conn.SetDeadline(time.Time{})
	if br.Buffered() > 0 {
		return &bufferedConn{Conn: conn, r: br}, nil
	}
	return conn, nil
}

// dialViaSOCKS5 实现 RFC 1928 + RFC 1929 SOCKS5 拨号，优先采用域名模式 ATYP=0x03 确保远程 DNS 解析零本机泄露。
func dialViaSOCKS5(ctx context.Context, upstream resolvedProxySpec, targetAddr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return nil, fmt.Errorf("无效目标地址 %s: %w", targetAddr, err)
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum < 1 || portNum > 65535 {
		return nil, fmt.Errorf("无效目标端口 %s", portStr)
	}

	proxyAddr := net.JoinHostPort(upstream.Host, strconv.Itoa(upstream.Port))
	dialer := &net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 SOCKS5 代理失败: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	// 1. 方法协商
	var methods []byte
	if upstream.hasAuth() {
		methods = []byte{0x05, 0x02, 0x00, 0x02}
	} else {
		methods = []byte{0x05, 0x01, 0x00}
	}
	if _, err = conn.Write(methods); err != nil {
		_ = conn.Close()
		return nil, err
	}
	var methodResp [2]byte
	if _, err = io.ReadFull(conn, methodResp[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if methodResp[0] != 0x05 {
		_ = conn.Close()
		return nil, errors.New("上游 SOCKS5 协议版本非法")
	}
	switch methodResp[1] {
	case 0x00:
		// 无需认证
	case 0x02:
		if len(upstream.Username) > 255 || len(upstream.Password) > 255 {
			_ = conn.Close()
			return nil, errors.New("SOCKS5 用户名或密码超过 255 字节上限")
		}
		authBuf := make([]byte, 0, 3+len(upstream.Username)+len(upstream.Password))
		authBuf = append(authBuf, 0x01, byte(len(upstream.Username)))
		authBuf = append(authBuf, upstream.Username...)
		authBuf = append(authBuf, byte(len(upstream.Password)))
		authBuf = append(authBuf, upstream.Password...)
		if _, err = conn.Write(authBuf); err != nil {
			_ = conn.Close()
			return nil, err
		}
		var authResp [2]byte
		if _, err = io.ReadFull(conn, authResp[:]); err != nil {
			_ = conn.Close()
			return nil, err
		}
		if authResp[1] != 0x00 {
			_ = conn.Close()
			return nil, errors.New("SOCKS5 代理鉴权失败（用户名或密码错误）")
		}
	default:
		_ = conn.Close()
		return nil, fmt.Errorf("SOCKS5 代理不支持协商认证方式 (0x%02x)", methodResp[1])
	}

	// 2. CONNECT 请求（非纯 IP 统一走 ATYP=0x03 域名，由远端代理做 DNS 解析防泄露）
	reqBuf := make([]byte, 0, 16+len(host))
	reqBuf = append(reqBuf, 0x05, 0x01, 0x00)
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			reqBuf = append(reqBuf, 0x01)
			reqBuf = append(reqBuf, ip4...)
		} else {
			reqBuf = append(reqBuf, 0x04)
			reqBuf = append(reqBuf, ip.To16()...)
		}
	} else {
		if len(host) > 255 {
			_ = conn.Close()
			return nil, errors.New("目标域名长度超过 255 字节")
		}
		reqBuf = append(reqBuf, 0x03, byte(len(host)))
		reqBuf = append(reqBuf, host...)
	}
	var portBytes [2]byte
	binary.BigEndian.PutUint16(portBytes[:], uint16(portNum))
	reqBuf = append(reqBuf, portBytes[:]...)
	if _, err = conn.Write(reqBuf); err != nil {
		_ = conn.Close()
		return nil, err
	}

	var head [4]byte
	if _, err = io.ReadFull(conn, head[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if head[0] != 0x05 || head[1] != 0x00 {
		_ = conn.Close()
		return nil, fmt.Errorf("SOCKS5 CONNECT 被拒 (REP=0x%02x)", head[1])
	}
	switch head[3] {
	case 0x01:
		var skip [6]byte
		_, err = io.ReadFull(conn, skip[:])
	case 0x03:
		var l [1]byte
		if _, err = io.ReadFull(conn, l[:]); err == nil {
			skip := make([]byte, int(l[0])+2)
			_, err = io.ReadFull(conn, skip)
		}
	case 0x04:
		var skip [18]byte
		_, err = io.ReadFull(conn, skip[:])
	default:
		err = fmt.Errorf("未知 SOCKS5 响应地址类型 0x%02x", head[3])
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

type bufferedConn struct {
	net.Conn
	r io.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

func pipeBidirectional(clientConn net.Conn, clientReader *bufio.Reader, upstreamConn net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(upstreamConn, clientReader)
		if cw, ok := upstreamConn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(clientConn, upstreamConn)
		if cw, ok := clientConn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	wg.Wait()
}

// instanceProxyBridgeManager 按受管实例 ID 管理按需启动的本地回环转发桥生命周期。
type instanceProxyBridgeManager struct {
	mu      sync.Mutex
	bridges map[string]*localProxyBridge
}

func newInstanceProxyBridgeManager() *instanceProxyBridgeManager {
	return &instanceProxyBridgeManager{
		bridges: make(map[string]*localProxyBridge),
	}
}

func (m *instanceProxyBridgeManager) ensureBridge(instanceID string, upstream resolvedProxySpec) (string, error) {
	m.Stop(instanceID)
	br, err := startLocalProxyBridge(upstream)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.bridges[instanceID] = br
	m.mu.Unlock()
	return br.ProxyURL(), nil
}

func (m *instanceProxyBridgeManager) ActiveAddr(instanceID string) string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if br, ok := m.bridges[instanceID]; ok {
		return br.ProxyURL()
	}
	return ""
}

func (m *instanceProxyBridgeManager) Stop(instanceID string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	br := m.bridges[instanceID]
	delete(m.bridges, instanceID)
	m.mu.Unlock()
	if br != nil {
		br.Close()
	}
}

func (m *instanceProxyBridgeManager) StopAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	all := make([]*localProxyBridge, 0, len(m.bridges))
	for k, br := range m.bridges {
		all = append(all, br)
		delete(m.bridges, k)
	}
	m.mu.Unlock()
	for _, br := range all {
		br.Close()
	}
}
