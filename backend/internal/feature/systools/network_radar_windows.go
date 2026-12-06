//go:build windows

package systools

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	stWininet                = syscall.NewLazyDLL("wininet.dll")
	procGetBestRoute         = stIphlpapi.NewProc("GetBestRoute")
	procGetExtendedTcpTable  = stIphlpapi.NewProc("GetExtendedTcpTable")
	procInternetSetOptionW   = stWininet.NewProc("InternetSetOptionW")
)

const (
	afInet                    = 2
	afInet6                   = 23
	tcpTableOwnerPidAll       = 5
	mibTcpStateListen         = 2
	mibTcpStateEstab          = 5
	internetOptionSettingsChg = 39
	internetOptionRefresh     = 37
)

// mibIpForwardRow 对应 Windows SDK ipmib.h 中 MIB_IPFORWARDROW（固定 56 字节）。
type mibIpForwardRow struct {
	Dest      uint32
	Mask      uint32
	Policy    uint32
	NextHop   uint32
	IfIndex   uint32
	Type      uint32
	Proto     uint32
	Age       uint32
	NextHopAS uint32
	Metric1   int32
	Metric2   int32
	Metric3   int32
	Metric4   int32
	Metric5   int32
}

type mibTcpRowOwnerPid struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	OwningPid  uint32
}

type mibTcp6RowOwnerPid struct {
	LocalAddr     [16]byte
	LocalScopeID  uint32
	LocalPort     uint32
	RemoteAddr    [16]byte
	RemoteScopeID uint32
	RemotePort    uint32
	State         uint32
	OwningPid     uint32
}

func readActiveAdapterDetail(selectedName string, adapters []NetworkAdapterInfo) ActiveAdapterDetail {
	gwIP, bestIfIdx := readDefaultGatewayIPv4()
	rows := readMibIfRows()

	var chosenRow *mibIfRow2
	filter := strings.TrimSpace(selectedName)
	for i := range rows {
		r := &rows[i]
		name := strings.TrimSpace(syscall.UTF16ToString(r.Alias[:]))
		if filter != "" && strings.EqualFold(name, filter) {
			chosenRow = r
			break
		}
	}
	if chosenRow == nil && bestIfIdx != 0 {
		for i := range rows {
			if rows[i].InterfaceIndex == bestIfIdx {
				chosenRow = &rows[i]
				break
			}
		}
	}
	if chosenRow == nil {
		for i := range rows {
			r := &rows[i]
			if r.OperStatus != ifOperStatusUp || r.Type == ifTypeSoftwareLoopback || r.Type == ifTypeTunnel {
				continue
			}
			name := strings.TrimSpace(syscall.UTF16ToString(r.Alias[:]))
			desc := strings.TrimSpace(syscall.UTF16ToString(r.Description[:]))
			if isLikelyPhysicalAdapter(*r, name, desc) {
				chosenRow = r
				break
			}
		}
	}

	detail := ActiveAdapterDetail{
		Name:    "自动聚合",
		Gateway: gwIP,
	}
	if chosenRow != nil {
		name := strings.TrimSpace(syscall.UTF16ToString(chosenRow.Alias[:]))
		desc := strings.TrimSpace(syscall.UTF16ToString(chosenRow.Description[:]))
		speed := chosenRow.ReceiveLinkSpeed
		if chosenRow.TransmitLinkSpeed > speed {
			speed = chosenRow.TransmitLinkSpeed
		}
		low := strings.ToLower(name + " " + desc)
		detail = ActiveAdapterDetail{
			Name:        name,
			Description: desc,
			IPv4:        lookupInterfaceIPv4(name, int(chosenRow.InterfaceIndex)),
			Gateway:     gwIP,
			SpeedMbps:   speed / 1_000_000,
			Physical:    isLikelyPhysicalAdapter(*chosenRow, name, desc),
			IsWireless:  strings.Contains(low, "wi-fi") || strings.Contains(low, "wlan") || strings.Contains(low, "wireless"),
		}
	} else if len(adapters) > 0 {
		detail.Name = adapters[0].Name
		detail.Description = adapters[0].Description
		detail.SpeedMbps = adapters[0].SpeedMbps
		detail.Physical = adapters[0].Physical
		detail.IPv4 = lookupInterfaceIPv4(adapters[0].Name, 0)
	}
	if detail.IPv4 == "" {
		detail.IPv4 = fallbackLocalIPv4()
	}
	return detail
}

func readDefaultGatewayIPv4() (string, uint32) {
	var row mibIpForwardRow
	// 目标 0.0.0.0 查询默认路由出口
	ret, _, _ := procGetBestRoute.Call(0, 0, uintptr(unsafe.Pointer(&row)))
	if ret != 0 || row.NextHop == 0 {
		return "", 0
	}
	return ipv4FromUint32(row.NextHop), row.IfIndex
}

