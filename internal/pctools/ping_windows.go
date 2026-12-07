//go:build windows

package pctools

import (
	"encoding/binary"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi         = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreate   = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpClose    = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho = iphlpapi.NewProc("IcmpSendEcho")
	procGetBestRoute = iphlpapi.NewProc("GetBestRoute")
)

// Pinger sends ICMP echo requests (no admin rights needed).
type Pinger struct{ h uintptr }

// NewPinger opens the ICMP handle.
func NewPinger() *Pinger {
	h, _, _ := procIcmpCreate.Call()
	if h == 0 || h == uintptr(windows.InvalidHandle) {
		return nil
	}
	return &Pinger{h: h}
}

// Close releases the handle.
func (p *Pinger) Close() {
	if p != nil {
		procIcmpClose.Call(p.h)
	}
}

// Ping returns the round trip in ms, or -1 when the reply didn't come in time.
func (p *Pinger) Ping(ip net.IP, timeoutMS int) float64 {
	v4 := ip.To4()
	if p == nil || v4 == nil {
		return -1
	}
	data := []byte("SmileBoosterLine!")
	reply := make([]byte, 28+len(data)+8+64)
	addr := binary.LittleEndian.Uint32(v4)
	n, _, _ := procIcmpSendEcho.Call(p.h, uintptr(addr), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0,
		uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(timeoutMS))
	if n == 0 {
		return -1
	}
	status := binary.LittleEndian.Uint32(reply[4:8])
	if status != 0 { // IP_SUCCESS
		return -1
	}
	rtt := binary.LittleEndian.Uint32(reply[8:12])
	return float64(rtt)
}

// Gateway is the router this PC uses to reach the internet.
func Gateway() net.IP {
	var row [56]byte // MIB_IPFORWARDROW
	dst := binary.LittleEndian.Uint32(net.IPv4(1, 1, 1, 1).To4())
	if r, _, _ := procGetBestRoute.Call(uintptr(dst), 0, uintptr(unsafe.Pointer(&row[0]))); r != 0 {
		return nil
	}
	hop := row[12:16] // dwForwardNextHop
	ip := net.IPv4(hop[0], hop[1], hop[2], hop[3])
	if ip.Equal(net.IPv4zero) {
		return nil
	}
	return ip
}
