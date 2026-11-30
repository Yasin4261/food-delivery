package middleware

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type clientIPKeyType struct{}

var clientIPKey clientIPKeyType

func peerIP(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().WithZone("").String()
	}
	return host
}

// ClientIP trusts forwarding headers only when the connection peer is a
// configured proxy. Walk from the peer towards the client until the first
// untrusted hop. Earlier values may have come from the client.
func ClientIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	isTrusted := func(addr netip.Addr) bool {
		for _, prefix := range trusted {
			if prefix.Contains(addr) {
				return true
			}
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peer := peerIP(r.RemoteAddr)
			ip, _ := netip.ParseAddr(peer)
			if isTrusted(ip) {
				hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
				for i := len(hops) - 1; i >= 0 && isTrusted(ip); i-- {
					hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
					if err != nil || hop.Zone() != "" {
						ip, _ = netip.ParseAddr(peer)
						break
					}
					ip = hop.Unmap()
				}
			}
			if ip.IsValid() {
				peer = ip.String()
			}
			ctx := context.WithValue(r.Context(), clientIPKey, peer)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
