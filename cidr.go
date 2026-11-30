package ruler

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// Same shape checks event-ruler uses before it will treat text as an IP.
// They exist so a hostname is never resolved.
var (
	ipv4Pattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$`)
	ipv6Pattern = regexp.MustCompile(`^[0-9a-fA-F:]*:[0-9a-fA-F:]*$`)
)

func parseIP(s string) (net.IP, bool) {
	switch {
	case ipv4Pattern.MatchString(s):
		ip := net.ParseIP(s)
		if ip == nil {
			return nil, false
		}
		v4 := ip.To4()
		if v4 == nil {
			return nil, false
		}
		return append(net.IP(nil), v4...), true
	case ipv6Pattern.MatchString(s):
		ip := net.ParseIP(s)
		if ip == nil {
			return nil, false
		}
		v6 := ip.To16()
		if v6 == nil {
			return nil, false
		}
		return append(net.IP(nil), v6...), true
	default:
		return nil, false
	}
}

// parseCIDR parses a CIDR block the way event-ruler does. IPv4 masks must be
// less than 32 and IPv6 masks less than 128, so a single host is written as
// a bare address rather than /32 or /128.
func parseCIDR(cidr string) (net.IP, int, error) {
	parts := strings.Split(cidr, "/")
	if len(parts) != 2 {
		return nil, 0, fmt.Errorf("malformed CIDR, one '/' required")
	}
	bits, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, 0, fmt.Errorf("malformed CIDR, mask bits must be an integer")
	}
	if bits < 0 {
		return nil, 0, fmt.Errorf("malformed CIDR, mask bits must not be negative")
	}
	ip, ok := parseIP(parts[0])
	if !ok {
		return nil, 0, fmt.Errorf("invalid IP address: %s", parts[0])
	}
	if len(ip) == 4 {
		if bits > 31 {
			return nil, 0, fmt.Errorf("IPv4 mask bits must be < 32")
		}
	} else if bits > 127 {
		return nil, 0, fmt.Errorf("IPv6 mask bits must be < 128")
	}
	return maskIP(ip, bits), bits, nil
}

func maskIP(ip net.IP, bits int) net.IP {
	out := append(net.IP(nil), ip...)
	left := bits
	for i := range out {
		switch {
		case left >= 8:
			left -= 8
		case left > 0:
			out[i] &= byte(0xFF << (8 - left))
			left = 0
		default:
			out[i] = 0
		}
	}
	return out
}

func ipInPrefix(ip, network net.IP, bits int) bool {
	if len(ip) != len(network) {
		return false
	}
	full, rem := bits/8, bits%8
	for i := 0; i < full && i < len(ip); i++ {
		if ip[i] != network[i] {
			return false
		}
	}
	if rem == 0 || full >= len(ip) {
		return true
	}
	mask := byte(0xFF << (8 - rem))
	return ip[full]&mask == network[full]&mask
}
