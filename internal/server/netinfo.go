package server

import (
	"fmt"
	"net"
	"slices"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// Tailscale and similar overlay networks use the shared 100.64/10 range.
var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

func usableIP(ip net.IP) bool { return ip != nil && (ip.IsPrivate() || cgnat.Contains(ip)) }

// LANIPs lists this computer's private IPv4 addresses, the one used for the
// default route first. Without any, it falls back to the default-route
// address and then to 127.0.0.1.
func LANIPs() []string {
	var out []string
	primary := ""
	// Dialing UDP sends nothing; it only asks the OS which address it would use.
	if c, err := net.Dial("udp4", "8.8.8.8:80"); err == nil {
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok && !a.IP.IsLoopback() && !a.IP.IsUnspecified() {
			primary = a.IP.String()
			if usableIP(a.IP) {
				out = append(out, primary)
			}
		}
		c.Close()
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if ip := ipn.IP.To4(); usableIP(ip) && !slices.Contains(out, ip.String()) {
				out = append(out, ip.String())
			}
		}
	}
	switch {
	case len(out) == 0 && primary != "":
		out = []string{primary} // a LAN on public addresses
	case len(out) == 0:
		out = []string{"127.0.0.1"}
	}
	return out
}

// QRSVG renders text as a QR code SVG with a white quiet zone.
func QRSVG(text string) (string, error) {
	q, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		return "", err
	}
	bits := q.Bitmap()
	n := len(bits)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, n, n)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n)
	for y, row := range bits {
		for x, on := range row {
			if on {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// QRText renders text as a QR code made of block characters for terminals
// with a dark background.
func QRText(text string) (string, error) {
	q, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		return "", err
	}
	return q.ToSmallString(false), nil
}
