package proxy

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func TestLocalProxyBridge_HTTPUpstreamWithBasicAuth(t *testing.T) {
	// 目标后端服务
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello-via-http-proxy:" + r.URL.Path))
	}))
	defer target.Close()

	// 带 Basic 鉴权的上游 HTTP 代理（同时支持普通 HTTP 与 CONNECT）
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:s3cr3t!"))
	var authSeenMu sync.Mutex
	var plainAuthSeen, connectAuthSeen bool

	upstreamProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth := r.Header.Get("Proxy-Authorization")
		if gotAuth != expectedAuth {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		if r.Method == http.MethodConnect {
			authSeenMu.Lock()
			connectAuthSeen = true
			authSeenMu.Unlock()
			dst, err := net.DialTimeout("tcp", r.Host, 3*time.Second)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			hj, ok := w.(http.Hijacker)
			if !ok {
				dst.Close()
				http.Error(w, "no hijack", http.StatusInternalServerError)
				return
			}
			clientConn, _, err := hj.Hijack()
			if err != nil {
				dst.Close()
				return
			}
			_, _ = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
			go func() { defer dst.Close(); defer clientConn.Close(); _, _ = io.Copy(dst, clientConn) }()
			go func() { defer dst.Close(); defer clientConn.Close(); _, _ = io.Copy(clientConn, dst) }()
			return
		}
		authSeenMu.Lock()
		plainAuthSeen = true
		authSeenMu.Unlock()
		resp, err := http.Get(r.URL.String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer upstreamProxy.Close()

	u, _ := url.Parse(upstreamProxy.URL)
	port, _ := strconv.Atoi(u.Port())
	bridge, err := StartLocalProxyBridge(model.ResolvedProxySpec{
		Mode:     model.ProxyModeCustom,
		Scheme:   "http",
		Host:     u.Hostname(),
		Port:     port,
		Username: "alice",
		Password: "s3cr3t!",
	})
	if err != nil {
		t.Fatalf("StartLocalProxyBridge failed: %v", err)
	}
	defer bridge.Close()

	// 校验桥接地址绝不含明文凭据
	if strings.Contains(bridge.ProxyURL(), "alice") || strings.Contains(bridge.ProxyURL(), "s3cr3t") {
		t.Fatalf("bridge URL leaked credentials: %s", bridge.ProxyURL())
	}

	// 1. 普通 HTTP 请求通过本地回环桥转发，由桥注入上游 Basic 鉴权
	bridgeU, _ := url.Parse(bridge.ProxyURL())
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(bridgeU)},
	}
	resp, err := client.Get(target.URL + "/ping")
	if err != nil {
		t.Fatalf("plain HTTP via bridge failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "hello-via-http-proxy:/ping" {
		t.Fatalf("unexpected plain response: %q", string(body))
	}

	// 2. CONNECT 隧道请求也应正确透传上游 Basic 鉴权并中继字节流
	rawConn, err := net.DialTimeout("tcp", strings.TrimPrefix(bridge.ProxyURL(), "http://"), 3*time.Second)
	if err != nil {
		t.Fatalf("dial bridge: %v", err)
	}
	defer rawConn.Close()
	targetAddr := strings.TrimPrefix(target.URL, "http://")
	_, _ = rawConn.Write([]byte("CONNECT " + targetAddr + " HTTP/1.1\r\nHost: " + targetAddr + "\r\n\r\n"))
	br := bufio.NewReader(rawConn)
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "200") {
		t.Fatalf("CONNECT via bridge failed: status=%q err=%v", statusLine, err)
	}
	for {
		line, _ := br.ReadString('\n')
		if line == "\r\n" || line == "" {
			break
		}
	}
	_, _ = rawConn.Write([]byte("GET /tunnel HTTP/1.1\r\nHost: " + targetAddr + "\r\nConnection: close\r\n\r\n"))
	tunnelResp, _ := io.ReadAll(br)
	if !strings.Contains(string(tunnelResp), "hello-via-http-proxy:/tunnel") {
		t.Fatalf("unexpected CONNECT tunnel payload: %q", string(tunnelResp))
	}

	authSeenMu.Lock()
	defer authSeenMu.Unlock()
	if !plainAuthSeen || !connectAuthSeen {
		t.Fatalf("expected upstream Proxy-Authorization on both plain (%v) and CONNECT (%v)", plainAuthSeen, connectAuthSeen)
	}
}