func lookupInterfaceIPv4(name string, ifIndex int) string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		matched := (ifIndex > 0 && iface.Index == ifIndex) ||
			(name != "" && strings.EqualFold(iface.Name, name))
		if !matched {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
				return v4.String()
			}
		}
	}
	return ""
}

func fallbackLocalIPv4() string {
	conn, err := net.Dial("udp4", "223.5.5.5:53")
	if err != nil {
		return ""
	}
	defer conn.Close()
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok && addr.IP != nil {
		return addr.IP.String()
	}
	return ""
}

func readSystemProxyStatus(adapters []NetworkAdapterInfo) SystemProxyStatus {
	st := SystemProxyStatus{
		ActiveTunName: DetectTunAdapterName(adapters),
	}
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return st
	}
	defer key.Close()

	if v, _, err := key.GetIntegerValue("ProxyEnable"); err == nil {
		st.Enabled = v != 0
	}
	if s, _, err := key.GetStringValue("ProxyServer"); err == nil {
		st.Server = strings.TrimSpace(s)
	}
	if b, _, err := key.GetStringValue("ProxyOverride"); err == nil {
		st.Bypass = strings.TrimSpace(b)
	}
	st.CanToggle = st.Server != ""
	return st
}

// SetSystemProxyEnabled 切换当前用户 Windows 系统代理开关并立即通知系统与浏览器生效。
func SetSystemProxyEnabled(enabled bool, adapters []NetworkAdapterInfo) (SystemProxyStatus, error) {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE|registry.SET_VALUE,
	)
	if err != nil {
		return readSystemProxyStatus(adapters), fmt.Errorf("打开系统代理注册表项失败: %w", err)
	}
	defer key.Close()

	server, _, _ := key.GetStringValue("ProxyServer")
	if enabled && strings.TrimSpace(server) == "" {
		return readSystemProxyStatus(adapters), fmt.Errorf("尚未配置系统代理服务器地址，请先在代理软件或系统设置中配置")
	}

	val := uint32(0)
	if enabled {
		val = 1
	}
	if err := key.SetDWordValue("ProxyEnable", val); err != nil {
		return readSystemProxyStatus(adapters), fmt.Errorf("写入系统代理开关失败: %w", err)
	}
	_, _, _ = procInternetSetOptionW.Call(0, internetOptionSettingsChg, 0, 0)
	_, _, _ = procInternetSetOptionW.Call(0, internetOptionRefresh, 0, 0)
	return readSystemProxyStatus(adapters), nil
}

// collectFastTCPRadar 使用纯 Win32 GetExtendedTcpTable 毫秒级采集活跃连接摘要与监听端口，免 UAC 且无子进程闪窗。
func collectFastTCPRadar() ([]ProcessConnSummary, []PortEntry) {
	pidNames := snapshotProcessNames()
	type connAgg struct {
		count      int
		samplePID  int
		remoteHint string
	}
	aggByName := make(map[string]*connAgg)
	ports := make([]PortEntry, 0, 32)
	seenPort := make(map[string]struct{})

	// 1. IPv4 TCP 表
	for _, row := range readExtendedTcp4Rows() {
		pid := int(row.OwningPid)
		if pid <= 0 {
			continue
		}
		name := pidNames[uint32(pid)]
		if name == "" {
			name = fmt.Sprintf("PID %d", pid)
		}
		localPort := ntohs(row.LocalPort)
		remotePort := ntohs(row.RemotePort)

		switch row.State {
		case mibTcpStateListen:
			if localPort <= 0 {
				continue
			}
			key := fmt.Sprintf("TCP:%d:%d", localPort, pid)
			if _, dup := seenPort[key]; dup {
				continue
			}
			seenPort[key] = struct{}{}
			ports = append(ports, PortEntry{
				Protocol:    "TCP",
				LocalAddr:   fmt.Sprintf("%s:%d", ipv4FromUint32(row.LocalAddr), localPort),
				Port:        localPort,
				State:       "LISTENING",
				PID:         pid,
				ProcessName: name,
			})
		case mibTcpStateEstab:
			remIP := ipv4FromUint32(row.RemoteAddr)
			if remIP == "127.0.0.1" || remIP == "0.0.0.0" {
				continue
			}
			cur := aggByName[name]
			if cur == nil {
				cur = &connAgg{
					samplePID:  pid,
					remoteHint: fmt.Sprintf("%s:%d", remIP, remotePort),
				}
				aggByName[name] = cur
			}
			cur.count++
		}
	}

	// 2. IPv6 TCP 表（补充仅监听 :: 的开发服务端口）
	for _, row := range readExtendedTcp6Rows() {
		pid := int(row.OwningPid)
		if pid <= 0 {
			continue
		}
		name := pidNames[uint32(pid)]
		if name == "" {
			name = fmt.Sprintf("PID %d", pid)
		}
		localPort := ntohs(row.LocalPort)
		if row.State == mibTcpStateListen && localPort > 0 {
			key := fmt.Sprintf("TCP:%d:%d", localPort, pid)
			if _, dup := seenPort[key]; dup {
				continue
			}
			seenPort[key] = struct{}{}
			ports = append(ports, PortEntry{
				Protocol:    "TCP",
				LocalAddr:   fmt.Sprintf("[%s]:%d", net.IP(row.LocalAddr[:]).String(), localPort),
				Port:        localPort,
				State:       "LISTENING",
				PID:         pid,
				ProcessName: name,
			})
		} else if row.State == mibTcpStateEstab {
			remIP := net.IP(row.RemoteAddr[:])
			if remIP.IsLoopback() || remIP.IsUnspecified() {
				continue
			}
			cur := aggByName[name]
			if cur == nil {
				cur = &connAgg{
					samplePID:  pid,
					remoteHint: fmt.Sprintf("[%s]:%d", remIP.String(), ntohs(row.RemotePort)),
				}
				aggByName[name] = cur
			}
			cur.count++
		}
	}

	conns := make([]ProcessConnSummary, 0, len(aggByName))
	for name, a := range aggByName {
		conns = append(conns, ProcessConnSummary{
			ProcessName: name,
			Count:       a.count,
			SamplePID:   a.samplePID,
			RemoteHint:  a.remoteHint,
		})
	}
	conns = sortActiveConnSummaries(conns, 10)

	sort.Slice(ports, func(i, j int) bool {
		if ports[i].Port != ports[j].Port {
			return ports[i].Port < ports[j].Port
		}
		return ports[i].PID < ports[j].PID
	})
	return conns, ports
}

