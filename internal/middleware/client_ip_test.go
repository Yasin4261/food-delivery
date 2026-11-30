package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIP_TrustsOnlyConfiguredProxies(t *testing.T) {
	for _, tc := range []struct{ peer, forwarded, want string }{
		{"203.0.113.1:1234", "203.0.113.9", "203.0.113.1"},
		{"192.0.2.2:1234", "203.0.113.9, 203.0.113.1, 192.0.2.2", "203.0.113.1"},
		{"192.0.2.2:1234", "invalid", "192.0.2.2"},
		{"[::ffff:203.0.113.1]:1234", "", "203.0.113.1"},
	} {
		t.Run(tc.peer+"/"+tc.forwarded, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.peer
			req.Header.Set("X-Forwarded-For", tc.forwarded)
			h := ClientIP([]netip.Prefix{netip.MustParsePrefix("192.0.2.2/32")})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				if got := clientIP(r); got != tc.want {
					t.Errorf("client IP = %q, want %q", got, tc.want)
				}
			}))
			h.ServeHTTP(httptest.NewRecorder(), req)
		})
	}
}