func TestLocalProxyBridge_SOCKS5RemoteDNSAndAuth(t *testing.T) {
	// 本地回显目标，模拟由远端 SOCKS5 解析域名后连上的服务
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen echo: %v", err)
	}
	defer echoLn.Close()
	go func() {
		for {
			c, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				buf := make([]byte, 256)
				n, _ := conn.Read(buf)
				_, _ = conn.Write([]byte("ECHO:" + string(buf[:n])))
			}(c)
		}
	}()

	// Mock RFC 1928 / RFC 1929 SOCKS5 服务端：强制校验用户名密码鉴权与 ATYP=0x03 远端域名模式
	socksLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen socks5: %v", err)
	}
	defer socksLn.Close()

	var mu sync.Mutex
	var gotATYP byte
	var gotDomain string
	var gotUser, gotPass string

	go func() {
		for {
			c, err := socksLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				hdr := make([]byte, 2)
				if _, err := io.ReadFull(conn, hdr); err != nil || hdr[0] != 0x05 {
					return
				}
				methods := make([]byte, hdr[1])
				if _, err := io.ReadFull(conn, methods); err != nil {
					return
				}
				// 选择用户名/密码鉴权 (0x02)
				_, _ = conn.Write([]byte{0x05, 0x02})
				authHdr := make([]byte, 2)
				if _, err := io.ReadFull(conn, authHdr); err != nil || authHdr[0] != 0x01 {
					return
				}
				uBuf := make([]byte, authHdr[1])
				_, _ = io.ReadFull(conn, uBuf)
				pLen := make([]byte, 1)
				_, _ = io.ReadFull(conn, pLen)
				pBuf := make([]byte, pLen[0])
				_, _ = io.ReadFull(conn, pBuf)
				mu.Lock()
				gotUser, gotPass = string(uBuf), string(pBuf)
				mu.Unlock()
				if string(uBuf) != "sockuser" || string(pBuf) != "sockpass" {
					_, _ = conn.Write([]byte{0x01, 0x01})
					return
				}
				_, _ = conn.Write([]byte{0x01, 0x00})

				reqHdr := make([]byte, 4)
				if _, err := io.ReadFull(conn, reqHdr); err != nil || reqHdr[1] != 0x01 {
					return
				}
				mu.Lock()
				gotATYP = reqHdr[3]
				mu.Unlock()
				if reqHdr[3] != 0x03 {
					_, _ = conn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
					return
				}
				dLen := make([]byte, 1)
				_, _ = io.ReadFull(conn, dLen)
				dBuf := make([]byte, dLen[0])
				_, _ = io.ReadFull(conn, dBuf)
				portBuf := make([]byte, 2)
				_, _ = io.ReadFull(conn, portBuf)
				_ = binary.BigEndian.Uint16(portBuf)
				mu.Lock()
				gotDomain = string(dBuf)
				mu.Unlock()

				// 远端将虚构域名路由到本地回显服务，验证客户端从未做本机 DNS 解析
				dst, err := net.DialTimeout("tcp", echoLn.Addr().String(), 3*time.Second)
				if err != nil {
					_, _ = conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
					return
				}
				_, _ = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
				go func() { defer dst.Close(); defer conn.Close(); _, _ = io.Copy(dst, conn) }()
				_, _ = io.Copy(conn, dst)
			}(c)
		}
	}()

	host, portStr, _ := net.SplitHostPort(socksLn.Addr().String())
	port, _ := strconv.Atoi(portStr)
	spec := model.ResolvedProxySpec{
		Mode:     model.ProxyModeCustom,
		Scheme:   "socks5h",
		Host:     host,
		Port:     port,
		Username: "sockuser",
		Password: "sockpass",
	}

	mgr := NewBridgeManager()
	bridgeURL, err := mgr.EnsureBridge("inst_socks_1", spec)
	if err != nil {
		t.Fatalf("EnsureBridge failed: %v", err)
	}
	defer mgr.StopAll()

	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(bridgeURL, "http://"), 3*time.Second)
	if err != nil {
		t.Fatalf("dial bridge: %v", err)
	}
	defer conn.Close()
	// 发送不可在本地解析的虚构域名，证明 ATYP=0x03 完整交由远端 SOCKS5 解析
	_, _ = conn.Write([]byte("CONNECT remote-only.invalid:443 HTTP/1.1\r\nHost: remote-only.invalid:443\r\n\r\n"))
	br := bufio.NewReader(conn)
	st, err := br.ReadString('\n')
	if err != nil || !strings.Contains(st, "200") {
		t.Fatalf("CONNECT over SOCKS5 bridge failed: st=%q err=%v", st, err)
	}
	for {
		line, _ := br.ReadString('\n')
		if line == "\r\n" || line == "" {
			break
		}
	}
	_, _ = conn.Write([]byte("ping-socks5"))
	buf := make([]byte, 64)
	n, err := br.Read(buf)
	if err != nil || string(buf[:n]) != "ECHO:ping-socks5" {
		t.Fatalf("unexpected SOCKS5 relay output: %q err=%v", string(buf[:n]), err)
	}

	mu.Lock()
	defer mu.Unlock()
	if gotATYP != 0x03 || gotDomain != "remote-only.invalid" {
		t.Fatalf("expected ATYP=0x03 domain=remote-only.invalid, got atyp=0x%x domain=%q", gotATYP, gotDomain)
	}
	if gotUser != "sockuser" || gotPass != "sockpass" {
		t.Fatalf("unexpected SOCKS5 auth: %q:%q", gotUser, gotPass)
	}

	// 关闭单实例桥后端口应拒绝连接
	mgr.Stop("inst_socks_1")
	if c2, dErr := net.DialTimeout("tcp", strings.TrimPrefix(bridgeURL, "http://"), 300*time.Millisecond); dErr == nil {
		c2.Close()
		t.Fatalf("expected bridge closed after Stop")
	}
}
