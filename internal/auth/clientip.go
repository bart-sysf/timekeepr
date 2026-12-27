package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP returns the client address of r: the TCP peer, unless the peer is
// a trusted proxy. Then it is the rightmost X-Forwarded-For entry that is not
// a trusted proxy, or the leftmost entry when all are trusted.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	peer = peer.Unmap()
	if !isTrusted(peer, trusted) {
		return peer
	}
	var entries []netip.Addr
	for _, line := range r.Header.Values("X-Forwarded-For") {
		for _, item := range strings.Split(line, ",") {
			a, err := netip.ParseAddr(strings.TrimSpace(item))
			if err != nil {
				return peer
			}
			entries = append(entries, a.Unmap())
		}
	}
	if len(entries) == 0 {
		return peer
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if !isTrusted(entries[i], trusted) {
			return entries[i]
		}
	}
	return entries[0]
}

// ClientKey is the address the limiters count for r: ClientIP, and for a
// public IPv6 address its /64 network.
func ClientKey(r *http.Request, trusted []netip.Prefix) string {
	a := ClientIP(r, trusted)
	if a.Is6() && a.IsGlobalUnicast() && !a.IsPrivate() {
		if p, err := a.Prefix(64); err == nil {
			return p.String()
		}
	}
	return a.String()
}

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
