package sonos

import (
	"net"
	"syscall"
)

// Send each discovery request on its selected interface, even with a VPN.
func multicastAdapter(conn *net.UDPConn, ip net.IP) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return
	}
	_ = raw.Control(func(fd uintptr) {
		// If setting this option fails, retain ordinary UDP routing.
		_ = syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, [4]byte(ip.To4()))
	})
}