func readExtendedTcp4Rows() []mibTcpRowOwnerPid {
	var size uint32
	_, _, _ = procGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, afInet, tcpTableOwnerPidAll, 0)
	if size < 4 || size > 16*1024*1024 {
		return nil
	}
	buf := make([]byte, size)
	ret, _, _ := procGetExtendedTcpTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet,
		tcpTableOwnerPidAll,
		0,
	)
	if ret != 0 {
		return nil
	}
	num := int(*(*uint32)(unsafe.Pointer(&buf[0])))
	rowSize := int(unsafe.Sizeof(mibTcpRowOwnerPid{}))
	if num <= 0 || 4+num*rowSize > len(buf) {
		return nil
	}
	rows := unsafe.Slice((*mibTcpRowOwnerPid)(unsafe.Pointer(&buf[4])), num)
	out := make([]mibTcpRowOwnerPid, num)
	copy(out, rows)
	return out
}

func readExtendedTcp6Rows() []mibTcp6RowOwnerPid {
	var size uint32
	_, _, _ = procGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, afInet6, tcpTableOwnerPidAll, 0)
	if size < 4 || size > 16*1024*1024 {
		return nil
	}
	buf := make([]byte, size)
	ret, _, _ := procGetExtendedTcpTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet6,
		tcpTableOwnerPidAll,
		0,
	)
	if ret != 0 {
		return nil
	}
	num := int(*(*uint32)(unsafe.Pointer(&buf[0])))
	rowSize := int(unsafe.Sizeof(mibTcp6RowOwnerPid{}))
	if num <= 0 || 4+num*rowSize > len(buf) {
		return nil
	}
	rows := unsafe.Slice((*mibTcp6RowOwnerPid)(unsafe.Pointer(&buf[4])), num)
	out := make([]mibTcp6RowOwnerPid, num)
	copy(out, rows)
	return out
}

func snapshotProcessNames() map[uint32]string {
	out := map[uint32]string{
		0: "System Idle",
		4: "System",
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err != nil {
		return out
	}
	for {
		name := strings.TrimSpace(windows.UTF16ToString(pe.ExeFile[:]))
		if name != "" {
			out[pe.ProcessID] = name
		}
		if err := windows.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	return out
}

func ipv4FromUint32(v uint32) string {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return fmt.Sprintf("%d.%d.%d.%d", b[0], b[1], b[2], b[3])
}

func ntohs(port uint32) int {
	p := uint16(port)
	return int((p>>8)&0xff | (p&0xff)<<8)
}

var _ [56]byte = [unsafe.Sizeof(mibIpForwardRow{})]byte{}
var _ [24]byte = [unsafe.Sizeof(mibTcpRowOwnerPid{})]byte{}
var _ [56]byte = [unsafe.Sizeof(mibTcp6RowOwnerPid{})]byte{}
