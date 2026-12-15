// Package clientip parses trusted-proxy declarations and resolves the client
// address with X-Forwarded-For honored only when the direct peer is a declared proxy.
package clientip

import (
	"fmt"
	"net"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
)

// normalize rewrites a bare IP as a host route and reports whether the entry is usable.
func normalize(entry string) (string, bool) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return "", false
	}
	if !strings.Contains(entry, "/") {
		ip := net.ParseIP(entry)
		if ip == nil {
			return "", false
		}
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		entry = fmt.Sprintf("%s/%d", ip.String(), bits)
	}
	return entry, true
}

// Parse parses configured CIDRs leniently: bare IPs become /32 or /128 and
// invalid entries are skipped (startup validation rejects invalid config).
func Parse(entries []string) []*net.IPNet {
	cidrs := make([]*net.IPNet, 0, len(entries))
	for _, raw := range entries {
		entry, ok := normalize(raw)
		if !ok {
			continue
		}
		if _, cidr, err := net.ParseCIDR(entry); err == nil {
			cidrs = append(cidrs, cidr)
		}
	}
	return cidrs
}

// ParseStrict parses trusted proxy CIDRs, failing on invalid entries.
func ParseStrict(entries []string) ([]*net.IPNet, error) {
	cidrs := make([]*net.IPNet, 0, len(entries))
	for _, raw := range entries {
		entry, ok := normalize(raw)
		if !ok {
			return nil, fmt.Errorf("invalid trusted proxy %q", strings.TrimSpace(raw))
		}
		_, cidr, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy %q: %w", strings.TrimSpace(raw), err)
		}
		cidrs = append(cidrs, cidr)
	}
	return cidrs, nil
}

// RemoteInCIDRs reports whether the peer address belongs to the configured CIDRs.
// Empty CIDRs always return false.
func RemoteInCIDRs(remoteAddr string, cidrs []*net.IPNet) bool {
	if len(cidrs) == 0 {
		return false
	}
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return InCIDRs(ip, cidrs)
}

// InCIDRs reports whether ip belongs to any of cidrs.
func InCIDRs(ip net.IP, cidrs []*net.IPNet) bool {
	for _, cidr := range cidrs {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP resolves the client address with trusted-proxy semantics:
// X-Forwarded-For is honored only when the direct peer is inside the declared CIDRs.
func ClientIP(cidrs []*net.IPNet) app.ClientIP {
	return func(c *app.RequestContext) string {
		remote := c.RemoteAddr().String()
		host, _, err := net.SplitHostPort(remote)
		if err != nil {
			host = remote
		}
		if len(cidrs) == 0 || !RemoteInCIDRs(remote, cidrs) {
			return host
		}
		xff := string(c.GetHeader("X-Forwarded-For"))
		if xff == "" {
			return host
		}
		// Walk right-to-left, skipping trusted proxies. The first untrusted hop is
		// the real client; a client-supplied leftmost value cannot win because a
		// trusted proxy appends the observed peer to the right.
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(parts[i]))
			if ip == nil {
				return host
			}
			if !InCIDRs(ip, cidrs) {
				return ip.String()
			}
		}
		return host
	}
}
