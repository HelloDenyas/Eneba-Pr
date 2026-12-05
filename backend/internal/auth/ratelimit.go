package auth

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const limitWindow = 15 * time.Minute

type attemptWindow struct {
	count     int
	expiresAt time.Time
}

type rateLimiter struct {
	mu       sync.Mutex
	entries  map[string]attemptWindow
	sweepAt  time.Time
	limit    int
	maxPeers int
}

func newRateLimiter(limit, maxPeers int) *rateLimiter {
	return &rateLimiter{entries: make(map[string]attemptWindow), limit: limit, maxPeers: maxPeers}
}

// take returns zero when allowed or the delay before the client should retry.
func (l *rateLimiter) take(peer string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !now.Before(l.sweepAt) {
		for key, entry := range l.entries {
			if !now.Before(entry.expiresAt) {
				delete(l.entries, key)
			}
		}
		l.sweepAt = now.Add(time.Minute)
	}

	window, exists := l.entries[peer]
	if !exists && len(l.entries) >= l.maxPeers {
		return l.sweepAt.Sub(now)
	}
	if !now.Before(window.expiresAt) {
		window = attemptWindow{expiresAt: now.Add(limitWindow)}
	}
	if window.count >= l.limit {
		return window.expiresAt.Sub(now)
	}
	window.count++
	l.entries[peer] = window
	return 0
}

func peerAddress(remoteAddr string) string {
	peer, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return "unknown"
	}
	return rateAddress(peer.Addr().Unmap().WithZone(""))
}

func rateAddress(ip netip.Addr) string {
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}

// Render Free web services cannot receive private-network requests, and the
// public listener is behind Cloudflare. Do not enable this mode on another
// ingress path, where callers could set CF-Connecting-IP themselves.
func (a *Auth) clientAddress(r *http.Request) string {
	if !a.renderIngress {
		return peerAddress(r.RemoteAddr)
	}
	const unverified = "render-unverified"
	if r.Host != strings.TrimPrefix(a.origin, "https://") {
		return unverified
	}
	connecting := r.Header.Values("CF-Connecting-IP")
	if len(connecting) != 1 {
		return unverified
	}
	ip, err := netip.ParseAddr(connecting[0])
	ip = ip.Unmap()
	if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return unverified
	}
	return rateAddress(ip)
}
